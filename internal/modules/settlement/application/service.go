package application

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/fee"
	"guard-care/internal/shared/kernel/id"
	"guard-care/internal/shared/kernel/idem"
	httptransport "guard-care/internal/shared/transport/http"
)

const dayMs = int64(24 * 60 * 60 * 1000)

var (
	ErrNoSettleable    = errors.New("no settleable earnings")
	ErrBatchNotPending = errors.New("settlement batch is not pending")
)

type RequestMeta struct {
	IP        string
	RequestID string
}

type AuditEntry struct {
	Actor      actor.Actor
	Action     string
	Resource   string
	ResourceID string
	CountyID   string
	RequestID  string
	IP         string
	Detail     map[string]any
}

type AuditRecorder interface {
	Record(ctx context.Context, entry AuditEntry) error
}

type EarningItem struct {
	ID               string `json:"id"`
	OrderID          string `json:"orderId"`
	OrderNo          string `json:"orderNo"`
	SkuName          string `json:"skuName"`
	CaregiverID      string `json:"caregiverId"`
	CaregiverName    string `json:"caregiverName"`
	CountyID         string `json:"countyId"`
	CompletedAt      int64  `json:"completedAt"`
	GrossCents       int64  `json:"grossCents"`
	PlatformFeeCents int64  `json:"platformFeeCents"`
	NetCents         int64  `json:"netCents"`
	DeductedCents    int64  `json:"deductedCents"`
	PayableCents     int64  `json:"payableCents"`
	Status           string `json:"status"`
	AvailableAt      int64  `json:"availableAt"`
	SettlementItemID string `json:"settlementItemId"`
	FrozenReason     string `json:"frozenReason"`
	// 以下六项由 PRE-28 起随账本读一起带出（接单端收益需要项目/患者标签与订单实付，后台同值）。
	// 都是新增字段：GET /api/v1/admin/settlements/earnings 既有字段的名称与含义未变。
	Category       string `json:"category"`
	ItemName       string `json:"itemName"`
	PatientName    string `json:"patientName"`
	OrderPaidCents int64  `json:"orderPaidCents"`
	RefundedCents  int64  `json:"refundedCents"`
	PaidAt         int64  `json:"paidAt"`
}

type BatchRow struct {
	ID            string `json:"id"`
	BatchNo       string `json:"batchNo"`
	CountyID      string `json:"countyId"`
	PeriodStart   int64  `json:"periodStart"`
	PeriodEnd     int64  `json:"periodEnd"`
	Status        string `json:"status"`
	TotalCents    int64  `json:"totalCents"`
	ItemCount     int    `json:"itemCount"`
	CreatedByName string `json:"createdByName"`
	PaidAt        int64  `json:"paidAt"`
	PayoutRef     string `json:"payoutRef"`
	CreatedAt     int64  `json:"createdAt"`
}

type BatchItem struct {
	ID            string `json:"id"`
	CaregiverID   string `json:"caregiverId"`
	CaregiverName string `json:"caregiverName"`
	AmountCents   int64  `json:"amountCents"`
	ItemCount     int    `json:"itemCount"`
	Status        string `json:"status"`
	PayoutRef     string `json:"payoutRef"`
	PaidAt        int64  `json:"paidAt"`
}

type BatchDetail struct {
	BatchRow
	Items []BatchItem `json:"items"`
}

type BatchList struct {
	Items      []BatchRow `json:"items"`
	NextCursor string     `json:"nextCursor"`
	HasMore    bool       `json:"hasMore"`
}

type EarningList struct {
	Items      []EarningItem `json:"items"`
	NextCursor string        `json:"nextCursor"`
	HasMore    bool          `json:"hasMore"`
}

type CreateBatchInput struct {
	CountyID    string `json:"countyId"`
	PeriodStart int64  `json:"periodStart"`
	PeriodEnd   int64  `json:"periodEnd"`
}

type ConfirmPaidInput struct {
	PayoutRef string `json:"payoutRef"`
	PaidAtMs  int64  `json:"paidAtMs"`
}

// OrderEarningFacts is the order data the accrual needs (read through an adapter to avoid cross-module
// table access in the application layer).
type OrderEarningFacts struct {
	OrderID         string
	CountyID        string
	CaregiverID     string
	TotalCents      int64
	PaidCents       int64
	RefundedCents   int64
	CompletedAt     int64
	ServiceCents    int64
	HasOpenIncident bool
}

