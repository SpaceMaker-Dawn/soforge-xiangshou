package application

import (
	"context"
	"log"
	"strings"

	"guard-care/internal/modules/order/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	httptransport "guard-care/internal/shared/transport/http"
)

const (
	offerTTLMs     = int64(90_000)
	maxReasonRunes = 200
)

type DispatchService struct {
	query          *QueryService
	store          QueryStore
	tx             TxRunner
	caregivers     CaregiverChecker
	audit          AuditRecorder
	completionHook CompletionHook
}

func NewDispatchService(query *QueryService, store QueryStore, tx TxRunner, caregivers CaregiverChecker, audit AuditRecorder) *DispatchService {
	return &DispatchService{query: query, store: store, tx: tx, caregivers: caregivers, audit: audit}
}

func staffActor(p httptransport.Principal) actor.Actor {
	return actor.Actor{
		Type: actor.TypeStaff, ID: p.UserID, Name: p.Name,
		RoleCode: p.RoleCode, CountyID: p.CountyID, Channel: "admin",
	}
}

func staffStatusLog(orderID string, from domain.Status, to domain.Status, p httptransport.Principal, reason, requestID string, now int64) *StatusLogRow {
	return &StatusLogRow{
		ID: id.New(), OrderID: orderID, FromStatus: string(from), ToStatus: string(to),
		OperatorType: string(actor.TypeStaff), OperatorID: p.UserID, OperatorName: p.Name,
		Channel: "admin", Reason: reason, RequestID: requestID, CreatedAt: now,
	}
}

func concurrentOrderConflict() error {
	return errs.Conflict("订单状态已被其他操作更新，请刷新后重试")
}

func validateReason(reason string, required bool) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		if required {
			return "", errs.Validation("请填写原因", map[string]any{"fields": []map[string]string{{"field": "reason", "reason": "required"}}})
		}
		return "", nil
	}
	if len([]rune(reason)) > maxReasonRunes {
		return "", errs.Validation("原因过长（最多 200 字）", map[string]any{"fields": []map[string]string{{"field": "reason", "reason": "too long"}}})
	}
	return reason, nil
}

func (s *DispatchService) recordAudit(ctx context.Context, p httptransport.Principal, orderRow orderRef, action string, meta RequestMeta, detail map[string]any) {
	if s.audit == nil {
		return
	}
	err := s.audit.Record(ctx, AuditEntry{
		Actor: staffActor(p), Action: action, Resource: "order", ResourceID: orderRow.id,
		CountyID: orderRow.countyID, RequestID: meta.RequestID, IP: meta.IP, Detail: detail,
	})
	if err != nil {
		log.Printf("[audit] record %s failed: %v", action, err)
	}
}

type orderRef struct {
	id       string
	orderNo  string
	countyID string
}

