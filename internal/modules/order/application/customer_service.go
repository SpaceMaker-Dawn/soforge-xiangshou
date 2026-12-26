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
	httptransport "guard-care/internal/shared/transport/http"
)

const (
	idempotencyTTLMs     = int64(24 * 60 * 60 * 1000)
	maxIdempotencyKeyLen = 128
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
		HospitalName:     strings.TrimSpace(in.HospitalName),
		ScheduledStartAt: in.ScheduledStartAt,
		ScheduledEndAt:   in.ScheduledEndAt,
		Remark:           strings.TrimSpace(in.Remark),
		ConsentVersion:   strings.TrimSpace(in.ConsentVersion),
		ContractVersion:  strings.TrimSpace(in.ContractVersion),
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

// withIdempotency reserves a key, runs fn once and replays the stored response for identical retries.
func (s *CustomerService) withIdempotency(
	ctx context.Context, actorID, route, key, reqHash string,
	fn func() (any, error),
) (json.RawMessage, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, validationField("缺少 Idempotency-Key 请求头", "Idempotency-Key", "required")
	}
	if len(key) > maxIdempotencyKeyLen {
		return nil, validationField("Idempotency-Key 过长", "Idempotency-Key", "too long")
	}
	now := clock.NowMillis()
	existing, err := s.store.FindIdempotency(ctx, string(actor.TypeCustomer), actorID, route, key)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.ExpiresAt > now {
		return replayIdempotency(existing, reqHash)
	}
	if existing != nil {
		_ = s.store.DeleteIdempotency(ctx, existing.ID)
	}
	rec := &IdempotencyRecord{
		ID: id.New(), ActorType: string(actor.TypeCustomer), ActorID: actorID, Route: route,
		IdemKey: key, RequestHash: reqHash, ResponseStatus: 0, ResponseBody: []byte("{}"),
		CreatedAt: now, ExpiresAt: now + idempotencyTTLMs,
	}
	if err := s.store.InsertIdempotency(ctx, rec); err != nil {
		cur, ferr := s.store.FindIdempotency(ctx, string(actor.TypeCustomer), actorID, route, key)
		if ferr == nil && cur != nil {
			return replayIdempotency(cur, reqHash)
		}
		return nil, err
	}
	payload, err := fn()
	if err != nil {
		_ = s.store.DeleteIdempotency(ctx, rec.ID)
		return nil, err
	}
	data, err := json.Marshal(payload)
	if err != nil {
		_ = s.store.DeleteIdempotency(ctx, rec.ID)
		return nil, err
	}
	if err := s.store.UpdateIdempotencyResponse(ctx, rec.ID, http.StatusOK, data); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

func replayIdempotency(rec *IdempotencyRecord, reqHash string) (json.RawMessage, error) {
	if rec.RequestHash != reqHash {
		return nil, errs.Conflict("该 Idempotency-Key 已用于不同的请求内容")
	}
	if rec.ResponseStatus == 0 || len(rec.ResponseBody) == 0 {
		return nil, errs.Conflict("请求正在处理中，请稍后重试")
	}
	return json.RawMessage(rec.ResponseBody), nil
}

func (s *CustomerService) findCustomer(ctx context.Context, userID string) (*CustomerRef, error) {
	return s.store.FindCustomerByUser(ctx, strings.TrimSpace(userID))
}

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
	return &co, nil
}

