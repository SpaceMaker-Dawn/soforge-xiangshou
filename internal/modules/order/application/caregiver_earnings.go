package application

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// 应得账本的状态词表，镜像 chk_earnings_status（migrations/000014）。自 PRE-28 起本模块只做转述：
// 状态由 settlement 侧写入（计提置 ACCRUED、事故冻结置 FROZEN、打款确认置 SETTLED），
// 接单端不再自行判定，也不再加值或改名（缺值域即视为脏数据，由 CHECK 拦住）。
const (
	EarningAccrued = "ACCRUED"
	EarningFrozen  = "FROZEN"
	EarningSettled = "SETTLED"
)

const msPerDay = int64(24 * 60 * 60 * 1000)

// DEPRECATED by PRE-28 (2026-12-26 裁决). EarningRow/EarningStore are the old 接单端收益口径：a derived
// read over service_records that recomputed base × live rate instead of reading the ledger. Nothing
// calls them any more (List below reads EarningLedger), and the repository implementation lives in
// order/infrastructure/caregiver_earnings_repo.go. They are kept in the tree because deleting a file
// needs an explicit 裁决 (AGENTS.md §2.4); 建议下一棒连同该仓储方法与 SQL 一并摘除，或在需要「待计提预览」
// 时把它显式接到一个端点上——只要它不再产出用户看到的金额即可。
//
// EarningRow is one accrual candidate straight out of that repository: the order, its 计提基数 inputs
// (service rows only), the handover timestamp and whether an incident is still open on it.
type EarningRow struct {
	OrderID      string `gorm:"column:order_id"`
	OrderNo      string `gorm:"column:order_no"`
	Category     string `gorm:"column:category"`
	ItemName     string `gorm:"column:item_name"`
	PatientName  string `gorm:"column:patient_name"`
	HospitalName string `gorm:"column:hospital_name"`
	OrderStatus  string `gorm:"column:order_status"`
	// ServiceCents sums the order_items rows that accrue; TRANSPORT/MEAL are 代收代付 and excluded,
	// which is the same rule the settlement accrual applies (docs/数据库设计.md §3.8.5).
	ServiceCents    int64 `gorm:"column:service_cents"`
	TotalCents      int64 `gorm:"column:total_cents"`
	PaidCents       int64 `gorm:"column:paid_cents"`
	RefundedCents   int64 `gorm:"column:refunded_cents"`
	HandoverAt      int64 `gorm:"column:handover_at"`
	HasOpenIncident bool  `gorm:"column:has_open_incident"`
}

// EarningStore is the retired derived-earnings read surface, retained only so the repository method
// above keeps compiling until it is removed by 裁决.
type EarningStore interface {
	Earnings(ctx context.Context, caregiverID string, fromMs, toMs int64, limit int) ([]EarningRow, error)
}

// LedgerEarning is one caregiver_earnings row as the shared ledger projection exposes it. It is a
// field-for-field mirror of settlementapp.EarningItem's caregiver-visible subset; the mapping lives in
// internal/bootstrap so the two modules still do not import each other (AGENTS.md §3.1).
//
// 金额字段的含义都是「计提时点快照」，不是「按当前费率试算」：费率调整不回溯已计提的订单。
type LedgerEarning struct {
	ID               string
	OrderID          string
	OrderNo          string
	SkuName          string
	Category         string
	ItemName         string
	PatientName      string
	Status           string
	FrozenReason     string
	CompletedAt      int64
	AvailableAt      int64
	PaidAt           int64
	GrossCents       int64
	PlatformFeeCents int64
	NetCents         int64
	DeductedCents    int64
	PayableCents     int64
	OrderPaidCents   int64
	RefundedCents    int64
}

// EarningLedger is this module's read port for the settlement ledger. The settlement Service implements
// it and the same object is wired in internal/bootstrap/app.go, so 接单端 and 后台 read one projection
// of one table (PRE-28，2026-12-26 裁决：接单端收益以账本行为唯一来源).
type EarningLedger interface {
	// CaregiverEarnings returns the caregiver's own ledger rows, newest accrual first, restricted to
	// the half-open window [fromMs, toMs) when a period was requested.
	CaregiverEarnings(ctx context.Context, caregiverID string, fromMs, toMs int64, limit int) ([]LedgerEarning, error)
}