// Assign manually dispatches a PAID or DISPATCHING order to an eligible caregiver.
// PAID orders first move to DISPATCHING in the same transaction, then to ASSIGNED.
func (s *DispatchService) Assign(ctx context.Context, p httptransport.Principal, orderID string, in AssignInput, meta RequestMeta) (*OrderDetail, error) {
	order, err := s.query.mustVisibleOrder(ctx, p, orderID)
	if err != nil {
		return nil, err
	}
	caregiverID := strings.TrimSpace(in.CaregiverID)
	if caregiverID == "" {
		return nil, errs.Validation("请选择要指派的陪护员", map[string]any{"fields": []map[string]string{{"field": "caregiverId", "reason": "required"}}})
	}
	reason, err := validateReason(in.Reason, false)
	if err != nil {
		return nil, err
	}
	if reason == "" {
		reason = "人工指派"
	}
	cur := domain.Status(order.Status)
	if cur != domain.StatusPaid && cur != domain.StatusDispatching {
		return nil, orderStateError(order.Status, domain.StatusPaid, domain.StatusDispatching)
	}
	requiresAide, err := s.store.SKURequiresCareAide(ctx, order.SkuCode)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	brief, err := s.caregivers.CheckAssignable(ctx, caregiverID, order.CountyID, requiresAide, now)
	if err != nil {
		return nil, err
	}
	if err := s.tx.WithinTx(ctx, func(tx TxStore) error {
		locked, err := tx.LockOrder(ctx, order.ID)
		if err != nil {
			return err
		}
		if locked == nil {
			return errs.NotFound("订单不存在")
		}
		status := domain.Status(locked.Status)
		version := locked.Version
		if status == domain.StatusPaid {
			ok, err := tx.UpdateOrderState(ctx, order.ID, version, domain.StatusDispatching, 0, now)
			if err != nil {
				return err
			}
			if !ok {
				return concurrentOrderConflict()
			}
			if err := tx.InsertStatusLog(ctx, staffStatusLog(order.ID, domain.StatusPaid, domain.StatusDispatching, p, "支付完成进入派单", meta.RequestID, now)); err != nil {
				return err
			}
			version++
			status = domain.StatusDispatching
		}
		if status != domain.StatusDispatching {
			return orderStateError(locked.Status, domain.StatusPaid, domain.StatusDispatching)
		}
		ok, err := tx.UpdateOrderState(ctx, order.ID, version, domain.StatusAssigned, 0, now)
		if err != nil {
			return err
		}
		if !ok {
			return concurrentOrderConflict()
		}
		if err := tx.InsertStatusLog(ctx, staffStatusLog(order.ID, domain.StatusDispatching, domain.StatusAssigned, p, reason, meta.RequestID, now)); err != nil {
			return err
		}
		if err := tx.CancelActiveAssignments(ctx, order.ID, now); err != nil {
			return err
		}
		return tx.InsertAssignment(ctx, &AssignmentRow{
			ID: id.New(), OrderID: order.ID, CaregiverID: brief.ID, Status: "OFFERED",
			OfferedAt: now, ExpiresAt: now + offerTTLMs, CreatedAt: now, UpdatedAt: now,
		})
	}); err != nil {
		return nil, err
	}
	s.recordAudit(ctx, p, orderRef{id: order.ID, orderNo: order.OrderNo, countyID: order.CountyID}, "ORDER_ASSIGN", meta, map[string]any{
		"orderNo": order.OrderNo, "caregiverId": brief.ID, "caregiverName": brief.Name, "reason": reason,
	})
	return s.query.Detail(ctx, p, order.ID)
}

// Reassign releases the active assignment and returns the order to DISPATCHING (ASSIGNED/ACCEPTED allowed);
// when caregiverId is provided the order is immediately dispatched to the new eligible caregiver.
func (s *DispatchService) Reassign(ctx context.Context, p httptransport.Principal, orderID string, in ReassignInput, meta RequestMeta) (*OrderDetail, error) {
	order, err := s.query.mustVisibleOrder(ctx, p, orderID)
	if err != nil {
		return nil, err
	}
	reason, err := validateReason(in.Reason, true)
	if err != nil {
		return nil, err
	}
	cur := domain.Status(order.Status)
	if cur != domain.StatusAssigned && cur != domain.StatusAccepted {
		return nil, orderStateError(order.Status, domain.StatusAssigned, domain.StatusAccepted)
	}
	newCaregiverID := strings.TrimSpace(in.CaregiverID)
	requiresAide, err := s.store.SKURequiresCareAide(ctx, order.SkuCode)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	var brief *CaregiverBrief
	if newCaregiverID != "" {
		existing, err := s.store.Assignments(ctx, order.ID)
		if err != nil {
			return nil, err
		}
		for _, a := range existing {
			if (a.Status == "OFFERED" || a.Status == "ACCEPTED") && a.CaregiverID == newCaregiverID {
				return nil, errs.Validation("新陪护员不能与当前指派相同", map[string]any{"fields": []map[string]string{{"field": "caregiverId", "reason": "same as current"}}})
			}
		}
		brief, err = s.caregivers.CheckAssignable(ctx, newCaregiverID, order.CountyID, requiresAide, now)
		if err != nil {
			return nil, err
		}
	}
	if err := s.tx.WithinTx(ctx, func(tx TxStore) error {
		locked, err := tx.LockOrder(ctx, order.ID)
		if err != nil {
			return err
		}
		if locked == nil {
			return errs.NotFound("订单不存在")
		}
		status := domain.Status(locked.Status)
		if status != domain.StatusAssigned && status != domain.StatusAccepted {
			return orderStateError(locked.Status, domain.StatusAssigned, domain.StatusAccepted)
		}
		if !domain.CanTransition(status, domain.StatusDispatching) {
			return orderStateError(locked.Status, domain.StatusAssigned, domain.StatusAccepted)
		}
		ok, err := tx.UpdateOrderState(ctx, order.ID, locked.Version, domain.StatusDispatching, 0, now)
		if err != nil {
			return err
		}
		if !ok {
			return concurrentOrderConflict()
		}
		if err := tx.InsertStatusLog(ctx, staffStatusLog(order.ID, status, domain.StatusDispatching, p, reason, meta.RequestID, now)); err != nil {
			return err
		}
		if err := tx.CancelActiveAssignments(ctx, order.ID, now); err != nil {
			return err
		}
		if brief == nil {
			return nil
		}
		ok, err = tx.UpdateOrderState(ctx, order.ID, locked.Version+1, domain.StatusAssigned, 0, now)
		if err != nil {
			return err
		}
		if !ok {
			return concurrentOrderConflict()
		}
		if err := tx.InsertStatusLog(ctx, staffStatusLog(order.ID, domain.StatusDispatching, domain.StatusAssigned, p, reason, meta.RequestID, now)); err != nil {
			return err
		}
		return tx.InsertAssignment(ctx, &AssignmentRow{
			ID: id.New(), OrderID: order.ID, CaregiverID: brief.ID, Status: "OFFERED",
			OfferedAt: now, ExpiresAt: now + offerTTLMs, CreatedAt: now, UpdatedAt: now,
		})
	}); err != nil {
		return nil, err
	}
	detail := map[string]any{"orderNo": order.OrderNo, "reason": reason, "fromStatus": order.Status}
	if brief != nil {
		detail["toStatus"] = string(domain.StatusAssigned)
		detail["caregiverId"] = brief.ID
		detail["caregiverName"] = brief.Name
	} else {
		detail["toStatus"] = string(domain.StatusDispatching)
	}
	s.recordAudit(ctx, p, orderRef{id: order.ID, orderNo: order.OrderNo, countyID: order.CountyID}, "ORDER_REASSIGN", meta, detail)
	return s.query.Detail(ctx, p, order.ID)
}

