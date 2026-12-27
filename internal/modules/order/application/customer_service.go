package application

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"guard-care/internal/modules/order/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	"guard-care/internal/shared/kernel/idem"
	appctx "guard-care/internal/shared/kernel/appctx"
)

const (
	maxHospitalNameRunes = 128
	maxRemarkRunes       = 255
	maxReviewTagRunes    = 16
	maxReviewTextRunes   = 500
)

var cstZone = time.FixedZone("CST", 8*60*60)

// CustomerService implements the /api/v1/app customer order use cases.
type CustomerService struct {
	store           CustomerStore
	tx              TxRunner
	prices          PriceProvider
	phones          PhoneDecryptor
	consentVersion  string
	contractVersion string
	// authorizationVersion is the current per-order proxy authorization letter version
	// (config compliance.authorizationVersion). Empty disables the check for legacy callers.
	authorizationVersion string
	completionHook       CompletionHook
}

func NewCustomerService(
	store CustomerStore,
	tx TxRunner,
	prices PriceProvider,
	phones PhoneDecryptor,
	consentVersion, contractVersion string,
) *CustomerService {
	return &CustomerService{
		store: store, tx: tx, prices: prices, phones: phones,
		consentVersion: consentVersion, contractVersion: contractVersion,
	}
}

// NewCustomerServiceWithAuthorization is NewCustomerService plus the per-order authorization letter
// version check (config compliance.authorizationVersion). Orders created through this constructor
// must carry a matching authorizationVersion or fail with 48005 (数据库设计 §3.9.6).
func NewCustomerServiceWithAuthorization(
	store CustomerStore,
	tx TxRunner,
	prices PriceProvider,
	phones PhoneDecryptor,
	consentVersion, contractVersion, authorizationVersion string,
) *CustomerService {
	svc := NewCustomerService(store, tx, prices, phones, consentVersion, contractVersion)
	svc.authorizationVersion = authorizationVersion
	return svc
}

func maskDisplayName(name string) string {
	rs := []rune(strings.TrimSpace(name))
	if len(rs) == 0 {
		return "**"
	}
	return string(rs[:1]) + "**"
}

func normalizeGender(g string) string {
	switch strings.ToUpper(strings.TrimSpace(g)) {
	case "F", "FEMALE", "女":
		return "女"
	case "M", "MALE", "男":
		return "男"
	}
	return "女"
}

func statusLabel(status string) string {
	switch status {
	case "DRAFT":
		return "草稿"
	case "PENDING_PAY":
		return "待支付"
	case "PAID", "DISPATCHING":
		return "已支付 · 待派单"
	case "ASSIGNED":
		return "已派单 · 待接单"
	case "ACCEPTED":
		return "已接单"
	case "EN_ROUTE":
		return "前往中"
	case "IN_SERVICE":
		return "服务中"
	case "PENDING_CONFIRM":
		return "待家属确认"
	case "COMPLETED":
		return "已完成"
	case "CANCELLED":
		return "已取消"
	case "REFUNDING":
		return "退款中"
	case "REFUNDED":
		return "已退款"
	case "AFTER_SALES":
		return "售后处理中"
	}
	return status
}

func isTerminalStatus(status string) bool {
	return status == "COMPLETED" || status == "CANCELLED" || status == "REFUNDED"
}

func formatSlotLabel(startAt, endAt int64) string {
	if startAt <= 0 {
		return ""
	}
	s := time.UnixMilli(startAt).In(cstZone)
	period := "下午"
	if s.Hour() < 12 {
		period = "上午"
	}
	if endAt <= 0 {
		return period + " " + s.Format("15:04")
	}
	e := time.UnixMilli(endAt).In(cstZone)
	return period + " " + s.Format("15:04") + "–" + e.Format("15:04")
}

func normalizeCreateOrderInput(in CreateCustomerOrderInput, consentVersion, contractVersion string) (CreateCustomerOrderInput, error) {
	out := CreateCustomerOrderInput{
		SkuCode:          strings.ToUpper(strings.TrimSpace(in.SkuCode)),
		PatientID:        strings.TrimSpace(in.PatientID),
		HospitalID:       strings.TrimSpace(in.HospitalID),
		HospitalName:     strings.TrimSpace(in.HospitalName),
		ScheduledStartAt: in.ScheduledStartAt,
		ScheduledEndAt:   in.ScheduledEndAt,
		Remark:           strings.TrimSpace(in.Remark),
		ConsentVersion:       strings.TrimSpace(in.ConsentVersion),
		ContractVersion:      strings.TrimSpace(in.ContractVersion),
		AuthorizationVersion: strings.TrimSpace(in.AuthorizationVersion),
	}
	if out.SkuCode == "" {
		return out, validationField("请选择服务项目", "skuCode", "required")
	}
	if out.PatientID == "" {
		return out, validationField("请选择就诊人", "patientId", "required")
	}
	if out.HospitalName == "" {
		return out, validationField("请填写就诊医院", "hospitalName", "required")
	}
	if utf8.RuneCountInString(out.HospitalName) > maxHospitalNameRunes {
		return out, validationField("医院名称过长", "hospitalName", "too long")
	}
	if out.ScheduledStartAt <= 0 {
		return out, validationField("请选择预约开始时间", "scheduledStartAt", "required")
	}
	if out.ScheduledEndAt <= 0 {
		return out, validationField("请选择预约结束时间", "scheduledEndAt", "required")
	}
	if out.ScheduledEndAt <= out.ScheduledStartAt {
		return out, validationField("结束时间必须晚于开始时间", "scheduledEndAt", "must be after scheduledStartAt")
	}
	if utf8.RuneCountInString(out.Remark) > maxRemarkRunes {
		return out, validationField("备注过长（最多 255 字）", "remark", "too long")
	}
	if out.ConsentVersion != consentVersion {
		return out, validationField("请先阅读并同意当前版本的告知同意书", "consentVersion", "version mismatch")
	}
	if out.ContractVersion != contractVersion {
		return out, validationField("请先阅读并同意当前版本的服务合同", "contractVersion", "version mismatch")
	}
	return out, nil
}