// SelfEarning is one item of GET /api/v1/caregiver/earnings (Android EarningItem).
type SelfEarning struct {
	// ID 是账本行 ULID；PRE-28 之前账本还没有行，该字段临时用订单 id，订单标识现在由 OrderId 给出。
	ID      string `json:"id"`
	OrderId string `json:"orderId"`
	OrderNo string `json:"orderNo"`
	Title   string `json:"title"`
	// DateLabel 是订单完成日（账本 completed_at），即 Android 明细页标注的「服务完成」。
	DateLabel string `json:"dateLabel"`
	Status    string `json:"status"`
	// AmountCents 是账本 gross_cents＝计提基数：服务行按实收/应付折算并扣除已退款，代收代付不计提。
	AmountCents    int64 `json:"amountCents"`
	OrderPaidCents int64 `json:"orderPaidCents"`
	// PlatformFeeCents / NetCents 直取账本 platform_fee_cents / net_cents，即计提时点快照。
	// 接单端不再按当前费率现算（docs/接口覆盖与补全计划.md PRE-28），因此后台改费率不会让已计提的订单换数。
	PlatformFeeCents int64 `json:"platformFeeCents"`
	NetCents         int64 `json:"netCents"`
	// DeductedCents / PayableCents / AvailableAt 是 PRE-28 新增字段：事故扣减、扣减后应得、可结算时刻。
	// payableCents ＝ net_cents - deducted_cents，由账本读给出，客户端不需要再自己减。
	DeductedCents int64               `json:"deductedCents"`
	PayableCents  int64               `json:"payableCents"`
	AvailableAt   int64               `json:"availableAt"`
	SettleableOn  string              `json:"settleableOn,omitempty"`
	PaidOnLabel   string              `json:"paidOnLabel,omitempty"`
	Note          string              `json:"note,omitempty"`
	Timeline      []OrderTimelineItem `json:"timeline"`
}

// CaregiverEarningService serves the caregiver's own earnings list.
type CaregiverEarningService struct {
	ledger EarningLedger
	now    func() int64
}

// NewCaregiverEarningService needs the ledger: without it the view would have to recompute a
// commission from the live rate, which is the口径 PRE-28 removes.
func NewCaregiverEarningService(ledger EarningLedger) *CaregiverEarningService {
	return &CaregiverEarningService{ledger: ledger, now: clock.NowMillis}
}

const earningsLimit = 100

var periodPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// centsLabel renders 分 as a yuan string without float arithmetic.
func centsLabel(cents int64) string {
	if cents < 0 {
		return "-¥" + centsLabel(-cents)[1:]
	}
	return fmt.Sprintf("¥%d.%02d", cents/100, cents%100)
}

// dayLabel is the MM-DD form the earnings list and timeline share.
func dayLabel(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).In(cstZone).Format("01-02")
}

// periodWindow converts ?period=YYYY-MM into a half-open CST month window (左闭右开, AGENTS.md §6).
func periodWindow(period string, now int64) (int64, int64, error) {
	period = strings.TrimSpace(period)
	if period == "" {
		return 0, 0, nil
	}
	if !periodPattern.MatchString(period) {
		return 0, 0, errs.New(errs.CodeValidation, http.StatusUnprocessableEntity,
			"周期格式应为 YYYY-MM", map[string]any{
				"fields": []map[string]string{{"field": "period", "reason": "expected YYYY-MM"}},
			})
	}
	start, err := time.ParseInLocation("2006-01", period, cstZone)
	if err != nil {
		return 0, 0, errs.New(errs.CodeValidation, http.StatusUnprocessableEntity,
			"周期格式应为 YYYY-MM", map[string]any{
				"fields": []map[string]string{{"field": "period", "reason": "unparsable period"}},
			})
	}
	return start.UnixMilli(), start.AddDate(0, 1, 0).UnixMilli(), nil
}

