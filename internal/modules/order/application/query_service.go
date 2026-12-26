package application

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"guard-care/internal/modules/order/domain"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// dispatchOverdueMs: PAID/DISPATCHING orders older than 5 minutes are flagged overdue (SLO: assign within 5 min).
const dispatchOverdueMs = int64(5 * 60 * 1000)

type QueryService struct {
	store QueryStore
}

func NewQueryService(store QueryStore) *QueryService {
	return &QueryService{store: store}
}

func validJSONOr(raw, fallback string) json.RawMessage {
	b := []byte(strings.TrimSpace(raw))
	if len(b) == 0 || !json.Valid(b) {
		b = []byte(fallback)
	}
	return json.RawMessage(b)
}

func toListItem(row OrderRow) OrderListItem {
	return OrderListItem{
		ID: row.ID, OrderNo: row.OrderNo, CountyID: row.CountyID, CountyName: row.CountyName,
		SkuCode: row.SkuCode, SkuName: row.SkuName, Category: row.Category,
		Status: row.Status, PaymentStatus: row.PaymentStatus,
		TotalCents: row.TotalCents, PaidCents: row.PaidCents, RefundedCents: row.RefundedCents,
		ScheduledStartAt: row.ScheduledStartAt, ScheduledEndAt: row.ScheduledEndAt,
		ActualCheckinAt: row.ActualCheckinAt, ActualCheckoutAt: row.ActualCheckoutAt,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		CaregiverID: row.CaregiverID, CaregiverName: row.CaregiverName,
		AssignmentStatus: row.AssignmentStatus, AssignmentExpiresAt: row.AssignmentExpiresAt,
	}
}

// List returns orders within the caller's DataScope; non-platform staff are pinned to their own county.
func (s *QueryService) List(ctx context.Context, p httptransport.Principal, in ListInput) (*ListResult, error) {
	scope, err := httptransport.ResolveCountyScope(p, in.CountyID)
	if err != nil {
		return nil, err
	}
	status := strings.TrimSpace(in.Status)
	if status != "" {
		if _, ok := domain.ParseStatus(status); !ok {
			return nil, errs.Validation("status 不合法", map[string]any{"fields": []map[string]string{{"field": "status", "reason": "unknown order status"}}})
		}
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	filter := ListFilter{
		CountyID: scope, Status: status, Cursor: strings.TrimSpace(in.Cursor), Limit: limit, Overdue: in.Overdue,
	}
	if in.Overdue {
		filter.OverdueBeforeMs = clock.NowMillis() - dispatchOverdueMs
	}
	rows, next, more, err := s.store.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	items := make([]OrderListItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toListItem(r))
	}
	return &ListResult{Items: items, NextCursor: next, HasMore: more}, nil
}

// mustVisibleOrder enforces object-level DataScope: the order must belong to the caller's county scope.
func (s *QueryService) mustVisibleOrder(ctx context.Context, p httptransport.Principal, id string) (*OrderRow, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errs.NotFound("订单不存在")
	}
	row, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("订单不存在")
	}
	if _, err := httptransport.ResolveCountyScope(p, row.CountyID); err != nil {
		return nil, err
	}
	return row, nil
}

func (s *QueryService) Detail(ctx context.Context, p httptransport.Principal, id string) (*OrderDetail, error) {
	row, err := s.mustVisibleOrder(ctx, p, id)
	if err != nil {
		return nil, err
	}
	items, err := s.store.Items(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	patient, err := s.store.PatientSnapshot(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	price, err := s.store.PriceSnapshot(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	logs, err := s.store.StatusLogs(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	assignments, err := s.store.Assignments(ctx, row.ID)
	if err != nil {
		return nil, err
	}

	detail := &OrderDetail{
		OrderListItem:   toListItem(*row),
		CustomerID:      row.CustomerID,
		Version:         row.Version,
		Items:           make([]OrderItemDTO, 0, len(items)),
		PatientSnapshot: json.RawMessage("{}"),
		StatusLogs:      make([]StatusLogDTO, 0, len(logs)),
		Assignments:     make([]AssignmentDTO, 0, len(assignments)),
	}
	for _, it := range items {
		detail.Items = append(detail.Items, OrderItemDTO{
			SkuCode: it.SkuCode, Name: it.Name, Quantity: it.Quantity,
			UnitPriceCents: it.UnitPriceCents, AmountCents: it.AmountCents,
		})
	}
	if patient != nil {
		detail.PatientSnapshot = validJSONOr(patient.SnapshotJSON, "{}")
	}
	if price != nil {
		detail.PriceSnapshot = &PriceSnapshotDTO{
			PriceBookID: price.PriceBookID, PriceBookVersion: price.PriceBookVersion,
			Snapshot: validJSONOr(price.SnapshotJSON, "{}"), CreatedAt: price.CreatedAt,
		}
	}
	for _, l := range logs {
		detail.StatusLogs = append(detail.StatusLogs, StatusLogDTO{
			ID: l.ID, FromStatus: l.FromStatus, ToStatus: l.ToStatus,
			OperatorType: l.OperatorType, OperatorID: l.OperatorID, OperatorName: l.OperatorName,
			Channel: l.Channel, Reason: l.Reason, RequestID: l.RequestID, CreatedAt: l.CreatedAt,
		})
	}
	for _, a := range assignments {
		detail.Assignments = append(detail.Assignments, AssignmentDTO{
			ID: a.ID, CaregiverID: a.CaregiverID, CaregiverName: a.CaregiverName, Status: a.Status,
			OfferedAt: a.OfferedAt, ExpiresAt: a.ExpiresAt, AcceptedAt: a.AcceptedAt, CreatedAt: a.CreatedAt,
		})
	}
	return detail, nil
}

func (s *QueryService) StatusLogs(ctx context.Context, p httptransport.Principal, id string) (*StatusLogsResult, error) {
	row, err := s.mustVisibleOrder(ctx, p, id)
	if err != nil {
		return nil, err
	}
	logs, err := s.store.StatusLogs(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	out := &StatusLogsResult{Items: make([]StatusLogDTO, 0, len(logs))}
	for _, l := range logs {
		out.Items = append(out.Items, StatusLogDTO{
			ID: l.ID, FromStatus: l.FromStatus, ToStatus: l.ToStatus,
			OperatorType: l.OperatorType, OperatorID: l.OperatorID, OperatorName: l.OperatorName,
			Channel: l.Channel, Reason: l.Reason, RequestID: l.RequestID, CreatedAt: l.CreatedAt,
		})
	}
	return out, nil
}

func orderStateError(current string, allowed ...domain.Status) error {
	list := make([]string, 0, len(allowed))
	for _, st := range allowed {
		list = append(list, string(st))
	}
	return errs.New(errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity, "订单当前状态不允许该操作", map[string]any{
		"currentStatus": current,
		"allowedStatus": list,
	})
}
