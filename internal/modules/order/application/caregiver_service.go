package application

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"guard-care/internal/modules/order/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	httptransport "guard-care/internal/shared/transport/http"
)

// ongoingCaregiverStatuses is the default task set returned when the client omits ?status=.
var ongoingCaregiverStatuses = []string{
	string(domain.StatusAssigned), string(domain.StatusAccepted), string(domain.StatusEnRoute),
	string(domain.StatusInService), string(domain.StatusPendingConfirm),
}

// CaregiverService implements the /api/v1/caregiver offer and task use cases.
// Every read starts from order_assignments filtered by the caller's caregiver id, so a caregiver
// can only ever see invitations and orders assigned to them; anything else answers 404.
type CaregiverService struct {
	store      CaregiverStore
	tx         TxRunner
	caregivers CaregiverChecker
	phones     PhoneDecryptor
}

func NewCaregiverService(store CaregiverStore, tx TxRunner, caregivers CaregiverChecker, phones PhoneDecryptor) *CaregiverService {
	return &CaregiverService{store: store, tx: tx, caregivers: caregivers, phones: phones}
}

// patientSnapshot is the desensitized patient snapshot written at order creation.
type patientSnapshot struct {
	PatientID string `json:"patientId"`
	Name      string `json:"name"`
	Gender    string `json:"gender"`
	BirthYear int    `json:"birthYear"`
	Relation  string `json:"relation"`
	RiskLevel string `json:"riskLevel"`
}

func decodePatientSnapshot(raw string) patientSnapshot {
	var snap patientSnapshot
	_ = json.Unmarshal([]byte(raw), &snap)
	return snap
}

func (p patientSnapshot) ageAt(now int64) int {
	if p.BirthYear <= 0 {
		return 0
	}
	age := time.UnixMilli(now).In(cstZone).Year() - p.BirthYear
	if age < 0 {
		return 0
	}
	return age
}

func buildOrderTimeline(logs []StatusLogRow) []OrderTimelineItem {
	out := make([]OrderTimelineItem, 0, len(logs))
	for i, l := range logs {
		last := i == len(logs)-1
		terminal := isTerminalStatus(l.ToStatus)
		out = append(out, OrderTimelineItem{
			TimeLabel: time.UnixMilli(l.CreatedAt).In(cstZone).Format("15:04"),
			Title:     statusLabel(l.ToStatus),
			Desc:      l.Reason,
			Done:      !last || terminal,
			Current:   last && !terminal,
		})
	}
	return out
}

func categoryLabelCN(category string) string {
	switch strings.ToUpper(strings.TrimSpace(category)) {
	case "ESCORT":
		return "陪诊"
	case "CARE":
		return "陪护"
	}
	return strings.TrimSpace(category)
}

// slotHours rounds a scheduled window up to whole hours (0 when the window is missing).
func slotHours(startAt, endAt int64) int {
	if startAt <= 0 || endAt <= startAt {
		return 0
	}
	ms := endAt - startAt
	h := ms / (60 * 60 * 1000)
	if ms%(60*60*1000) > 0 {
		h++
	}
	return int(h)
}

// careTimeLabel prefixes the shared slot label with the calendar day (今天/明天/MM-DD).
func careTimeLabel(startAt, endAt, now int64) string {
	slot := formatSlotLabel(startAt, endAt)
	if startAt <= 0 {
		return slot
	}
	s := time.UnixMilli(startAt).In(cstZone)
	d := time.UnixMilli(now).In(cstZone)
	day := ""
	switch {
	case s.Format("2006-01-02") == d.Format("2006-01-02"):
		day = "今天"
	case s.Format("2006-01-02") == d.AddDate(0, 0, 1).Format("2006-01-02"):
		day = "明天"
	default:
		day = s.Format("01-02")
	}
	if slot == "" {
		return day
	}
	return day + " " + slot
}