type Repo interface {
	OrderFacts(ctx context.Context, orderID string) (*OrderEarningFacts, error)
	FindEarningByOrder(ctx context.Context, orderID string) (*EarningItem, error)
	InsertEarning(ctx context.Context, e *EarningItem) error
	FreezeEarning(ctx context.Context, orderID, reason string) (*EarningItem, error)
	UnfreezeOrDeduct(ctx context.Context, orderID string, deductCents int64, incidentID string, now int64) error
	InsertLedger(ctx context.Context, orderID, refID, bizType string, lines []LedgerLine) error
	ListBatches(ctx context.Context, countyID, status, cursor string, limit int) ([]BatchRow, string, bool, error)
	GetBatch(ctx context.Context, id string) (*BatchDetail, error)
	CreateBatch(ctx context.Context, countyID string, periodStart, periodEnd, now int64, createdBy string) (*BatchDetail, error)
	ConfirmPaid(ctx context.Context, batchID, payoutRef string, paidAt int64, actorID string) (*BatchDetail, error)
	ListEarnings(ctx context.Context, countyID, status, caregiverID string, from, to int64, cursor string, limit int) ([]EarningItem, string, bool, error)
}

type LedgerLine struct {
	Account   string
	Direction string
	Amount    int64
}

type Service struct {
	repo  Repo
	audit AuditRecorder
	// fees 是平台抽成费率的唯一读取面（platform_fee_settings 单活行，migrations/000017）。
	// idem 复用订单模块已实现的 idempotency_keys 存储（internal/bootstrap/app.go 注入同一个对象）。
	fees FeeStore
	idem idem.Store
	// defaultFeeBps 只在「库里还没有活行」时生效：它来自 config.yaml 的 settlement.platformFeeBps，
	// 自 2026-12-26 裁决起降级为缺省值 / cmd/bootstrap 首次 seed，改 yaml 不再影响已落库值
	// （docs/API契约与接口清单.md §2.7.5）。
	defaultFeeBps int
	holdDays      int
	now           func() int64
}

// NewService wires the settlement use cases. platformFeeBps is the config default (fallback + seed),
// not the operating value: every accrual reads the live row through FeeStore when one exists.
func NewService(repo Repo, audit AuditRecorder, fees FeeStore, keys idem.Store, platformFeeBps, holdDays int) *Service {
	if platformFeeBps <= 0 || !fee.ValidBps(platformFeeBps) {
		// 0 在库内是合法的「免抽成」，但在 yaml 里更像漏配，因此缺省仍回落 20%（口径见 fee.DefaultBps）。
		platformFeeBps = fee.DefaultBps
	}
	if holdDays <= 0 {
		holdDays = 7
	}
	return &Service{
		repo: repo, audit: audit, fees: fees, idem: keys,
		defaultFeeBps: platformFeeBps, holdDays: holdDays, now: clock.NowMillis,
	}
}

// Accrue creates the caregiver earning when an order first reaches COMPLETED. Idempotent.
func (s *Service) Accrue(ctx context.Context, orderID string) error {
	existing, err := s.repo.FindEarningByOrder(ctx, orderID)
	if err != nil {
		return err
	}
	if existing != nil {
		return nil
	}
	facts, err := s.repo.OrderFacts(ctx, orderID)
	if err != nil || facts == nil || facts.CaregiverID == "" || facts.CompletedAt <= 0 {
		return err
	}
	bps, err := s.platformFeeBps(ctx)
	if err != nil {
		return err
	}
	gross := fee.AccrualBaseCents(facts.ServiceCents, facts.TotalCents, facts.PaidCents, facts.RefundedCents)
	feeCents := fee.Cents(gross, bps)
	status := "ACCRUED"
	reason := ""
	if facts.HasOpenIncident {
		status = "FROZEN"
		reason = "INCIDENT"
	}
	e := &EarningItem{
		ID: id.New(), OrderID: facts.OrderID, CaregiverID: facts.CaregiverID, CountyID: facts.CountyID,
		CompletedAt: facts.CompletedAt, GrossCents: gross, PlatformFeeCents: feeCents, NetCents: gross - feeCents,
		PayableCents: gross - feeCents, Status: status, FrozenReason: reason,
		AvailableAt: facts.CompletedAt + int64(s.holdDays)*dayMs,
	}
	if err := s.repo.InsertEarning(ctx, e); err != nil {
		if errs.IsUniqueViolation(err) {
			return nil
		}
		return err
	}
	return nil
}