// List implements GET /api/v1/caregiver/earnings?period=. Every number comes from the ledger row;
// the only arithmetic left here is formatting.
func (s *CaregiverEarningService) List(
	ctx context.Context, p httptransport.Principal, period string,
) ([]SelfEarning, error) {
	if p.ActorType != actor.TypeCaregiver {
		return nil, errs.Unauthorized(errs.CodeUnauthorized, "该接口仅接单端账号可用")
	}
	caregiverID := strings.TrimSpace(p.CaregiverID)
	if caregiverID == "" {
		return nil, errs.Unauthorized(errs.CodeUnauthorized, "未登录或登录已失效")
	}
	if s.ledger == nil {
		// 接线缺失是装配错误，必须显式 50000，而不是回落到「自己按费率算一遍」。
		return nil, errs.Internal("结算应得账本来源未接入")
	}
	from, to, err := periodWindow(period, s.now())
	if err != nil {
		return nil, err
	}
	rows, err := s.ledger.CaregiverEarnings(ctx, caregiverID, from, to, earningsLimit)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]SelfEarning, 0, len(rows))
	for _, row := range rows {
		item := SelfEarning{
			ID:               row.ID,
			OrderId:          row.OrderID,
			OrderNo:          row.OrderNo,
			Title:            earningTitle(row),
			DateLabel:        dayLabel(row.CompletedAt),
			Status:           row.Status,
			AmountCents:      row.GrossCents,
			OrderPaidCents:   row.OrderPaidCents,
			PlatformFeeCents: row.PlatformFeeCents,
			NetCents:         row.NetCents,
			DeductedCents:    row.DeductedCents,
			PayableCents:     row.PayableCents,
			AvailableAt:      row.AvailableAt,
			SettleableOn:     dayLabel(row.AvailableAt),
			Note:             earningNote(row),
		}
		if row.Status == EarningSettled && row.PaidAt > 0 {
			item.PaidOnLabel = dayLabel(row.PaidAt)
		}
		item.Timeline = earningTimeline(row, now)
		out = append(out, item)
	}
	return out, nil
}

func earningTitle(row LedgerEarning) string {
	name := strings.TrimSpace(row.ItemName)
	if name == "" {
		name = categoryLabelCN(row.Category)
	}
	if patient := strings.TrimSpace(row.PatientName); patient != "" {
		return name + " · " + patient
	}
	return name
}

// earningNote explains the ledger snapshot instead of describing a 试算: what the caregiver sees now
// always matches what 后台 accrued, including the incident deduction that only the ledger knows.
//
// M-1 (2026-12-27 评审): 账本里的 SETTLED 有两种成因，此前一律被说成批次已打款。
//   - settlement/infrastructure/repo.go 的 UnfreezeOrDeduct 在扣满应得时直接把行置为 SETTLED，
//     既不建批次，也不回写 settlement_item_id / paid_at；
//   - 只有 ConfirmPaid 会写 settlement_items.paid_at（且 paidAt<=0 时由服务层回落成当前时钟），
//     投影再经 si.deleted_at = 0 join 读出 paid_at。
//
// 所以「已打款」只能由 row.PaidAt > 0 来说，另外两种 SETTLED 形态各有自己的说法，且不编日期。
//
// M-2 (同批): amount_cents 是每人每批的合计（000014 的 uq_settlement_item_batch_caregiver），
// 账本里不存在「这一单的实付额」，因此文案不再承诺逐单数字，改为指向后台结算批次。
func earningNote(row LedgerEarning) string {
	switch {
	case row.Status == EarningFrozen:
		if reason := strings.TrimSpace(row.FrozenReason); reason != "" {
			return fmt.Sprintf("该订单因「%s」被冻结，应得 %s 暂停结算（不影响继续接单）；结案后由后台解冻或扣减", reason, centsLabel(row.PayableCents))
		}
		return "该订单有未结案的异常/投诉，应得 " + centsLabel(row.PayableCents) + " 暂停结算（不影响继续接单）"
	case row.Status == EarningSettled && row.PaidAt > 0:
		return fmt.Sprintf("结算批次已确认打款，打款日 %s；打款按陪护员在批次内合并出账，本单无逐单实付额。平台服务费按计提时点快照，不随后续费率调整回溯", dayLabel(row.PaidAt))
	case row.Status == EarningSettled && row.NetCents > 0 && row.DeductedCents >= row.NetCents:
		return fmt.Sprintf("事故结案已扣减 %s，扣满应得 %s，本单结清、无应付出账（未进入结算批次）", centsLabel(row.DeductedCents), centsLabel(row.NetCents))
	case row.Status == EarningSettled:
		return "本单已标记结清（SETTLED），但结算账本里没有批次到账时刻，到账进度以后台结算批次为准"
	case row.DeductedCents > 0:
		return fmt.Sprintf("事故结案已扣减 %s，扣减后应得 %s；打款由后台结算批次确认", centsLabel(row.DeductedCents), centsLabel(row.PayableCents))
	case row.RefundedCents > 0:
		return fmt.Sprintf("订单已退款 %s，计提基数已按实收与退款折算；扣平台服务费后应得 %s", centsLabel(row.RefundedCents), centsLabel(row.NetCents))
	default:
		return fmt.Sprintf("金额取自结算账本的计提快照（代收代付不计提）：计提基数 %s，平台服务费 %s，应得 %s",
			centsLabel(row.GrossCents), centsLabel(row.PlatformFeeCents), centsLabel(row.NetCents))
	}
}