// payCentsOf is the caregiver-side amount snapshot: order_items total, falling back to the order
// total when an order was created without item rows. The commission is deliberately NOT derived
// here: 抽成在订单完成计提时才产生（docs/API契约与接口清单.md §2.7.5），接单前的报价只给基数，
// 所以 platformFeeCents 恒为 0 且 payNote 指向结算单，而不是按当前费率编一个尚未成立的分成。
// 需要看金额的是 GET /api/v1/caregiver/earnings，且自 PRE-28 起它直读 caregiver_earnings 账本快照，
// 不再按当前费率试算（caregiver_earnings.go）。
func payCentsOf(itemCents, orderTotalCents int64) int64 {
	if itemCents > 0 {
		return itemCents
	}
	return orderTotalCents
}

func offerPatientLine(snap patientSnapshot, now int64) string {
	parts := make([]string, 0, 3)
	if age := snap.ageAt(now); age > 0 {
		parts = append(parts, strconv.Itoa(age)+"岁")
	}
	if g := strings.TrimSpace(snap.Gender); g != "" {
		parts = append(parts, g)
	}
	if strings.ToUpper(strings.TrimSpace(snap.RiskLevel)) == "HIGH" {
		parts = append(parts, "高风险")
	}
	if len(parts) == 0 {
		return "患者信息见订单详情"
	}
	return strings.Join(parts, " · ")
}

func mapOffer(row OfferRow, now int64) OfferDTO {
	snap := decodePatientSnapshot(row.PatientSnapshot)
	patientName := strings.TrimSpace(snap.Name)
	if patientName == "" {
		patientName = "患者"
	}
	hospital := strings.TrimSpace(row.HospitalName)
	campus := strings.TrimSpace(row.Campus)
	if campus == "" {
		campus = "门诊楼"
	}
	category := strings.TrimSpace(row.Category)
	if category == "" {
		category = "ESCORT"
	}
	requirements := make([]string, 0, 2)
	if row.RequiresCareAide {
		requirements = append(requirements, "需护理员等级证")
	}
	if remark := strings.TrimSpace(row.Remark); remark != "" {
		requirements = append(requirements, remark)
	}
	if len(requirements) == 0 {
		requirements = append(requirements, "无特殊要求")
	}
	title := strings.TrimSpace(row.SkuName)
	if title == "" {
		title = categoryLabelCN(category)
	}
	return OfferDTO{
		ID:               row.AssignmentID,
		CategoryLabel:    categoryLabelCN(category),
		CategoryFilter:   category,
		Title:            title,
		TimeLabel:        careTimeLabel(row.ScheduledStartAt, row.ScheduledEndAt, now),
		Location:         hospital + " · " + campus,
		DistanceKm:       0,
		Tags:             []string{},
		PayCents:         payCentsOf(row.ServiceCents, row.TotalCents),
		PayNote:          "以结算单为准",
		PatientName:      patientName,
		PatientLine:      offerPatientLine(snap, now),
		RequirementLine:  strings.Join(requirements, " · "),
		ExpiresAtMs:      row.ExpiresAt,
		SkuName:          strings.TrimSpace(row.SkuName),
		DurationHours:    slotHours(row.ScheduledStartAt, row.ScheduledEndAt),
		RequiresCareAide: row.RequiresCareAide,
		OrderPaidCents:   row.PaidCents,
		PlatformFeeCents: 0, // 未完成：抽成在完成计提时才产生，接单前不预估
	}
}