// FreezeForIncident freezes the unsettled earning of the order and returns the frozen amount.
func (s *Service) FreezeForIncident(ctx context.Context, orderID string) (int64, error) {
	e, err := s.repo.FreezeEarning(ctx, orderID, "INCIDENT")
	if err != nil || e == nil {
		return 0, err
	}
	amt := e.NetCents - e.DeductedCents
	if amt < 0 {
		amt = 0
	}
	return amt, nil
}

// ReleaseForIncident applies the closing verdict to the earning.
func (s *Service) ReleaseForIncident(ctx context.Context, orderID, result string, deductCents int64, incidentID string) error {
	if deductCents < 0 {
		deductCents = 0
	}
	return s.repo.UnfreezeOrDeduct(ctx, orderID, deductCents, incidentID, s.now())
}

// RecordPayment writes the double-entry ledger lines for a successful payment.
func (s *Service) RecordPayment(ctx context.Context, orderID, paymentOrderID string, totalCents, serviceCents int64) error {
	if totalCents <= 0 {
		return nil
	}
	if serviceCents < 0 {
		serviceCents = 0
	}
	if serviceCents > totalCents {
		serviceCents = totalCents
	}
	bps, err := s.platformFeeBps(ctx)
	if err != nil {
		return err
	}
	feeCents := fee.Cents(serviceCents, bps)
	net := serviceCents - feeCents
	pass := totalCents - serviceCents
	lines := []LedgerLine{{Account: "CUSTOMER_DEPOSIT", Direction: "D", Amount: totalCents}}
	if net > 0 {
		lines = append(lines, LedgerLine{Account: "CAREGIVER_PAYABLE", Direction: "C", Amount: net})
	}
	if feeCents > 0 {
		lines = append(lines, LedgerLine{Account: "PLATFORM_REVENUE", Direction: "C", Amount: feeCents})
	}
	if pass > 0 {
		lines = append(lines, LedgerLine{Account: "PASS_THROUGH_PAYABLE", Direction: "C", Amount: pass})
	}
	return s.repo.InsertLedger(ctx, orderID, paymentOrderID, "PAYMENT_RECEIVED", lines)
}

// RecordRefund reverses the payment ledger proportionally to the refunded amount.
func (s *Service) RecordRefund(ctx context.Context, orderID, refundID string, refundCents, orderTotalCents, serviceCents int64) error {
	if refundCents <= 0 || orderTotalCents <= 0 {
		return nil
	}
	ratio := refundCents * 10000 / orderTotalCents
	if ratio > 10000 {
		ratio = 10000
	}
	bps, err := s.platformFeeBps(ctx)
	if err != nil {
		return err
	}
	feeCents := fee.Cents(serviceCents, bps)
	net := serviceCents - feeCents
	rNet := net * ratio / 10000
	rFee := feeCents * ratio / 10000
	rPass := refundCents - rNet - rFee
	if rPass < 0 {
		rPass = 0
	}
	lines := []LedgerLine{}
	if rNet > 0 {
		lines = append(lines, LedgerLine{Account: "CAREGIVER_PAYABLE", Direction: "D", Amount: rNet})
	}
	if rFee > 0 {
		lines = append(lines, LedgerLine{Account: "PLATFORM_REVENUE", Direction: "D", Amount: rFee})
	}
	if rPass > 0 {
		lines = append(lines, LedgerLine{Account: "PASS_THROUGH_PAYABLE", Direction: "D", Amount: rPass})
	}
	lines = append(lines, LedgerLine{Account: "CUSTOMER_DEPOSIT", Direction: "C", Amount: refundCents})
	return s.repo.InsertLedger(ctx, orderID, refundID, "REFUND", lines)
}