// ForceComplete closes an order that is IN_SERVICE or PENDING_CONFIRM when the family cannot confirm.
// Only county_manager/platform_admin reach this via Casbin; it always requires confirm=true and a reason.
func (s *DispatchService) ForceComplete(ctx context.Context, p httptransport.Principal, orderID string, in ForceCompleteInput, meta RequestMeta) (*OrderDetail, error) {
	order, err := s.query.mustVisibleOrder(ctx, p, orderID)
	if err != nil {
		return nil, err
	}
	reason, err := validateReason(in.Reason, true)
	if err != nil {
		return nil, err
	}
	if !in.Confirm {
		return nil, errs.Validation("强制完成需二次确认（confirm=true）", map[string]any{"fields": []map[string]string{{"field": "confirm", "reason": "must be true"}}})
	}
	cur := domain.Status(order.Status)
	if cur != domain.StatusInService && cur != domain.StatusPendingConfirm {
		return nil, orderStateError(order.Status, domain.StatusInService, domain.StatusPendingConfirm)
	}
	now := clock.NowMillis()
	if err := s.tx.WithinTx(ctx, func(tx TxStore) error {
		locked, err := tx.LockOrder(ctx, order.ID)
		if err != nil {
			return err
		}
		if locked == nil {
			return errs.NotFound("订单不存在")
		}
		status := domain.Status(locked.Status)
		if status != domain.StatusInService && status != domain.StatusPendingConfirm {
			return orderStateError(locked.Status, domain.StatusInService, domain.StatusPendingConfirm)
		}
		checkoutAt := locked.ActualCheckoutAt
		if checkoutAt == 0 {
			checkoutAt = now
		}
		ok, err := tx.UpdateOrderState(ctx, order.ID, locked.Version, domain.StatusCompleted, checkoutAt, now)
		if err != nil {
			return err
		}
		if !ok {
			return concurrentOrderConflict()
		}
		return tx.InsertStatusLog(ctx, staffStatusLog(order.ID, status, domain.StatusCompleted, p, reason, meta.RequestID, now))
	}); err != nil {
		return nil, err
	}
	s.recordAudit(ctx, p, orderRef{id: order.ID, orderNo: order.OrderNo, countyID: order.CountyID}, "ORDER_FORCE_COMPLETE", meta, map[string]any{
		"orderNo": order.OrderNo, "reason": reason, "fromStatus": order.Status,
	})
	runCompletionHook(ctx, s.completionHook, order.ID)
	return s.query.Detail(ctx, p, order.ID)
}