// mapTask renders one caregiver task. rec is the fulfilment record (nil before check-in): it supplies
// the checklist state, notes and handover flags that slice A returned as empty values.
func (s *CaregiverService) mapTask(row CustomerOrderRow, logs []StatusLogRow, rec *ServiceRecordRow, now int64) CaregiverTaskDTO {
	snap := decodePatientSnapshot(row.PatientSnapshot)
	patientName := strings.TrimSpace(snap.Name)
	if patientName == "" {
		patientName = "患者"
	}
	hospital := strings.TrimSpace(row.HospitalName)
	campus := strings.TrimSpace(row.Campus)
	if campus == "" {
		campus = "门诊楼"
	}
	category := strings.TrimSpace(row.Category)
	if category == "" {
		category = "ESCORT"
	}
	dto := CaregiverTaskDTO{
		ID: row.ID, OrderNo: row.OrderNo,
		SkuName: func() string {
			if n := strings.TrimSpace(row.SkuName); n != "" {
				return n
			}
			return categoryLabelCN(category)
		}(),
		PatientName:  patientName,
		PatientLine:  offerPatientLine(snap, now),
		PatientNote:  strings.TrimSpace(row.Remark),
		FamilyLine:   "家属 " + strings.TrimSpace(row.CustomerName),
		HospitalName: hospital, Campus: campus,
		AddressLine:      hospital + " · " + campus,
		LocationLine:     hospital + " · " + campus,
		TimeLabel:        careTimeLabel(row.ScheduledStartAt, row.ScheduledEndAt, now),
		ScheduledStartAt: row.ScheduledStartAt, ScheduledEndAt: row.ScheduledEndAt,
		Status: row.Status, StatusLabel: statusLabel(row.Status),
		// 0 = 尚未计提（非「平台免抽成」）；完成后的费率试算见 earnings 视图。
		PayCents: payCentsOf(row.ServiceCents, row.TotalCents), OrderPaidCents: row.PaidCents, PlatformFeeCents: 0,
		Tasks: mapTaskItems(rec), Photos: []ServicePhoto{},
		History:          isTerminalStatus(row.Status),
		SettlementStatus: "",
		Timeline:         buildOrderTimeline(logs),
		DistanceM:        0,
	}
	if rec != nil {
		dto.Note = rec.Note
		dto.HandoverNote = rec.HandoverNote
		dto.NotifyWay = rec.NotifyWay
		dto.HandoverSubmitted = rec.SubmittedAt > 0
		if rec.FamilyConfirmedAt > 0 {
			dto.SignedAtLabel = time.UnixMilli(rec.FamilyConfirmedAt).In(cstZone).Format("MM-DD 15:04")
		}
		// 0 keeps the documented "服务端未计算" meaning: an unchecked fence never reports a distance.
		if rec.FenceChecked {
			dto.DistanceM = rec.CheckinDistanceM
		}
		if rec.CheckinAt > 0 {
			at, dist := rec.CheckinAt, rec.CheckinDistanceM
			dto.CheckinAt, dto.CheckinDistanceM = &at, &dist
		}
	}
	if strings.TrimSpace(dto.FamilyLine) == "家属" {
		dto.FamilyLine = "家属"
	}
	if row.ActualCheckinAt > 0 {
		at := row.ActualCheckinAt
		dist := row.CheckinDistanceM
		dto.CheckinAt = &at
		dto.CheckinDistanceM = &dist
	}
	if row.ReviewStars > 0 {
		stars := row.ReviewStars
		dto.ReviewStars = &stars
	}
	if text := strings.TrimSpace(row.ReviewText); text != "" {
		dto.ReviewText = &text
	}
	if s.phones != nil && row.CustomerPhoneEnc != "" {
		if phone, err := s.phones.Decrypt(row.CustomerPhoneEnc); err == nil && phone != "" {
			dto.FamilyPhoneMasked = s.phones.MaskPhone(phone)
		}
	}
	return dto
}

// notFoundOffer hides both "no such invitation" and "invitation assigned to someone else".
func notFoundOffer() error {
	return errs.NotFound("邀约不存在或不属于你")
}

func offerExpiredError() error {
	return errs.New(errs.CodeDispatchOfferExpired, http.StatusConflict, "邀约已过期或已被处理，请刷新邀约列表", nil)
}

// caregiverScope returns the isolation key taken from the verified session only; an empty id means
// the session was not resolved to a caregiver archive and must not reach any query.
func caregiverScope(p httptransport.Principal) (string, error) {
	cgID := strings.TrimSpace(p.CaregiverID)
	if cgID == "" {
		return "", errs.Unauthorized(errs.CodeUnauthorized, "未登录或登录已失效")
	}
	return cgID, nil
}

// ListOffers implements GET /api/v1/caregiver/offers.
// The client model is a bare list (ApiEnvelope<List<Offer>>), so the body is an array on purpose.
// "Only actionable invitations" is enforced once, in the SQL WHERE (own caregiver, status OFFERED,
// expires_at > now, order still ASSIGNED); repeating it here would only add a second, untestable copy.
func (s *CaregiverService) ListOffers(ctx context.Context, p httptransport.Principal, cursor string, limit int) ([]OfferDTO, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	cgID, err := caregiverScope(p)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	rows, _, _, err := s.store.ListOffers(ctx, cgID, now, strings.TrimSpace(cursor), limit)
	if err != nil {
		return nil, err
	}
	out := make([]OfferDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapOffer(row, now))
	}
	return out, nil
}