func (s *Service) ListBatches(ctx context.Context, p httptransport.Principal, countyID, status, cursor string, limit int) (*BatchList, error) {
	scope, err := httptransport.ResolveCountyScope(p, countyID)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	rows, next, more, err := s.repo.ListBatches(ctx, scope, strings.ToUpper(strings.TrimSpace(status)), cursor, limit)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []BatchRow{}
	}
	return &BatchList{Items: rows, NextCursor: next, HasMore: more}, nil
}

func (s *Service) GetBatch(ctx context.Context, p httptransport.Principal, id string) (*BatchDetail, error) {
	scope, err := httptransport.ResolveCountyScope(p, "")
	if err != nil {
		return nil, err
	}
	b, err := s.repo.GetBatch(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, errs.NotFound("结算批次不存在")
	}
	if scope != "" && b.CountyID != scope {
		return nil, errs.Forbidden(errs.CodeForbidden, "无权访问其他县区的数据")
	}
	return b, nil
}

// createBatchRoute namespaces idempotency_keys rows for the batch write (route 列参与唯一键)。
const createBatchRoute = "POST /api/v1/admin/settlements/batches"

// idempotent is the Idempotency-Key gate for the settlement writes that the contract documents as
// 必填. It delegates to shared/kernel/idem (reserve → run once → replay) on the store bootstrap
// injects, so the module keeps no second copy of the replay semantics (AGENTS.md §4). A business
// error releases the reservation inside idem.Run, so a retry after a refusal still works with the
// same key.
func (s *Service) idempotent(
	ctx context.Context, p httptransport.Principal, route, idemKey, reqHash string,
	fn func() (any, error),
) (json.RawMessage, error) {
	if s.idem == nil {
		return nil, errs.Internal("幂等存储未接入，无法提交该请求")
	}
	if strings.TrimSpace(p.UserID) == "" {
		return nil, errs.Unauthorized(errs.CodeUnauthorized, "登录状态异常，请重新登录")
	}
	return idem.Run(ctx, s.idem, string(p.ActorType), p.UserID, route, idemKey, reqHash, fn)
}

// CreateBatch implements POST /api/v1/admin/settlements/batches（《API契约与接口清单》:610 「Idempotency-Key
// 必填」）：无键时一次双击会把同一窗口的应得切成两个批次，第二个批次仍能给款。
func (s *Service) CreateBatch(
	ctx context.Context, p httptransport.Principal, in CreateBatchInput, idemKey, reqHash string, meta RequestMeta,
) (json.RawMessage, error) {
	return s.idempotent(ctx, p, createBatchRoute, idemKey, reqHash, func() (any, error) {
		return s.applyCreateBatch(ctx, p, in, meta)
	})
}

func (s *Service) applyCreateBatch(ctx context.Context, p httptransport.Principal, in CreateBatchInput, meta RequestMeta) (*BatchDetail, error) {
	scope, err := httptransport.ResolveCountyScope(p, in.CountyID)
	if err != nil {
		return nil, err
	}
	if scope == "" {
		return nil, errs.Validation("请选择所属县区", nil)
	}
	now := s.now()
	// Review M4: periodEnd comes from the request body, so a future window used to pull earnings whose
	// T+holdDays holding period has not elapsed into the batch. The period end is server-clamped to "now"
	// (the docs already promise 仅纳入 ACCRUED 且 availableAt<=now) and the repository repeats the bound
	// with its own server-side timestamp, so neither the payload nor a clock skew can widen the batch.
	end := in.PeriodEnd
	if end <= 0 || end > now {
		end = now
	}
	start := in.PeriodStart
	if start <= 0 {
		start = end - 7*dayMs
	}
	if start > end {
		return nil, errs.Validation("结算周期不合法", nil)
	}
	b, err := s.repo.CreateBatch(ctx, scope, start, end, now, p.UserID)
	if err != nil {
		if err == ErrNoSettleable {
			return nil, errs.New(errs.CodeEarningNotSettleable, http.StatusUnprocessableEntity, "当前没有可结算的应得记录（冻结中/未到 T+7/已入批）", nil)
		}
		return nil, err
	}
	if s.audit != nil {
		_ = s.audit.Record(ctx, AuditEntry{
			Actor: staffActor(p), Action: "SETTLEMENT_BATCH_CREATE", Resource: "settlement_batch", ResourceID: b.ID,
			CountyID: b.CountyID, RequestID: meta.RequestID, IP: meta.IP,
			Detail: map[string]any{"batchId": b.ID, "batchNo": b.BatchNo, "countyId": b.CountyID, "itemCount": b.ItemCount, "totalCents": b.TotalCents},
		})
	}
	return b, nil
}

