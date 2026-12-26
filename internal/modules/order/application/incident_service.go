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

// EarningFreezer freezes the real caregiver earning of an order when an incident opens. Wired in
// bootstrap to the settlement service; nil falls back to the legacy estimate (unit tests / legacy).
type EarningFreezer interface {
	FreezeForIncident(ctx context.Context, orderID string) (int64, error)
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

// incidentFrozenCents is the provisional frozen caregiver earning (75% of order total)
// shown on the incident ticket; the settlement ledger will supersede it once payment/settlement lands.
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

// report is the only incident writer in the codebase: validation, the incidents row, the provisional
// freeze amount and the ORDER_INCIDENT audit shape. The caregiver endpoint reaches it through its own
// ownership check with a CAREGIVER actor, so no second implementation of the incident surface exists.
// Per PRE-7 it writes the record + freeze marker only: no settlement table is touched (unbuilt).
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
	frozen := incidentFrozenCents(target.TotalCents)
	if s.freezer != nil {
		if amt, ferr := s.freezer.FreezeForIncident(ctx, target.OrderID); ferr == nil {
			frozen = amt
		} else {
			log.Printf("[incident] freeze earning failed order=%s: %v", target.OrderID, ferr)
			frozen = 0
		}
	}
	row := &IncidentRow{
		ID: id.New(), OrderID: target.OrderID, ReporterID: who.ID, ReporterType: string(who.Type),
		Type: typ, Severity: level, Description: desc, Status: "OPEN",
		Sos: in.Sos, FrozenCents: frozen, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.InsertIncident(ctx, row); err != nil {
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