// AcceptOffer implements POST /api/v1/caregiver/offers/:id/accept.
// Concurrency: the order row lock serialises racing accepts and the conditional assignment update
// lets exactly one of them win; the loser sees 409 / 43002.
func (s *CaregiverService) AcceptOffer(ctx context.Context, p httptransport.Principal, offerID string, meta RequestMeta) (*CaregiverTaskDTO, error) {
	cgID, err := caregiverScope(p)
	if err != nil {
		return nil, err
	}
	offerID = strings.TrimSpace(offerID)
	offer, err := s.store.GetOffer(ctx, offerID, cgID)
	if err != nil {
		return nil, err
	}
	if offer == nil {
		return nil, notFoundOffer()
	}
	now := clock.NowMillis()
	err = s.tx.WithinTx(ctx, func(tx TxStore) error {
		order, err := tx.LockOrder(ctx, offer.OrderID)
		if err != nil {
			return err
		}
		if order == nil {
			return notFoundOffer()
		}
		assignment, err := tx.GetAssignmentByID(ctx, offerID)
		if err != nil {
			return err
		}
		if assignment == nil || assignment.CaregiverID != cgID {
			return notFoundOffer()
		}
		if assignment.Status != "OFFERED" || assignment.ExpiresAt <= now {
			return offerExpiredError()
		}
		if order.Status != string(domain.StatusAssigned) {
			return offerExpiredError()
		}
		// Same hard gate the back-office dispatch uses: account status, county, unexpired credentials.
		brief, err := s.caregivers.CheckAssignable(ctx, cgID, order.CountyID, offer.RequiresCareAide, now)
		if err != nil {
			return err
		}
		ok, err := tx.AcceptAssignment(ctx, offerID, now)
		if err != nil {
			return err
		}
		if !ok {
			return offerExpiredError()
		}
		advanced, err := tx.UpdateOrderState(ctx, order.ID, order.Version, domain.StatusAccepted, 0, now)
		if err != nil {
			return err
		}
		if !advanced {
			return offerExpiredError()
		}
		operatorName := strings.TrimSpace(p.Name)
		if operatorName == "" {
			if brief != nil && strings.TrimSpace(brief.Name) != "" {
				operatorName = brief.Name
			} else {
				operatorName = "陪护员"
			}
		}
		return tx.InsertStatusLog(ctx, &StatusLogRow{
			ID: id.New(), OrderID: order.ID, FromStatus: order.Status, ToStatus: string(domain.StatusAccepted),
			OperatorType: string(actor.TypeCaregiver), OperatorID: p.UserID, OperatorName: operatorName,
			Channel: "caregiver", Reason: "陪护员接受指派", RequestID: meta.RequestID, CreatedAt: now,
		})
	})
	if err != nil {
		return nil, err
	}
	return s.taskDetail(ctx, cgID, offer.OrderID, now)
}

