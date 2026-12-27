package application

import (
	"context"
	"log"
	"strings"
	"unicode/utf8"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	httptransport "guard-care/internal/shared/transport/http"
)

const (
	maxIncidentTypeRunes  = 32
	maxIncidentLevelRunes = 16
	minIncidentDescRunes  = 5
	maxIncidentDescRunes  = 1000
	incidentAuditAction   = "ORDER_INCIDENT"
)

// incidentReporterTypes is the allowed domain of incidents.reporter_type (= the AGENTS.md §6 actor
// types). migration 000018 mirrors it as chk_incidents_reporter_type; the service refuses earlier so
// the caller gets a deterministic 500 instead of a driver-dependent constraint error after the freeze.
var incidentReporterTypes = map[actor.Type]bool{
	actor.TypeStaff:     true,
	actor.TypeCustomer:  true,
	actor.TypeCaregiver: true,
	actor.TypeSystem:    true,
}

// EarningFreezer is the order module's whole write surface on the settlement ledger for one incident:
// freeze when the ticket opens, release when a ticket is rolled back. Wired in bootstrap to the
// settlement service (internal/bootstrap/app.go:161); nil keeps the legacy provisional estimate for
// unit wiring and pre-ledger deployments.
type EarningFreezer interface {
	// FreezeForIncident freezes the order's unsettled earning and returns the frozen amount.
	// An error means the ledger could not be written, which per PRE-37 (2026-12-27 裁决) fails the whole
	// report. A zero amount with no error is NOT a failure: the order has no earning row yet (it accrues
	// as FROZEN once it reaches COMPLETED, see settlement Service.Accrue) or nothing is left to freeze.
	FreezeForIncident(ctx context.Context, orderID string) (int64, error)
	// ReleaseForIncident applies a closing verdict. The report path only ever calls it with
	// ("UNFREEZE", 0) to undo its own freeze; deductCents stays 0 so no ledger line is written.
	ReleaseForIncident(ctx context.Context, orderID, result string, deductCents int64, incidentID string) error
}

type IncidentService struct {
	query   *QueryService
	store   IncidentStore
	audit   AuditRecorder
	freezer EarningFreezer
}

func NewIncidentService(query *QueryService, store IncidentStore, audit AuditRecorder) *IncidentService {
	return &IncidentService{query: query, store: store, audit: audit}
}

func (s *IncidentService) SetFreezer(f EarningFreezer) { s.freezer = f }

func validationField(message, field, reason string) error {
	return errs.Validation(message, map[string]any{
		"fields": []map[string]string{{"field": field, "reason": reason}},
	})
}

// validateIncidentInput normalizes and validates the ops incident report payload.
func validateIncidentInput(in IncidentInput) (typ, level, desc string, err error) {
	typ = strings.TrimSpace(in.Type)
	if typ == "" {
		return "", "", "", validationField("请选择事故类型", "type", "required")
	}
	if utf8.RuneCountInString(typ) > maxIncidentTypeRunes {
		return "", "", "", validationField("事故类型过长", "type", "too long")
	}
	level = strings.TrimSpace(in.Level)
	if level == "" {
		return "", "", "", validationField("请选择严重程度", "level", "required")
	}
	if utf8.RuneCountInString(level) > maxIncidentLevelRunes {
		return "", "", "", validationField("严重程度过长", "level", "too long")
	}
	desc = strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) < minIncidentDescRunes {
		return "", "", "", validationField("请描述事故经过（至少 5 个字）", "description", "too short (min 5 characters)")
	}
	if utf8.RuneCountInString(desc) > maxIncidentDescRunes {
		return "", "", "", validationField("描述过长（最多 1000 字）", "description", "too long")
	}
	return typ, level, desc, nil
}

// incidentFrozenCents is the provisional frozen caregiver earning (75% of order total). Since PRE-37 it
// is only used when no ledger freezer is wired at all: with the settlement ledger available the ticket
// carries the amount the ledger actually froze, because a 暂估 that the ledger never backed leaves the
// close gate (incident_admin.go `deduct > cur.FrozenCents`) unable to deduct anything.
func incidentFrozenCents(totalCents int64) int64 {
	if totalCents <= 0 {
		return 0
	}
	return totalCents * 3 / 4
}

// incidentTarget is the order-scoped data the incident producer needs. Both the ops path (OrderRow)
// and the caregiver path (CustomerOrderRow) can supply it, which keeps one write/audit shape (§2.4).
type incidentTarget struct {
	OrderID    string
	OrderNo    string
	CountyID   string
	TotalCents int64
}

// Create opens an incident ticket for a visible order and freezes the provisional caregiver earning.
func (s *IncidentService) Create(ctx context.Context, p httptransport.Principal, orderID string, in IncidentInput, meta RequestMeta) (*IncidentTicket, error) {
	order, err := s.query.mustVisibleOrder(ctx, p, orderID)
	if err != nil {
		return nil, err
	}
	return s.report(ctx, incidentTarget{
		OrderID: order.ID, OrderNo: order.OrderNo, CountyID: order.CountyID, TotalCents: order.TotalCents,
	}, staffActor(p), in, meta)
}

