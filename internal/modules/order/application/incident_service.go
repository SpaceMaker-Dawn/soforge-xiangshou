package application

import (
	"context"
	"log"
	"strings"
	"unicode/utf8"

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

type IncidentService struct {
	query *QueryService
	store IncidentStore
	audit AuditRecorder
}

func NewIncidentService(query *QueryService, store IncidentStore, audit AuditRecorder) *IncidentService {
	return &IncidentService{query: query, store: store, audit: audit}
}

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

// Create opens an incident ticket for a visible order and freezes the provisional caregiver earning.
func (s *IncidentService) Create(ctx context.Context, p httptransport.Principal, orderID string, in IncidentInput, meta RequestMeta) (*IncidentTicket, error) {
	order, err := s.query.mustVisibleOrder(ctx, p, orderID)
	if err != nil {
		return nil, err
	}
	typ, level, desc, err := validateIncidentInput(in)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	row := &IncidentRow{
		ID: id.New(), OrderID: order.ID, ReporterID: p.UserID,
		Type: typ, Severity: level, Description: desc, Status: "OPEN",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.InsertIncident(ctx, row); err != nil {
		return nil, err
	}
	frozen := incidentFrozenCents(order.TotalCents)
	if s.audit != nil {
		if err := s.audit.Record(ctx, AuditEntry{
			Actor: staffActor(p), Action: incidentAuditAction, Resource: "order", ResourceID: order.ID,
			CountyID: order.CountyID, RequestID: meta.RequestID, IP: meta.IP,
			Detail: map[string]any{
				"orderNo": order.OrderNo, "incidentId": row.ID, "type": typ, "level": level,
				"frozenCents": frozen,
			},
		}); err != nil {
			log.Printf("[audit] record %s failed: %v", incidentAuditAction, err)
		}
	}
	return &IncidentTicket{
		ID: row.ID, OrderID: order.ID, OrderNo: order.OrderNo,
		Type: typ, Level: level, Description: desc,
		FrozenCents: frozen, CreatedAt: now,
	}, nil
}