func normalizeReviewInput(in ReviewInput) (ReviewInput, error) {
	out := ReviewInput{Stars: in.Stars, Text: strings.TrimSpace(in.Text)}
	if out.Stars < 1 || out.Stars > 5 {
		return out, validationField("请选择 1–5 星评分", "stars", "must be between 1 and 5")
	}
	if utf8.RuneCountInString(out.Text) > maxReviewTextRunes {
		return out, validationField("评价内容过长（最多 500 字）", "text", "too long")
	}
	tags := make([]string, 0, len(in.Tags))
	for _, raw := range in.Tags {
		t := strings.TrimSpace(raw)
		if t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > maxReviewTagRunes {
			return out, validationField("评价标签过长（最多 16 字）", "tags", "too long")
		}
		tags = append(tags, t)
	}
	out.Tags = tags
	return out, nil
}

// withIdempotency is the order-side door into the shared Idempotency-Key implementation
// (internal/shared/kernel/idem): reserve, run once, replay the stored JSON body, 40900 on a different
// hash. The algorithm and its messages live there so every write surface in the repo keeps one semantic
// (docs/API契约与接口清单.md §3, AGENTS.md §4 不造第二套).
var withIdempotency = idem.Run

func (s *CustomerService) findCustomer(ctx context.Context, userID string) (*CustomerRef, error) {
	return s.store.FindCustomerByUser(ctx, strings.TrimSpace(userID))
}

// customerOrderPayload builds the wrapper payload returned by write endpoints (create/confirm/review/cancel).
// The view is always the ordering customer's own view (isOwnOrder=true): a shared member cannot reach
// these endpoints (48006), so a viewer-aware mapping is not needed here.
func (s *CustomerService) customerOrderPayload(ctx context.Context, orderID string) (*CustomerOrder, error) {
	row, err := s.store.GetCustomerOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("订单不存在")
	}
	logs, err := s.store.StatusLogs(ctx, orderID)
	if err != nil {
		return nil, err
	}
	co := s.mapOrder(*row, logs, clock.NowMillis())
	co.IsOwnOrder = true
	co.ReadOnly = false
	co.PatientMaskedName = co.PatientName
	co.OrderedBy = &OrderedByInfo{NameMasked: co.PatientName, RelationLabel: "我"}
	return &co, nil
}