// RejectOffer implements POST /api/v1/caregiver/offers/:id/reject: the invitation becomes REJECTED
// and the order returns to DISPATCHING so the station can re-dispatch it.
func (s *CaregiverService) RejectOffer(ctx context.Context, p httptransport.Principal, offerID, rawReason string, meta RequestMeta) (*RejectResult, error) {
	cgID, err := caregiverScope(p)
	if err != nil {
		return nil, err
	}
	reason, err := validateReason(rawReason, true)
	if err != nil {
		return nil, err
	}
	offerID = strings.TrimSpace(offerID)
	offer, err := s.store.GetOffer(ctx, offerID, cgID)
	if err != nil {
		return nil, err
	}
	if offer == nil {
		return nil, notFoundOffer()
	}
	now := clock.NowMillis()
	err = s.tx.WithinTx(ctx, func(tx TxStore) error {
		order, err := tx.LockOrder(ctx, offer.OrderID)
		if err != nil {
			return err
		}
		if order == nil {
			return notFoundOffer()
		}
		assignment, err := tx.GetAssignmentByID(ctx, offerID)
		if err != nil {
			return err
		}
		if assignment == nil || assignment.CaregiverID != cgID {
			return notFoundOffer()
		}
		if assignment.Status != "OFFERED" {
			return offerExpiredError()
		}
		if order.Status != string(domain.StatusAssigned) {
			return offerExpiredError()
		}
		ok, err := tx.RejectAssignment(ctx, offerID, reason, now)
		if err != nil {
			return err
		}
		if !ok {
			return offerExpiredError()
		}
		advanced, err := tx.UpdateOrderState(ctx, order.ID, order.Version, domain.StatusDispatching, 0, now)
		if err != nil {
			return err
		}
		if !advanced {
			return offerExpiredError()
		}
		operatorName := strings.TrimSpace(p.Name)
		if operatorName == "" {
			operatorName = "陪护员"
		}
		return tx.InsertStatusLog(ctx, &StatusLogRow{
			ID: id.New(), OrderID: order.ID, FromStatus: order.Status, ToStatus: string(domain.StatusDispatching),
			OperatorType: string(actor.TypeCaregiver), OperatorID: p.UserID, OperatorName: operatorName,
			Channel: "caregiver", Reason: "陪护员拒单：" + reason, RequestID: meta.RequestID, CreatedAt: now,
		})
	})
	if err != nil {
		return nil, err
	}
	return &RejectResult{Message: "已拒绝该邀约，订单已回到待派单"}, nil
}

// ListTasks implements GET /api/v1/caregiver/orders?status=.
func (s *CaregiverService) ListTasks(ctx context.Context, p httptransport.Principal, status, cursor string, limit int) (*CaregiverTaskList, error) {
	statuses := ongoingCaregiverStatuses
	if status = strings.TrimSpace(strings.ToUpper(status)); status != "" {
		if _, ok := domain.ParseStatus(status); !ok {
			return nil, validationField("status 不合法", "status", "unknown order status")
		}
		statuses = []string{status}
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	cgID, err := caregiverScope(p)
	if err != nil {
		return nil, err
	}
	rows, next, more, err := s.store.ListCaregiverOrders(ctx, cgID, statuses, strings.TrimSpace(cursor), limit)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	out := &CaregiverTaskList{Items: make([]CaregiverTaskDTO, 0, len(rows)), NextCursor: next, HasMore: more}
	for _, row := range rows {
		logs, err := s.store.StatusLogs(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		rec, err := s.store.ServiceRecord(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, s.mapTask(row, logs, rec, now))
	}
	return out, nil
}

func (s *CaregiverService) taskDetail(ctx context.Context, cgID, orderID string, now int64) (*CaregiverTaskDTO, error) {
	row, err := s.store.GetCaregiverOrder(ctx, orderID, cgID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("订单不存在或不属于你")
	}
	logs, err := s.store.StatusLogs(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	rec, err := s.store.ServiceRecord(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	dto := s.mapTask(*row, logs, rec, now)
	return &dto, nil
}

// TaskDetail implements GET /api/v1/caregiver/orders/:id (non-assigned orders answer 404).
func (s *CaregiverService) TaskDetail(ctx context.Context, p httptransport.Principal, orderID string) (*CaregiverTaskDTO, error) {
	cgID, err := caregiverScope(p)
	if err != nil {
		return nil, err
	}
	return s.taskDetail(ctx, cgID, strings.TrimSpace(orderID), clock.NowMillis())
}

// mapTaskItems converts the stored service_records.tasks snapshot into the client payload.
// doneAtLabel is the server-side 东八区 clock rendering of doneAt (the client has no formatter).
func mapTaskItems(rec *ServiceRecordRow) []CaregiverTaskItemDTO {
	if rec == nil {
		return []CaregiverTaskItemDTO{}
	}
	items := decodeTasks(rec.TasksRaw)
	out := make([]CaregiverTaskItemDTO, 0, len(items))
	for _, it := range items {
		dto := CaregiverTaskItemDTO{ID: it.ID, Title: it.Title, Hint: it.Hint, Done: it.Done}
		if it.Done && it.DoneAt > 0 {
			label := time.UnixMilli(it.DoneAt).In(cstZone).Format("15:04")
			dto.DoneAtLabel = &label
		}
		out = append(out, dto)
	}
	return out
}
