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

// Earning row statuses. SETTLED is deliberately absent: there is no settlement table in the schema
// (docs/接口覆盖与补全计划.md PRE-7), so the server cannot assert that money was paid out. An open
// incident freezes the accrual, which is what 冻结 means here (docs/API契约与接口清单.md §2.6).
const (
	EarningAccrued = "ACCRUED"
	EarningFrozen  = "FROZEN"
)

// EarningRow is one accrual candidate straight out of the repository: the order, the order_items
// amount snapshot, the handover timestamp and whether an incident is still open on it.
type EarningRow struct {
	OrderID         string `gorm:"column:order_id"`
	OrderNo         string `gorm:"column:order_no"`
	Category        string `gorm:"column:category"`
	ItemName        string `gorm:"column:item_name"`
	PatientName     string `gorm:"column:patient_name"`
	HospitalName    string `gorm:"column:hospital_name"`
	OrderStatus     string `gorm:"column:order_status"`
	AmountCents     int64  `gorm:"column:amount_cents"`
	PaidCents       int64  `gorm:"column:paid_cents"`
	RefundedCents   int64  `gorm:"column:refunded_cents"`
	HandoverAt      int64  `gorm:"column:handover_at"`
	HasOpenIncident bool   `gorm:"column:has_open_incident"`
}

// EarningStore is the read surface of the earnings view. It is a separate port from CaregiverStore
// (same repository implementation) so the task-read fakes do not grow an earnings method.
type EarningStore interface {
	// Earnings returns the caregiver's accrued rows, newest handover first, filtered to the half-open
	// window [fromMs, toMs) when a period was requested.
	Earnings(ctx context.Context, caregiverID string, fromMs, toMs int64, limit int) ([]EarningRow, error)
}

// SelfEarning is one item of GET /api/v1/caregiver/earnings (Android EarningItem).
type SelfEarning struct {
	ID             string `json:"id"`
	OrderNo        string `json:"orderNo"`
	Title          string `json:"title"`
	DateLabel      string `json:"dateLabel"`
	Status         string `json:"status"`
	AmountCents    int64  `json:"amountCents"`
	OrderPaidCents int64  `json:"orderPaidCents"`
	// PlatformFeeCents stays 0: the platform has no authoritative commission source in the repo
	// (no rate in config, no fee column in any migration), and 定稿 belongs to the settlement slice.
	PlatformFeeCents int64               `json:"platformFeeCents"`
	SettleableOn     string              `json:"settleableOn,omitempty"`
	PaidOnLabel      string              `json:"paidOnLabel,omitempty"`
	Note             string              `json:"note,omitempty"`
	Timeline         []OrderTimelineItem `json:"timeline"`
}

// CaregiverEarningService serves the caregiver's own earnings list.
type CaregiverEarningService struct {
	store EarningStore
	now   func() int64
}

func NewCaregiverEarningService(store EarningStore) *CaregiverEarningService {
	return &CaregiverEarningService{store: store, now: clock.NowMillis}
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

// List implements GET /api/v1/caregiver/earnings?period=. The amount is the order_items snapshot, so
// it equals what the family was quoted; the platform cut is not asserted (see PlatformFeeCents).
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
	from, to, err := periodWindow(period, s.now())
	if err != nil {
		return nil, err
	}
	rows, err := s.store.Earnings(ctx, caregiverID, from, to, earningsLimit)
	if err != nil {
		return nil, err
	}
	out := make([]SelfEarning, 0, len(rows))
	for _, row := range rows {
		item := SelfEarning{
			// No earnings ledger row exists, so the accrual is identified by its order.
			ID: row.OrderID, OrderNo: row.OrderNo,
			Title:            earningTitle(row),
			DateLabel:        time.UnixMilli(row.HandoverAt).In(cstZone).Format("01-02"),
			Status:           EarningAccrued,
			AmountCents:      row.AmountCents,
			OrderPaidCents:   row.PaidCents,
			PlatformFeeCents: 0,
		}
		if row.HasOpenIncident {
			item.Status = EarningFrozen
			item.Note = "该订单有未结案的异常/投诉，计提金额暂停结算（不影响继续接单）"
		} else if row.RefundedCents > 0 {
			item.Note = fmt.Sprintf("订单已退款 %s，计提基数未扣减，以结算批次为准", centsLabel(row.RefundedCents))
		} else {
			item.Note = "计提基数按订单服务项快照，未扣平台服务费（抽成口径未在仓内定稿）；结算批次与打款回单属结算切片，尚未开放"
		}
		item.Timeline = earningTimeline(row)
		out = append(out, item)
	}
	return out, nil
}

func earningTitle(row EarningRow) string {
	name := strings.TrimSpace(row.ItemName)
	if name == "" {
		name = categoryLabelCN(row.Category)
	}
	if patient := strings.TrimSpace(row.PatientName); patient != "" {
		return name + " · " + patient
	}
	return name
}

// earningTimeline states only what the server actually observed: the handover, the accrual, and the
// freeze when an incident is open. The 结算/打款 steps are described as 待办 rather than dated, because
// no settlement batch exists to date them.
func earningTimeline(row EarningRow) []OrderTimelineItem {
	at := time.UnixMilli(row.HandoverAt).In(cstZone)
	out := []OrderTimelineItem{
		{
			TimeLabel: at.Format("15:04"),
			Title:     "交接单提交",
			Desc:      "订单状态 " + statusLabel(row.OrderStatus) + "；交接单已归档，可在工作台查看",
			Done:      true,
		},
		{
			TimeLabel: at.Format("01-02"),
			Title:     "计提基数 " + centsLabel(row.AmountCents) + "（" + EarningAccrued + "）",
			Desc:      "金额取自订单服务项快照合计；仓内无抽成权威源，这是计提基数而非到手金额（定稿归结算切片）",
			Done:      !row.HasOpenIncident,
			Current:   !row.HasOpenIncident,
		},
	}
	if row.HasOpenIncident {
		out = append(out, OrderTimelineItem{
			TimeLabel: "待处理",
			Title:     "异常/投诉建单 · 计提冻结（" + EarningFrozen + "）",
			Desc:      "核实期间暂停结算，不影响继续接单；结案后由后台恢复",
			Done:      false,
			Current:   true,
		})
	}
	return out
}