// CreateOrder implements POST /api/v1/app/orders (Idempotency-Key required; server re-prices from catalog).
func (s *CustomerService) CreateOrder(
	ctx context.Context, p appctx.Principal, idemKey, reqHash string,
	in CreateCustomerOrderInput, meta RequestMeta,
) (json.RawMessage, error) {
	route := "POST /api/v1/app/orders"
	return withIdempotency(ctx, s.store, string(actor.TypeCustomer), p.UserID, route, idemKey, reqHash, func() (any, error) {
		norm, err := normalizeCreateOrderInput(in, s.consentVersion, s.contractVersion)
		if err != nil {
			return nil, err
		}
		if s.authorizationVersion != "" && norm.AuthorizationVersion != s.authorizationVersion {
			return nil, errs.New(errs.CodePatientAuthorizationRequired, http.StatusUnprocessableEntity, "缺少本单《代办授权书》或版本不符", nil)
		}
		customer, err := s.findCustomer(ctx, p.UserID)
		if err != nil {
			return nil, err
		}
		if customer == nil {
			return nil, errs.New(errs.CodeForbidden, http.StatusForbidden, "请先完善患者档案后再下单", nil)
		}
		patient, err := s.store.GetPatient(ctx, norm.PatientID)
		if err != nil {
			return nil, err
		}
		if patient == nil {
			return nil, errs.NotFound("就诊人不存在")
		}
		// Hospital (optional for legacy clients): hospitalId resolves the hospital master row and
		// pins hospital_id / hospital_county_id (hospital's county, chosen by the ordering customer)
		// while orders.county_id stays the patient's county (order ownership, §3.9.8).
		hospitalID, hospitalCountyID, hospitalName := "", "", norm.HospitalName
		if norm.HospitalID != "" {
			hosp, herr := s.store.HospitalByID(ctx, norm.HospitalID)
			if herr != nil {
				return nil, herr
			}
			if hosp == nil {
				return nil, validationField("所选医院不存在或已停用", "hospitalId", "not found")
			}
			hospitalID, hospitalCountyID, hospitalName = hosp.ID, hosp.CountyID, hosp.Name
		}
		// Any ACTIVE relation member (OWNER or MEMBER) may place an order for the patient; the
		// ordering member signs their own per-order authorization letter (§3.9.6). Non-members get
		// the same 404 so membership cannot be probed.
		relation, err := s.store.PatientRelation(ctx, patient.ID, customer.ID)
		if err != nil {
			return nil, err
		}
		if relation == nil || relation.Role != "OWNER" && relation.Role != "MEMBER" {
			return nil, errs.NotFound("就诊人不存在")
		}
		countyID := customer.CountyID
		if countyID == "" {
			countyID = patient.CountyID
		}
		if countyID == "" {
			return nil, errs.Validation("账号未绑定服务县区，请联系客服", nil)
		}
		price, err := s.prices.GetPublishedPrice(ctx, countyID, norm.SkuCode)
		if err != nil {
			return nil, err
		}
		if price == nil {
			return nil, errs.NotFound("该县区暂未开通该服务或尚未发布价目表")
		}
		category := strings.TrimSpace(price.Category)
		if category == "" {
			category = "ESCORT"
		}
		skuName := strings.TrimSpace(price.SkuName)
		if skuName == "" {
			skuName = norm.SkuCode
		}
		total := price.PriceCents
		included := price.Included
		if included == nil {
			included = []string{}
		}
		excluded := price.Excluded
		if excluded == nil {
			excluded = []string{}
		}
		riskLevel := strings.TrimSpace(patient.RiskLevel)
		if riskLevel == "" {
			riskLevel = "NORMAL"
		}
		relationText := relation.RelationLabel
		if strings.TrimSpace(relationText) == "" {
			relationText = relationCodeLabel(relation.RelationCode)
		}
		if relationText == "" {
			relationText = "家属"
		}
		patientSnap, err := json.Marshal(map[string]any{
			"patientId": patient.ID, "name": maskDisplayName(patient.Name), "gender": normalizeGender(patient.Gender),
			"birthYear": patient.BirthYear, "riskLevel": riskLevel, "relation": relationText,
			"note": "患者信息为脱敏快照，敏感字段不随订单明文展示",
		})
		if err != nil {
			return nil, err
		}
		priceSnap, err := json.Marshal(map[string]any{
			"skuCode": norm.SkuCode, "skuName": skuName, "unit": price.Unit, "unitPriceCents": price.PriceCents,
			"quantity": 1, "totalCents": total, "included": included, "excluded": excluded,
		})
		if err != nil {
			return nil, err
		}
		now := clock.NowMillis()
		orderID := id.New()
		prefix := "GC" + time.UnixMilli(now).In(cstZone).Format("060102")
		err = s.tx.WithinTx(ctx, func(tx TxStore) error {
			orderNo, err := tx.NextOrderNo(ctx, prefix)
			if err != nil {
				return err
			}
			row := &CreateOrderTxRow{
				OrderID: orderID, OrderNo: orderNo, CustomerID: customer.ID, CountyID: countyID,
				SkuCode: norm.SkuCode, SkuName: skuName, Category: category,
				Status: string(domain.StatusPendingPay), PaymentStatus: "UNPAID", TotalCents: total,
				ScheduledStartAt: norm.ScheduledStartAt, ScheduledEndAt: norm.ScheduledEndAt,
				PatientID: patient.ID, HospitalID: hospitalID, HospitalCountyID: hospitalCountyID,
				HospitalName: hospitalName, Campus: "门诊楼", Remark: norm.Remark,
				ConsentVersion: norm.ConsentVersion, ContractVersion: norm.ContractVersion,
				PriceBookID: price.PriceBookID, PriceBookVersion: price.PriceBookVersion,
				PriceSnapshotJSON: priceSnap, PatientSnapshotJSON: patientSnap,
				StatusLog: &StatusLogRow{
					ID: id.New(), OrderID: orderID, FromStatus: string(domain.StatusDraft),
					ToStatus: string(domain.StatusPendingPay), OperatorType: string(actor.TypeCustomer),
					OperatorID: p.UserID, OperatorName: maskDisplayName(customer.Name), Channel: "app",
					Reason: "提交订单", RequestID: meta.RequestID, CreatedAt: now,
				},
				Authorizer: buildAuthorizationRow(orderID, patient.ID, customer.ID, relation, norm.SkuCode, norm.AuthorizationVersion, "APP", maskDisplayName(customer.Name), now, norm.ScheduledEndAt),
				CreatedAt:  now, UpdatedAt: now,
			}
			return tx.InsertCustomerOrder(ctx, row)
		})
		if err != nil {
			return nil, err
		}
		co, err := s.customerOrderPayload(ctx, orderID)
		if err != nil {
			return nil, err
		}
		return &CustomerOrderWrapper{Order: *co}, nil
	})
}