// report is the only incident writer in the codebase: validation, the ledger freeze, the incidents row
// and the ORDER_INCIDENT audit shape. The caregiver endpoint reaches it through its own ownership check
// with a CAREGIVER actor, so no second implementation of the incident surface exists.
//
// PRE-37 (2026-12-27 裁决) closed the PRE-7 wording: the settlement ledger does exist (migrations/000014)
// and this function writes it. Freezing and ticketing are one unit of work in the order the money needs:
// a freeze that fails aborts the report before anything is written, and a ticket insert that fails after
// a successful freeze rolls that freeze back. Both directions exist because the alternative — a ticket
// whose frozen_cents stayed 0 — is not a cosmetic defect: the close gate refuses every deduction above
// the recorded freeze (incident_admin.go `deduct > cur.FrozenCents`), so such a ticket can only ever be
// closed as 无责全额放行, i.e. the freeze silently never protected the platform's money.
func (s *IncidentService) report(
	ctx context.Context, target incidentTarget, who actor.Actor, in IncidentInput, meta RequestMeta,
) (*IncidentTicket, error) {
	typ, level, desc, err := validateIncidentInput(in)
	if err != nil {
		return nil, err
	}
	// Review M5: incidents.reporter_type is the report source shown on the ticket that freezes a
	// caregiver earning, so it is taken from the authenticated session actor and refused before any
	// side effect when that actor is outside the AGENTS.md §6 value domain.
	if !incidentReporterTypes[who.Type] {
		return nil, errs.Internal("上报身份不在 actor 值域内")
	}
	now := clock.NowMillis()
	// The freeze runs first: it is the side effect the ticket exists to justify, and a ticket without it
	// can never be adjudicated with a deduction. With no ledger row for the order the amount is 0 and
	// that is legitimate — the accrual marks the earning FROZEN on completion (settlement Accrue reads
	// has_open_incident), so reporting during service must keep working, SOS included.
	frozen := incidentFrozenCents(target.TotalCents)
	if s.freezer != nil {
		amt, ferr := s.freezer.FreezeForIncident(ctx, target.OrderID)
		if ferr != nil {
			log.Printf("[incident] freeze earning failed order=%s: %v", target.OrderID, ferr)
			return nil, errs.Internal("结算账本冻结失败，事故工单未提交，请稍后重试")
		}
		frozen = amt
	}
	row := &IncidentRow{
		ID: id.New(), OrderID: target.OrderID, ReporterID: who.ID, ReporterType: string(who.Type),
		Type: typ, Severity: level, Description: desc, Status: "OPEN",
		Sos: in.Sos, FrozenCents: frozen, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.InsertIncident(ctx, row); err != nil {
		s.compensateFreeze(ctx, target.OrderID, row.ID, err)
		return nil, err
	}
	if s.audit != nil {
		if err := s.audit.Record(ctx, AuditEntry{
			Actor: who, Action: incidentAuditAction, Resource: "order", ResourceID: target.OrderID,
			CountyID: target.CountyID, RequestID: meta.RequestID, IP: meta.IP,
			Detail: map[string]any{
				"orderNo": target.OrderNo, "incidentId": row.ID, "type": typ, "level": level,
				"sos": in.Sos, "frozenCents": frozen,
			},
		}); err != nil {
			log.Printf("[audit] record %s failed: %v", incidentAuditAction, err)
		}
	}
	return &IncidentTicket{
		ID: row.ID, OrderID: target.OrderID, OrderNo: target.OrderNo,
		Type: typ, Level: level, Description: desc,
		FrozenCents: frozen, CreatedAt: now,
	}, nil
}

// compensateFreeze rolls back a freeze whose ticket could not be written (PRE-37), mirroring the 裁决与
// 落款同成同败 discipline the close path applies with AdminIncidentRepo.Reopen (review M6): the money move
// and the record must succeed together or the request must fail.
//
// The ledger and the incidents row live in different modules and repositories, so the two writes cannot
// share one SQL transaction without new cross-module machinery. Freezing first and compensating keeps the
// invariant that a visible ticket never has an unbacked frozen_cents=0.
//
// Two guards make the rollback safe:
//   - only roll back when no other unclosed ticket still needs the freeze, otherwise the compensation
//     would release money an existing incident is holding;
//   - when that check itself fails, keep the freeze. A stuck FROZEN earning is visible on the 后台应得
//     list and reversible by hand, while a wrongly released earning is the same silent money leak PRE-37
//     is fixing.
func (s *IncidentService) compensateFreeze(ctx context.Context, orderID, incidentID string, cause error) {
	if s.freezer == nil {
		return // no freeze was written, only the provisional estimate was computed
	}
	open, err := s.store.HasOtherOpenIncident(ctx, orderID, incidentID)
	if err != nil {
		log.Printf("[incident] order=%s incident=%s: ticket insert failed (%v) and the open-ticket check "+
			"failed (%v); the earning stays FROZEN and must be released by hand", orderID, incidentID, cause, err)
		return
	}
	if open {
		log.Printf("[incident] order=%s incident=%s: ticket insert failed (%v); the freeze stays because "+
			"another unclosed ticket still holds it", orderID, incidentID, cause)
		return
	}
	if err := s.freezer.ReleaseForIncident(ctx, orderID, "UNFREEZE", 0, incidentID); err != nil {
		log.Printf("[incident] order=%s incident=%s: unfreeze compensation failed after insert error (%v): %v",
			orderID, incidentID, cause, err)
	}
}