// holdDays is the T+N the ledger already encodes in available_at. It is read back from the two stored
// timestamps rather than from the configured 持有期缺省, so the screen can never quote a holding period
// that disagrees with the row it is rendering.
func holdDays(row LedgerEarning) int64 {
	if row.CompletedAt <= 0 || row.AvailableAt <= row.CompletedAt {
		return 0
	}
	return (row.AvailableAt - row.CompletedAt) / msPerDay
}

// earningTimeline narrates the ledger's own state machine（ACCRUED ↔ FROZEN → SETTLED）: the accrual,
// the deduction/freeze the 后台 wrote, and the payout once a batch has been confirmed. Steps that have
// not happened are marked 待办 rather than dated — settlement_items.paid_at is the only payout date the
// ledger has, so SETTLED rows without it get a word ("无出账" / "无到账时刻") instead of a day (M-1).
// The payout step also names the batch as the record of what was wired, because a per-order payout
// amount does not exist in the ledger (M-2).
func earningTimeline(row LedgerEarning, now int64) []OrderTimelineItem {
	out := []OrderTimelineItem{
		{
			TimeLabel: time.UnixMilli(row.CompletedAt).In(cstZone).Format("15:04"),
			Title:     "订单完成计提 " + centsLabel(row.GrossCents),
			Desc: fmt.Sprintf("服务行快照（代收代付除外）按实收折算；平台服务费 %s，应得 %s",
				centsLabel(row.PlatformFeeCents), centsLabel(row.NetCents)),
			Done: true,
		},
	}
	if row.DeductedCents > 0 {
		out = append(out, OrderTimelineItem{
			TimeLabel: "已扣减",
			Title:     "事故结案扣减 " + centsLabel(row.DeductedCents),
			Desc:      "扣减后应得 " + centsLabel(row.PayableCents),
			Done:      true,
		})
	}
	if row.Status == EarningFrozen {
		desc := "核实期间暂停结算，不影响继续接单；结案后由后台解冻或按规则扣减"
		if reason := strings.TrimSpace(row.FrozenReason); reason != "" {
			desc = "冻结原因：" + reason + "；核实期间暂停结算，不影响继续接单"
		}
		return append(out, OrderTimelineItem{
			TimeLabel: "核实中",
			Title:     "异常/投诉建单 · 计提冻结（" + EarningFrozen + "）",
			Desc:      desc,
			Current:   true,
		})
	}
	settleableLabel := dayLabel(row.AvailableAt)
	if settleableLabel == "" {
		settleableLabel = "待确定"
	}
	if hold := holdDays(row); hold > 0 {
		settleableLabel += "（T+" + fmt.Sprintf("%d", hold) + "）"
	}
	if row.Status == EarningSettled {
		if row.PaidAt > 0 {
			out = append(out, OrderTimelineItem{
				TimeLabel: settleableLabel,
				Title:     "可结算日进入结算批次",
				Desc:      "应得已由后台并入结算批次（批次按陪护员合并出账）",
				Done:      true,
			})
			return append(out, OrderTimelineItem{
				TimeLabel: dayLabel(row.PaidAt),
				Title:     "结算打款完成（" + EarningSettled + "）",
				Desc:      "回单与出账金额登记在后台结算批次，批次按陪护员合并出账，本单无逐单实付额",
				Done:      true,
				Current:   true,
			})
		}
		if row.NetCents > 0 && row.DeductedCents >= row.NetCents {
			// 扣满结清的那一单从未进过批次：既没有到账日，也没有出账这件事（M-1）。
			return append(out, OrderTimelineItem{
				TimeLabel: "无出账",
				Title:     "事故扣减结清（" + EarningSettled + "）",
				Desc:      "扣满应得后本单结清，无应付出账，不进入结算批次",
				Done:      true,
				Current:   true,
			})
		}
		// 已置 SETTLED 而账本读不到到账时刻（批次明细被软删，或 paid_at 尚未回填）。
		return append(out, OrderTimelineItem{
			TimeLabel: "无到账时刻",
			Title:     "已标记结清（" + EarningSettled + "）",
			Desc:      "结算账本里没有批次到账时刻，到账进度以后台结算批次为准",
			Done:      true,
			Current:   true,
		})
	}
	reached := row.AvailableAt > 0 && row.AvailableAt <= now
	desc := "到期后由后台生成结算批次并打款；冻结与扣减以上述记录为准"
	if reached {
		desc = "已到可结算日，等待后台生成结算批次（不影响继续接单）"
	}
	return append(out, OrderTimelineItem{
		TimeLabel: settleableLabel,
		Title:     "可结算日",
		Desc:      desc,
		Done:      reached,
		Current:   !reached,
	})
}