// ListOrders implements GET /api/v1/app/orders. It returns the caller's own orders plus orders of
// other members shared through an ACTIVE patient relation (数据库设计 §3.9.7): the caller must have
// joined the patient before the order was created. Shared (non-own) orders are read-only.
func (s *CustomerService) ListOrders(ctx context.Context, p appctx.Principal, status, cursor string, limit int) (*CustomerOrderList, error) {
	status = strings.TrimSpace(status)
	if status != "" {
		if _, ok := domain.ParseStatus(status); !ok {
			return nil, validationField("status 不合法", "status", "unknown order status")
		}
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	customer, err := s.findCustomer(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	out := &CustomerOrderList{Items: []CustomerOrder{}}
	if customer == nil {
		return out, nil
	}
	own, next, more, err := s.store.ListCustomerOrders(ctx, customer.ID, status, strings.TrimSpace(cursor), limit)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	out.Items = make([]CustomerOrder, 0, len(own))
	seen := make(map[string]bool, len(own))
	for _, row := range own {
		if seen[row.ID] {
			continue
		}
		seen[row.ID] = true
		logs, err := s.store.StatusLogs(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, s.mapOrderForViewer(row, logs, now, customer))
	}
	// Shared orders (other members' orders on patients the caller joined). Only fetched on the first
	// page so cursor pagination over own orders stays deterministic.
	if strings.TrimSpace(cursor) == "" && len(out.Items) < limit {
		shared, _, _, serr := s.store.ListSharedOrders(ctx, customer.ID, status, "", limit*2)
		if serr != nil {
			return nil, serr
		}
		for _, row := range shared {
			if seen[row.ID] {
				continue
			}
			// County scope on shared orders: the caller's county (empty = no filter).
			if p.CountyID != "" && row.CountyID != p.CountyID {
				continue
			}
			seen[row.ID] = true
			logs, err := s.store.StatusLogs(ctx, row.ID)
			if err != nil {
				return nil, err
			}
			out.Items = append(out.Items, s.mapOrderForViewer(row, logs, now, customer))
		}
	}
	out.NextCursor = next
	out.HasMore = more
	return out, nil
}

// OrderDetail implements GET /api/v1/app/orders/:id: own orders and shared orders (ACTIVE member
// joined before the order was created) are visible; anything else is 404.
func (s *CustomerService) OrderDetail(ctx context.Context, p appctx.Principal, orderID string) (*CustomerOrder, error) {
	orderID = strings.TrimSpace(orderID)
	customer, err := s.findCustomer(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	if customer == nil {
		return nil, errs.NotFound("订单不存在")
	}
	row, err := s.store.GetCustomerOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("订单不存在")
	}
	if row.CustomerID != customer.ID {
		visible, err := s.store.SharedOrderVisible(ctx, customer.ID, orderID)
		if err != nil {
			return nil, err
		}
		if !visible {
			return nil, errs.NotFound("订单不存在")
		}
		if p.CountyID != "" && row.CountyID != p.CountyID {
			return nil, errs.NotFound("订单不存在")
		}
	}
	logs, err := s.store.StatusLogs(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	co := s.mapOrderForViewer(*row, logs, clock.NowMillis(), customer)
	return &co, nil
}

// CancelOrder implements POST /api/v1/app/orders/:id/cancel. Only the ordering customer may cancel
// (shared members get 403 + 48006). Cancellable before service starts: DRAFT / PENDING_PAY / PAID /
// DISPATCHING / ASSIGNED / ACCEPTED. The per-order authorization letter is voided in the same
// transaction; paid orders move to REFUNDING (kept for the refund flow; no gateway call here).
func (s *CustomerService) CancelOrder(ctx context.Context, p appctx.Principal, orderID, idemKey, reqHash string, in CancelOrderInput) (json.RawMessage, error) {
	orderID = strings.TrimSpace(orderID)
	route := "POST /api/v1/app/orders/" + orderID + "/cancel"
	return withIdempotency(ctx, s.store, string(actor.TypeCustomer), p.UserID, route, idemKey, reqHash, func() (any, error) {
		customer, err := s.findCustomer(ctx, p.UserID)
		if err != nil {
			return nil, err
		}
		if customer == nil {
			return nil, errs.NotFound("订单不存在")
		}
		reason := strings.TrimSpace(in.Reason)
		if utf8.RuneCountInString(reason) > 200 {
			return nil, validationField("取消原因过长（最多 200 字）", "reason", "too long")
		}
		err = s.tx.WithinTx(ctx, func(tx TxStore) error {
			order, err := tx.LockOrder(ctx, orderID)
			if err != nil {
				return err
			}
			if order == nil {
				return errs.NotFound("订单不存在")
			}
			if order.CustomerID != customer.ID {
				return orderReadOnlyError()
			}
			switch order.Status {
			case string(domain.StatusDraft), string(domain.StatusPendingPay):
				now := clock.NowMillis()
				ok, err := tx.UpdateOrderState(ctx, order.ID, order.Version, domain.StatusCancelled, 0, now)
				if err != nil {
					return err
				}
				if !ok {
					return concurrentOrderConflict()
				}
				if err := tx.VoidAuthorization(ctx, order.ID, now); err != nil {
					return err
				}
				return tx.InsertStatusLog(ctx, &StatusLogRow{
					ID: id.New(), OrderID: order.ID, FromStatus: order.Status, ToStatus: string(domain.StatusCancelled),
					OperatorType: string(actor.TypeCustomer), OperatorID: p.UserID, OperatorName: maskDisplayName(customer.Name),
					Channel: "app", Reason: cancelReason(reason), RequestID: "", CreatedAt: now,
				})
			case "PAID", "DISPATCHING", "ASSIGNED", "ACCEPTED":
				// Service has not started: cancel and hand over to the refund path (REFUNDING).
				now := clock.NowMillis()
				ok, err := tx.UpdateOrderState(ctx, order.ID, order.Version, "REFUNDING", 0, now)
				if err != nil {
					return err
				}
				if !ok {
					return concurrentOrderConflict()
				}
				if err := tx.CancelActiveAssignments(ctx, order.ID, now); err != nil {
					return err
				}
				if err := tx.VoidAuthorization(ctx, order.ID, now); err != nil {
					return err
				}
				return tx.InsertStatusLog(ctx, &StatusLogRow{
					ID: id.New(), OrderID: order.ID, FromStatus: order.Status, ToStatus: "REFUNDING",
					OperatorType: string(actor.TypeCustomer), OperatorID: p.UserID, OperatorName: maskDisplayName(customer.Name),
					Channel: "app", Reason: cancelReason(reason), RequestID: "", CreatedAt: now,
				})
			default:
				return orderStateError(order.Status, domain.StatusCancelled)
			}
		})
		if err != nil {
			return nil, err
		}
		co, err := s.customerOrderPayload(ctx, orderID)
		if err != nil {
			return nil, err
		}
		return &CustomerOrderWrapper{Order: *co}, nil
	})
}

// rescheduleAllowed reports whether the order may still be rescheduled: only before service starts
// (no check-in yet) and before a refund has begun.
func rescheduleAllowed(status string) bool {
	switch status {
	case string(domain.StatusPaid), string(domain.StatusDispatching), string(domain.StatusAssigned), string(domain.StatusAccepted):
		return true
	}
	return false
}

// RescheduleOrder implements POST /api/v1/app/orders/:id/reschedule: the ordering customer moves
// the appointment window before service starts. The per-order authorization letter is re-issued
// (updated expiresAt = new end + 24h) in the same transaction and active invitations are cancelled
// so dispatch re-assigns for the new slot. Price is not recomputed here: an unchanged sku keeps the
// original price snapshot (a price difference would be a new quote flow, out of scope).
func (s *CustomerService) RescheduleOrder(
	ctx context.Context, p appctx.Principal, orderID, idemKey, reqHash string, in RescheduleInput,
) (json.RawMessage, error) {
	orderID = strings.TrimSpace(orderID)
	if in.ScheduledStartAt <= 0 {
		return nil, validationField("请选择新的预约开始时间", "scheduledStartAt", "required")
	}
	if in.ScheduledEndAt <= 0 {
		return nil, validationField("请选择新的预约结束时间", "scheduledEndAt", "required")
	}
	if in.ScheduledEndAt <= in.ScheduledStartAt {
		return nil, validationField("结束时间必须晚于开始时间", "scheduledEndAt", "must be after scheduledStartAt")
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > 200 {
		return nil, validationField("改期原因过长（最多 200 字）", "reason", "too long")
	}
	hospitalID := strings.TrimSpace(in.HospitalID)
	route := "POST /api/v1/app/orders/" + orderID + "/reschedule"
	return withIdempotency(ctx, s.store, string(actor.TypeCustomer), p.UserID, route, idemKey, reqHash, func() (any, error) {
		customer, err := s.findCustomer(ctx, p.UserID)
		if err != nil {
			return nil, err
		}
		if customer == nil {
			return nil, errs.NotFound("订单不存在")
		}
		now := clock.NowMillis()
		if in.ScheduledStartAt <= now {
			return nil, validationField("新的预约开始时间必须晚于当前时间", "scheduledStartAt", "must be in the future")
		}
		err = s.tx.WithinTx(ctx, func(tx TxStore) error {
			order, err := tx.LockOrder(ctx, orderID)
			if err != nil {
				return err
			}
			if order == nil {
				return errs.NotFound("订单不存在")
			}
			if order.CustomerID != customer.ID {
				return orderReadOnlyError()
			}
			if !rescheduleAllowed(order.Status) {
				return orderStateError(order.Status, domain.StatusPaid)
			}
			if order.ActualCheckinAt > 0 {
				return orderStateError(order.Status, domain.StatusPaid)
			}
			// Optional hospital change (委托人改医院，§3.9.8): resolve the new hospital master row and
			// update hospital_id / hospital_county_id / hospital_name. orders.county_id (patient
			// county, ownership) is NOT touched.
			version := order.Version
			if hospitalID != "" {
				hosp, herr := s.store.HospitalByID(ctx, hospitalID)
				if herr != nil {
					return herr
				}
				if hosp == nil {
					return validationField("所选医院不存在或已停用", "hospitalId", "not found")
				}
				// Update first (before RescheduleOrder bumps the version); the update itself moves version+1
				// so the subsequent RescheduleOrder must use the new version.
				if hosp.ID != order.HospitalID || hosp.CountyID != order.HospitalCountyID || hosp.Name != order.HospitalName {
					okh, herr := tx.UpdateOrderHospital(ctx, order.ID, version, hosp.ID, hosp.CountyID, hosp.Name, now)
					if herr != nil {
						return herr
					}
					if !okh {
						return concurrentOrderConflict()
					}
					version++
				}
			}
			ok, err := tx.RescheduleOrder(ctx, order.ID, version, in.ScheduledStartAt, in.ScheduledEndAt, now)
			if err != nil {
				return err
			}
			if !ok {
				return concurrentOrderConflict()
			}
			if err := tx.CancelActiveAssignments(ctx, order.ID, now); err != nil {
				return err
			}
			// Re-issue the authorization letter for the new window (same signedAt, expiresAt moved
			// to the new scheduled end + 24h). A no-op when the order predates per-order letters.
			// 每单一行（order_id 唯一，§3.9.6）：改期是【原行续签】，不走 VOID+重插——VOID 只属于
			// 取消/退款路径；先 VOID 再续签会把唯一一行留在 VOID 态且无法复活。
			if err := s.ensureRescheduledAuthorization(ctx, tx, order, in.ScheduledEndAt, now); err != nil {
				return err
			}
			return tx.InsertStatusLog(ctx, &StatusLogRow{
				ID: id.New(), OrderID: order.ID, FromStatus: order.Status, ToStatus: order.Status,
				OperatorType: string(actor.TypeCustomer), OperatorID: p.UserID, OperatorName: maskDisplayName(customer.Name),
				Channel: "app", Reason: rescheduleReason(reason), RequestID: "", CreatedAt: now,
			})
		})
		if err != nil {
			return nil, err
		}
		co, err := s.customerOrderPayload(ctx, orderID)
		if err != nil {
			return nil, err
		}
		return &CustomerOrderWrapper{Order: *co}, nil
	})
}

// ensureRescheduledAuthorization renews the order's authorization letter for the new window.
// T4 真库冒烟修复（2026-12-27）：authorizations 的唯一索引是 UNIQUE(order_id) WHERE deleted_at = 0
// （000001_init.up.sql :2091；docs/数据库设计.md §3.9.6「order_id 唯一、每单一份授权书」），
// 旧的「VOID + 插新行」必然撞 uq_authorizations_order —— 改期改为【原行续签窗口】：保留
// signed_at/evidence/版本快照，仅把 expires_at 延到新服务窗 +24h（取消/退款路径仍走 VOID）。
// Kept best-effort: an order that has no authorization row (created before per-order letters) is
// left untouched, which preserves the legacy path.
func (s *CustomerService) ensureRescheduledAuthorization(ctx context.Context, tx TxStore, order *domain.Order, newEndAt, now int64) error {
	authRepo, ok := s.store.(interface {
		OrderAuthorization(ctx context.Context, orderID string) (*AuthorizationRow, error)
	})
	if !ok {
		return nil
	}
	old, err := authRepo.OrderAuthorization(ctx, order.ID)
	if err != nil {
		return err
	}
	if old == nil {
		return nil
	}
	expires := newEndAt + 24*60*60*1000
	if expires <= now+24*60*60*1000 {
		expires = now + 24*60*60*1000
	}
	return tx.RenewAuthorization(ctx, order.ID, expires, now)
}

func rescheduleReason(reason string) string {
	if reason == "" {
		return "用户改期"
	}
	return "用户改期：" + reason
}

func cancelReason(reason string) string {
	if reason == "" {
		return "用户取消订单"
	}
	return "用户取消订单：" + reason
}

func orderReadOnlyError() error {
	return errs.New(errs.CodeSharedOrderReadOnly, http.StatusForbidden, "共享订单仅下单人可操作", nil)
}

// ConfirmOrder implements POST /api/v1/app/orders/:id/confirm (PENDING_CONFIRM -> COMPLETED).
func (s *CustomerService) ConfirmOrder(
	ctx context.Context, p appctx.Principal, orderID, idemKey, reqHash string, meta RequestMeta,
) (json.RawMessage, error) {
	orderID = strings.TrimSpace(orderID)
	route := "POST /api/v1/app/orders/" + orderID + "/confirm"
	return withIdempotency(ctx, s.store, string(actor.TypeCustomer), p.UserID, route, idemKey, reqHash, func() (any, error) {
		customer, err := s.findCustomer(ctx, p.UserID)
		if err != nil {
			return nil, err
		}
		if customer == nil {
			return nil, errs.NotFound("订单不存在")
		}
		err = s.tx.WithinTx(ctx, func(tx TxStore) error {
			order, err := tx.LockOrder(ctx, orderID)
			if err != nil {
				return err
			}
			if order == nil {
				return errs.NotFound("订单不存在")
			}
			if order.CustomerID != customer.ID {
				return orderReadOnlyError()
			}
			if order.Status != string(domain.StatusPendingConfirm) {
				return orderStateError(order.Status, domain.StatusPendingConfirm)
			}
			now := clock.NowMillis()
			checkout := order.ActualCheckoutAt
			if checkout <= 0 {
				checkout = now
			}
			ok, err := tx.UpdateOrderState(ctx, order.ID, order.Version, domain.StatusCompleted, checkout, now)
			if err != nil {
				return err
			}
			if !ok {
				return concurrentOrderConflict()
			}
			return tx.InsertStatusLog(ctx, &StatusLogRow{
				ID: id.New(), OrderID: order.ID, FromStatus: order.Status, ToStatus: string(domain.StatusCompleted),
				OperatorType: string(actor.TypeCustomer), OperatorID: p.UserID, OperatorName: maskDisplayName(customer.Name),
				Channel: "app", Reason: "家属确认完成", RequestID: meta.RequestID, CreatedAt: now,
			})
		})
		if err != nil {
			return nil, err
		}
		runCompletionHook(ctx, s.completionHook, orderID)
		return s.customerOrderPayload(ctx, orderID)
	})
}

// ReviewOrder implements POST /api/v1/app/orders/:id/reviews (COMPLETED only, once per order).
func (s *CustomerService) ReviewOrder(ctx context.Context, p appctx.Principal, orderID string, in ReviewInput) (*CustomerOrder, error) {
	orderID = strings.TrimSpace(orderID)
	norm, err := normalizeReviewInput(in)
	if err != nil {
		return nil, err
	}
	customer, err := s.findCustomer(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	if customer == nil {
		return nil, errs.NotFound("订单不存在")
	}
	tagsJSON, err := json.Marshal(norm.Tags)
	if err != nil {
		return nil, err
	}
	err = s.tx.WithinTx(ctx, func(tx TxStore) error {
		order, err := tx.LockOrder(ctx, orderID)
		if err != nil {
			return err
		}
		if order == nil {
			return errs.NotFound("订单不存在")
		}
		if order.CustomerID != customer.ID {
			return orderReadOnlyError()
		}
		if order.Status != string(domain.StatusCompleted) {
			return orderStateError(order.Status, domain.StatusCompleted)
		}
		if order.ReviewStars > 0 {
			return errs.Conflict("该订单已评价")
		}
		now := clock.NowMillis()
		ok, err := tx.MarkOrderReviewed(ctx, order.ID, norm.Stars, norm.Text, tagsJSON, now)
		if err != nil {
			return err
		}
		if !ok {
			return concurrentOrderConflict()
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.customerOrderPayload(ctx, orderID)
}

func normalizeOrderTags(raw string) []string {
	var tags []string
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	if err := json.Unmarshal([]byte(raw), &tags); err != nil || tags == nil {
		return []string{}
	}
	return tags
}

func stringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// mapOrderForViewer maps an order for a specific viewer: own orders carry full data; shared orders
// (placed by another member) are read-only and mask amounts, reviewer content and payer detail
// (数据库设计 §3.9.7).
func (s *CustomerService) mapOrderForViewer(row CustomerOrderRow, logs []StatusLogRow, now int64, viewer *CustomerRef) CustomerOrder {
	co := s.mapOrder(row, logs, now)
	isOwn := viewer != nil && row.CustomerID == viewer.ID
	co.IsOwnOrder = isOwn
	co.ReadOnly = !isOwn
	co.PatientMaskedName = co.PatientName
	if isOwn {
		co.OrderedBy = &OrderedByInfo{NameMasked: maskDisplayName(viewer.Name), RelationLabel: "我"}
	} else {
		relLabel := strings.TrimSpace(row.ViewerRelationText)
		if relLabel == "" {
			relLabel = relationCodeLabel(row.ViewerRelationCode)
		}
		co.OrderedBy = &OrderedByInfo{NameMasked: maskDisplayName(row.OrderOwnerName), RelationLabel: relLabel}
		// Shared view: hide payment amounts, payer detail and review content; keep progress timeline.
		co.TotalCents = 0
		co.PaidCents = 0
		co.ReviewStars = nil
		co.ReviewText = nil
		co.ReviewTags = []string{}
		co.Timeline = maskSharedTimeline(co.Timeline)
	}
	return co
}

// maskSharedTimeline strips payment/signing entries from a shared member's timeline (the timeline
// items carry labels only; amount/sign entries are titled 支付/签署).
func maskSharedTimeline(items []OrderTimelineItem) []OrderTimelineItem {
	out := make([]OrderTimelineItem, 0, len(items))
	for _, it := range items {
		if strings.Contains(it.Title, "支付") || strings.Contains(it.Title, "签") {
			continue
		}
		out = append(out, it)
	}
	return out
}

func (s *CustomerService) mapOrder(row CustomerOrderRow, logs []StatusLogRow, now int64) CustomerOrder {
	snap := decodePatientSnapshot(row.PatientSnapshot)
	patientName := strings.TrimSpace(snap.Name)
	if patientName == "" {
		patientName = "患者"
	}
	patientRelation := strings.TrimSpace(snap.Relation)
	if patientRelation == "" {
		patientRelation = "家属"
	}
	age := snap.ageAt(now)
	category := strings.TrimSpace(row.Category)
	if category == "" {
		category = "ESCORT"
	}
	paymentStatus := strings.TrimSpace(row.PaymentStatus)
	if paymentStatus == "" {
		paymentStatus = "UNPAID"
	}
	campus := strings.TrimSpace(row.Campus)
	if campus == "" {
		campus = "门诊楼"
	}
	contractVersion := strings.TrimSpace(row.ContractVersion)
	if contractVersion == "" {
		contractVersion = "v2026-12"
	}
	dateLabel := ""
	if row.ScheduledStartAt > 0 {
		dateLabel = time.UnixMilli(row.ScheduledStartAt).In(cstZone).Format("01-02")
	}
	co := CustomerOrder{
		ID: row.ID, OrderNo: row.OrderNo, SkuCode: row.SkuCode, SkuName: row.SkuName,
		Category: category, Status: row.Status, PaymentStatus: paymentStatus,
		PatientID: row.PatientID, PatientName: patientName, PatientRelation: patientRelation,
		PatientAge: age, PatientGender: normalizeGender(snap.Gender),
		HospitalName: row.HospitalName, HospitalID: row.HospitalID, HospitalCountyID: row.HospitalCountyID, Campus: campus,
		ScheduledDateLabel: dateLabel, ScheduledSlotLabel: formatSlotLabel(row.ScheduledStartAt, row.ScheduledEndAt),
		ScheduledStartAt: row.ScheduledStartAt, ScheduledEndAt: row.ScheduledEndAt,
		TotalCents: row.TotalCents, PaidCents: row.PaidCents, Remark: row.Remark,
		CaregiverTags: []string{}, Timeline: buildOrderTimeline(logs), Photos: []ServicePhoto{},
		ReviewTags: normalizeOrderTags(row.ReviewTagsJSON), ContractVersion: contractVersion,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if row.CaregiverID != "" {
		cid := row.CaregiverID
		cname := row.CaregiverName
		co.CaregiverID = &cid
		if cname != "" {
			co.CaregiverName = &cname
		}
		title := "陪诊员"
		if category == "CARE" {
			title = "护理员"
		}
		co.CaregiverTitle = &title
		stats := fmt.Sprintf("服务 %d 单 · 评分 %.1f", row.CaregiverDone, float64(row.CaregiverRating)/10)
		co.CaregiverStats = &stats
		if s.phones != nil && row.CaregiverPhoneEnc != "" {
			if phone, err := s.phones.Decrypt(row.CaregiverPhoneEnc); err == nil && phone != "" {
				masked := s.phones.MaskPhone(phone)
				co.CaregiverPhoneMasked = stringPtr(masked)
			}
		}
	}
	if row.ActualCheckinAt > 0 {
		at := row.ActualCheckinAt
		dist := row.CheckinDistanceM
		co.CheckinAt = &at
		co.CheckinDistanceM = &dist
	}
	if row.ReviewStars > 0 {
		stars := row.ReviewStars
		co.ReviewStars = &stars
	}
	if strings.TrimSpace(row.ReviewText) != "" {
		text := row.ReviewText
		co.ReviewText = &text
	}
	return co
}


// relationCodeLabel maps the relation enumeration to its default Chinese label (mirrors patient domain).
func relationCodeLabel(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "FATHER":
		return "父亲"
	case "MOTHER":
		return "母亲"
	case "SPOUSE_FATHER":
		return "配偶父亲"
	case "SPOUSE_MOTHER":
		return "配偶母亲"
	case "SPOUSE":
		return "配偶"
	case "CHILD":
		return "子女"
	case "OTHER_RELATIVE":
		return "其他亲属"
	}
	return ""
}

// authorizationScope lists the authorization items for a SKU: derived from the service line name,
// never containing medical-document signing or treatment decisions (数据库设计 §3.9.6).
func authorizationScope(skuCode string) []string {
	base := []string{"下单", "陪同就诊"}
	upper := strings.ToUpper(strings.TrimSpace(skuCode))
	switch {
	case strings.Contains(upper, "ESCORT") || strings.Contains(upper, "VISIT") || strings.Contains(upper, "HALF") || strings.Contains(upper, "FULL"):
		base = append(base, "取号", "陪同检查", "取药", "取报告")
	case strings.Contains(upper, "CARE"):
		base = append(base, "生活照护", "陪同检查")
	}
	return base
}

// buildAuthorizationRow builds the per-order authorization letter row written in the order
// creation transaction. expiresAt = max(scheduled end + 24h, signedAt + 24h) so short-notice orders
// still carry a sane validity window.
func buildAuthorizationRow(orderID, patientID, customerID string, rel *PatientRelationRow, skuCode, version, channel, signerName string, now, scheduledEndAt int64) *AuthorizationRow {
	scopeJSON, _ := json.Marshal(authorizationScope(skuCode))
	evidenceJSON, _ := json.Marshal(map[string]any{
		"channel": channel, "signerName": signerName, "smsVerified": false, "version": version,
	})
	expires := scheduledEndAt + 24*60*60*1000
	if expires <= now+24*60*60*1000 {
		expires = now + 24*60*60*1000
	}
	label := rel.RelationLabel
	if strings.TrimSpace(label) == "" {
		label = relationCodeLabel(rel.RelationCode)
	}
	return &AuthorizationRow{
		ID: id.New(), OrderID: orderID, PatientID: patientID, CustomerID: customerID,
		RelationCode: rel.RelationCode, RelationLabel: label, ScopeJSON: scopeJSON, Version: version,
		EvidenceJSON: evidenceJSON, Status: "SIGNED", SignedAt: now, ExpiresAt: expires,
		CreatedAt: now, UpdatedAt: now,
	}
}