// CreateOrder implements POST /api/v1/app/orders (Idempotency-Key required; server re-prices from catalog).
func (s *CustomerService) CreateOrder(
	ctx context.Context, p httptransport.Principal, idemKey, reqHash string,
	in CreateCustomerOrderInput, meta RequestMeta,
) (json.RawMessage, error) {
	route := "POST /api/v1/app/orders"
	return s.withIdempotency(ctx, p.UserID, route, idemKey, reqHash, func() (any, error) {
		norm, err := normalizeCreateOrderInput(in, s.consentVersion, s.contractVersion)
		if err != nil {
			return nil, err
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
		// Do not reveal whether a patient belongs to another customer: always 404.
		if patient == nil || patient.CustomerID != customer.ID {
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
		patientSnap, err := json.Marshal(map[string]any{
			"patientId": patient.ID, "name": maskDisplayName(patient.Name), "gender": normalizeGender(patient.Gender),
			"birthYear": patient.BirthYear, "riskLevel": riskLevel, "relation": "家属",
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
				PatientID: patient.ID, HospitalName: norm.HospitalName, Campus: "门诊楼", Remark: norm.Remark,
				ConsentVersion: norm.ConsentVersion, ContractVersion: norm.ContractVersion,
				PriceBookID: price.PriceBookID, PriceBookVersion: price.PriceBookVersion,
				PriceSnapshotJSON: priceSnap, PatientSnapshotJSON: patientSnap,
				StatusLog: &StatusLogRow{
					ID: id.New(), OrderID: orderID, FromStatus: string(domain.StatusDraft),
					ToStatus: string(domain.StatusPendingPay), OperatorType: string(actor.TypeCustomer),
					OperatorID: p.UserID, OperatorName: maskDisplayName(customer.Name), Channel: "app",
					Reason: "提交订单", RequestID: meta.RequestID, CreatedAt: now,
				},
				CreatedAt: now, UpdatedAt: now,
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

// ListOrders implements GET /api/v1/app/orders.
func (s *CustomerService) ListOrders(ctx context.Context, p httptransport.Principal, status, cursor string, limit int) (*CustomerOrderList, error) {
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
	rows, next, more, err := s.store.ListCustomerOrders(ctx, customer.ID, status, strings.TrimSpace(cursor), limit)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	out.Items = make([]CustomerOrder, 0, len(rows))
	for _, row := range rows {
		logs, err := s.store.StatusLogs(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, s.mapOrder(row, logs, now))
	}
	out.NextCursor = next
	out.HasMore = more
	return out, nil
}

// OrderDetail implements GET /api/v1/app/orders/:id (non-owner returns 404).
func (s *CustomerService) OrderDetail(ctx context.Context, p httptransport.Principal, orderID string) (*CustomerOrder, error) {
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
	if row == nil || row.CustomerID != customer.ID {
		return nil, errs.NotFound("订单不存在")
	}
	logs, err := s.store.StatusLogs(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	co := s.mapOrder(*row, logs, clock.NowMillis())
	return &co, nil
}

// ConfirmOrder implements POST /api/v1/app/orders/:id/confirm (PENDING_CONFIRM -> COMPLETED).
func (s *CustomerService) ConfirmOrder(
	ctx context.Context, p httptransport.Principal, orderID, idemKey, reqHash string, meta RequestMeta,
) (json.RawMessage, error) {
	orderID = strings.TrimSpace(orderID)
	route := "POST /api/v1/app/orders/" + orderID + "/confirm"
	return s.withIdempotency(ctx, p.UserID, route, idemKey, reqHash, func() (any, error) {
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
			if order == nil || order.CustomerID != customer.ID {
				return errs.NotFound("订单不存在")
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
		return s.customerOrderPayload(ctx, orderID)
	})
}

// ReviewOrder implements POST /api/v1/app/orders/:id/reviews (COMPLETED only, once per order).
func (s *CustomerService) ReviewOrder(ctx context.Context, p httptransport.Principal, orderID string, in ReviewInput) (*CustomerOrder, error) {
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
		if order == nil || order.CustomerID != customer.ID {
			return errs.NotFound("订单不存在")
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

func (s *CustomerService) mapOrder(row CustomerOrderRow, logs []StatusLogRow, now int64) CustomerOrder {
	var snap struct {
		PatientID string `json:"patientId"`
		Name      string `json:"name"`
		Gender    string `json:"gender"`
		BirthYear int    `json:"birthYear"`
		Relation  string `json:"relation"`
		RiskLevel string `json:"riskLevel"`
	}
	_ = json.Unmarshal([]byte(row.PatientSnapshot), &snap)
	patientName := strings.TrimSpace(snap.Name)
	if patientName == "" {
		patientName = "患者"
	}
	patientRelation := strings.TrimSpace(snap.Relation)
	if patientRelation == "" {
		patientRelation = "家属"
	}
	age := 0
	if snap.BirthYear > 0 {
		age = time.UnixMilli(now).In(cstZone).Year() - snap.BirthYear
		if age < 0 {
			age = 0
		}
	}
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
		HospitalName: row.HospitalName, Campus: campus,
		ScheduledDateLabel: dateLabel, ScheduledSlotLabel: formatSlotLabel(row.ScheduledStartAt, row.ScheduledEndAt),
		ScheduledStartAt: row.ScheduledStartAt, ScheduledEndAt: row.ScheduledEndAt,
		TotalCents: row.TotalCents, PaidCents: row.PaidCents, Remark: row.Remark,
		CaregiverTags: []string{}, Timeline: []OrderTimelineItem{}, Photos: []ServicePhoto{},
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
	for i, l := range logs {
		last := i == len(logs)-1
		terminal := isTerminalStatus(l.ToStatus)
		co.Timeline = append(co.Timeline, OrderTimelineItem{
			TimeLabel: time.UnixMilli(l.CreatedAt).In(cstZone).Format("15:04"),
			Title:     statusLabel(l.ToStatus),
			Desc:      l.Reason,
			Done:      !last || terminal,
			Current:   last && !terminal,
		})
	}
	return co
}