func (s *Service) ConfirmPaid(ctx context.Context, p httptransport.Principal, batchID string, in ConfirmPaidInput, meta RequestMeta) (*BatchDetail, error) {
	cur, err := s.GetBatch(ctx, p, batchID)
	if err != nil {
		return nil, err
	}
	if cur.Status != "PENDING" {
		return nil, errs.New(errs.CodeSettlementBatchState, http.StatusConflict, "该批次已登记打款，不能重复确认", nil)
	}
	in.PayoutRef = strings.TrimSpace(in.PayoutRef)
	if in.PayoutRef == "" {
		return nil, errs.Validation("请填写打款回单号", nil)
	}
	if in.PaidAtMs <= 0 {
		in.PaidAtMs = s.now()
	}
	b, err := s.repo.ConfirmPaid(ctx, cur.ID, in.PayoutRef, in.PaidAtMs, p.UserID)
	if err != nil {
		if err == ErrBatchNotPending {
			return nil, errs.New(errs.CodeSettlementBatchState, http.StatusConflict, "批次状态已变化，请刷新后重试", nil)
		}
		return nil, err
	}
	if s.audit != nil {
		_ = s.audit.Record(ctx, AuditEntry{
			Actor: staffActor(p), Action: "SETTLEMENT_PAYOUT_CONFIRM", Resource: "settlement_batch", ResourceID: b.ID,
			CountyID: b.CountyID, RequestID: meta.RequestID, IP: meta.IP,
			Detail: map[string]any{"batchId": b.ID, "payoutRef": in.PayoutRef, "paidAtMs": in.PaidAtMs, "totalCents": b.TotalCents},
		})
	}
	return b, nil
}

func (s *Service) ListEarnings(ctx context.Context, p httptransport.Principal, countyID, status, caregiverID string, from, to int64, cursor string, limit int) (*EarningList, error) {
	scope, err := httptransport.ResolveCountyScope(p, countyID)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	rows, next, more, err := s.repo.ListEarnings(ctx, scope, strings.ToUpper(strings.TrimSpace(status)), strings.TrimSpace(caregiverID), from, to, cursor, limit)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []EarningItem{}
	}
	return &EarningList{Items: rows, NextCursor: next, HasMore: more}, nil
}

// CaregiverEarnings is the 接单端 read of the same ledger projection (PRE-28). It deliberately does not
// call ResolveCountyScope: that helper is for STAFF principals and refuses actor_type=CAREGIVER with
// 403, while the earnings owner is allowed to see their own rows. The scope is instead fixed by the
// caregiver id, which the caller takes from the session principal and never from the query string, so
// no request parameter can widen it. countyID/status/cursor stay empty here — the caregiver screen has
// no county selector and no pagination, and passing them through would let a client filter another
// caregiver's rows by status.
//
// from/to are the half-open window [from, to) required by AGENTS.md §6. Repo.ListEarnings keeps its
// inclusive upper bound (the 后台 page is filtered that way and that endpoint's contract is unchanged),
// so the mapping happens here, in the one place that has to respect both.
func (s *Service) CaregiverEarnings(ctx context.Context, caregiverID string, from, to int64, limit int) ([]EarningItem, error) {
	caregiverID = strings.TrimSpace(caregiverID)
	if caregiverID == "" {
		return nil, errs.Internal("缺少陪护员身份，无法读取应得账本")
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	upper := int64(0)
	if to > 0 {
		upper = to - 1
	}
	rows, _, _, err := s.repo.ListEarnings(ctx, "", "", caregiverID, from, upper, "", limit)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []EarningItem{}
	}
	return rows, nil
}

func staffActor(p httptransport.Principal) actor.Actor {
	return actor.Actor{Type: actor.TypeStaff, ID: p.UserID, Name: p.Name, RoleCode: p.RoleCode, CountyID: p.CountyID, Channel: "admin"}
}
