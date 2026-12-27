package application

// PRE-28 regression locks: GET /api/v1/caregiver/earnings reports caregiver_earnings rows.
//
// The point of the slice is that the 接单端 no longer computes anything. Every case below therefore
// feeds the ledger a value that a recomputation would have changed (a fee that is not gross × the live
// rate, a payable that is not net, a status the order side could not have derived) and asserts the
// response still carries the ledger's number.

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// fakeLedger records the window/scope the service asked for, so the period contract is asserted at the
// port boundary rather than only inside the settlement SQL.
type fakeLedger struct {
	rows     []LedgerEarning
	err      error
	gotCGID  string
	gotFrom  int64
	gotTo    int64
	gotLimit int
	calls    int
}

func (f *fakeLedger) CaregiverEarnings(_ context.Context, caregiverID string, fromMs, toMs int64, limit int) ([]LedgerEarning, error) {
	f.calls++
	f.gotCGID, f.gotFrom, f.gotTo, f.gotLimit = caregiverID, fromMs, toMs, limit
	return f.rows, f.err
}

func cgPrincipal() httptransport.Principal {
	return httptransport.Principal{ActorType: actor.TypeCaregiver, CaregiverID: "cg-1"}
}

// accruedRow is a ledger row whose fee is 0.5% of gross. No rate in platform_fee_settings or
// config.yaml produces that, so any recomputation on the caregiver side would change the number.
func accruedRow() LedgerEarning {
	completed := time.Date(2026, 12, 26, 20, 38, 0, 0, cstZone).UnixMilli()
	return LedgerEarning{
		ID: "01EARN0000000000000000ROW5", OrderID: "ord-5", OrderNo: "GC2612260005",
		Category: "INPATIENT_CARE", ItemName: "住院陪护（日间 12 小时）", PatientName: "周建国",
		Status: EarningAccrued, CompletedAt: completed, AvailableAt: completed + 7*msPerDay,
		GrossCents: 20000, PlatformFeeCents: 100, NetCents: 19900, PayableCents: 19900,
		OrderPaidCents: 20000,
	}
}

func TestCaregiverEarningsReportsLedgerSnapshot(t *testing.T) {
	ledger := &fakeLedger{rows: []LedgerEarning{accruedRow()}}
	svc := NewCaregiverEarningService(ledger)

	items, err := svc.List(context.Background(), cgPrincipal(), "2026-12")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("want 1 ledger row, got %d", len(items))
	}
	item := items[0]

	// 周期窗口必须是 CST 自然月的左闭右开区间，作用域只有会话里的 caregiverID。
	wantFrom := time.Date(2026, 12, 1, 0, 0, 0, 0, cstZone).UnixMilli()
	wantTo := time.Date(2027, 1, 1, 0, 0, 0, 0, cstZone).UnixMilli()
	if ledger.gotCGID != "cg-1" || ledger.gotFrom != wantFrom || ledger.gotTo != wantTo {
		t.Fatalf("window/scope mismatch: cg=%q from=%d to=%d want %d..%d", ledger.gotCGID, ledger.gotFrom, ledger.gotTo, wantFrom, wantTo)
	}
	if ledger.gotLimit != earningsLimit {
		t.Fatalf("limit must be the service constant, got %d", ledger.gotLimit)
	}

	// 行身份是账本行，订单标识另走 orderId（PRE-28 之前账本无行，id 借用订单）。
	if item.ID != "01EARN0000000000000000ROW5" || item.OrderId != "ord-5" || item.OrderNo != "GC2612260005" {
		t.Fatalf("identifiers must come from the ledger row: %+v", item)
	}
	// 金额四件套逐分照抄账本：20000/100/19900，抽成不是 26%、也不是任何「当前费率」的产物。
	if item.AmountCents != 20000 || item.PlatformFeeCents != 100 || item.NetCents != 19900 || item.PayableCents != 19900 {
		t.Fatalf("amounts must be the ledger snapshot, not a recompute: %+v", item)
	}
	if item.DeductedCents != 0 || item.OrderPaidCents != 20000 {
		t.Fatalf("deducted/paid mismatch: %+v", item)
	}
	// "12-25" 不是 Go 的参考布局，误用会把小时/秒拼进标签（现网读到过 "1226-2625"）。
	if item.DateLabel != "12-26" || item.SettleableOn != "01-02" || item.AvailableAt != accruedRow().AvailableAt {
		t.Fatalf("date fields mismatch: %+v", item)
	}
	if item.Status != EarningAccrued {
		t.Fatalf("status must be the ledger value, got %q", item.Status)
	}
	if item.PaidOnLabel != "" {
		t.Fatalf("an accrued row may not claim a payout date: %+v", item)
	}
	if strings.Contains(item.Note, "试算") || !strings.Contains(item.Note, "计提快照") {
		t.Fatalf("note must describe a booked snapshot, not a 试算: %q", item.Note)
	}
	if item.Title != "住院陪护（日间 12 小时） · 周建国" {
		t.Fatalf("title mismatch: %q", item.Title)
	}
	if len(item.Timeline) != 2 || item.Timeline[0].Title != "订单完成计提 ¥200.00" {
		t.Fatalf("timeline must narrate the ledger: %+v", item.Timeline)
	}
	if item.Timeline[1].Title != "可结算日" || item.Timeline[1].Done {
		t.Fatalf("the accrual is not yet settleable: %+v", item.Timeline[1])
	}
}

// TestCaregiverEarningsFallsBackToCategoryTitle 锁住项目名为空时的标题回落（账本行的 order_items
// 可能已被软删），不得渲染成空白标题。
func TestCaregiverEarningsFallsBackToCategoryTitle(t *testing.T) {
	row := accruedRow()
	row.ItemName, row.PatientName = "", ""
	svc := NewCaregiverEarningService(&fakeLedger{rows: []LedgerEarning{row}})
	items, err := svc.List(context.Background(), cgPrincipal(), "")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if items[0].Title != "INPATIENT_CARE" {
		t.Fatalf("title should fall back to the category label, got %q", items[0].Title)
	}
}

// TestCaregiverEarningsWithoutLedgerRows 锁「账本无行」：未计提的订单不出现在收益列表里，
// 服务端不再凭订单造一条 0 抽成的记录，空列表序列化成 []。
func TestCaregiverEarningsWithoutLedgerRows(t *testing.T) {
	svc := NewCaregiverEarningService(&fakeLedger{})
	items, err := svc.List(context.Background(), cgPrincipal(), "2026-12")
	if err != nil {
		t.Fatalf("an empty ledger must not be an error: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("no ledger row, no earning line: %+v", items)
	}
}

// TestCaregiverEarningsReportsDeduction 锁「账本有 deducted」：事故扣减只存在于账本，
// 接单端原先无从得知，现在必须原样带出扣减后应得。
func TestCaregiverEarningsReportsDeduction(t *testing.T) {
	row := accruedRow()
	row.DeductedCents, row.NetCents, row.PayableCents = 4000, 16900, 12900
	svc := NewCaregiverEarningService(&fakeLedger{rows: []LedgerEarning{row}})
	items, err := svc.List(context.Background(), cgPrincipal(), "")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	item := items[0]
	if item.DeductedCents != 4000 || item.NetCents != 16900 || item.PayableCents != 12900 {
		t.Fatalf("deduction must be reported as stored: %+v", item)
	}
	if !strings.Contains(item.Note, "已扣减 ¥40.00") || !strings.Contains(item.Note, "¥129.00") {
		t.Fatalf("note must state the deduction and the remainder: %q", item.Note)
	}
	if len(item.Timeline) != 3 || item.Timeline[1].Title != "事故结案扣减 ¥40.00" {
		t.Fatalf("deduction step missing: %+v", item.Timeline)
	}
}

// TestCaregiverEarningsFrozenUsesLedgerReason 锁冻结口径：状态与原因都来自账本行，
// 不再是接单端自己扫 incidents。
func TestCaregiverEarningsFrozenUsesLedgerReason(t *testing.T) {
	row := accruedRow()
	row.Status, row.FrozenReason = EarningFrozen, "服务时长不足核实中"
	svc := NewCaregiverEarningService(&fakeLedger{rows: []LedgerEarning{row}})
	items, err := svc.List(context.Background(), cgPrincipal(), "")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	item := items[0]
	if item.Status != EarningFrozen {
		t.Fatalf("status must be the ledger value, got %q", item.Status)
	}
	if !strings.Contains(item.Note, "服务时长不足核实中") {
		t.Fatalf("note must quote the ledger freeze reason: %q", item.Note)
	}
	last := item.Timeline[len(item.Timeline)-1]
	if !strings.Contains(last.Title, EarningFrozen) || !last.Current || last.Done {
		t.Fatalf("frozen step must be current and open: %+v", last)
	}
}

// TestCaregiverEarningsSettledRowIsVisible 锁 PRE-28 顺带消掉的第二处分叉：接单端原先永不产出
// SETTLED，账本打款确认后现在可见，并带出 settlement_items.paid_at。
func TestCaregiverEarningsSettledRowIsVisible(t *testing.T) {
	row := accruedRow()
	row.Status = EarningSettled
	row.PaidAt = time.Date(2027, 1, 5, 9, 0, 0, 0, cstZone).UnixMilli()
	svc := NewCaregiverEarningService(&fakeLedger{rows: []LedgerEarning{row}})
	items, err := svc.List(context.Background(), cgPrincipal(), "")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	item := items[0]
	if item.Status != EarningSettled || item.PaidOnLabel != "01-05" {
		t.Fatalf("settled row must surface the payout date: %+v", item)
	}
	if !strings.Contains(item.Note, "已确认打款") {
		t.Fatalf("note mismatch: %q", item.Note)
	}
	last := item.Timeline[len(item.Timeline)-1]
	if !strings.Contains(last.Title, EarningSettled) || !last.Done || !last.Current {
		t.Fatalf("payout step missing: %+v", last)
	}

	// 打款日期未回填（settlement_items.paid_at=0）时不得臆造日期。
	row.PaidAt = 0
	noDate := NewCaregiverEarningService(&fakeLedger{rows: []LedgerEarning{row}})
	items, err = noDate.List(context.Background(), cgPrincipal(), "")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if items[0].PaidOnLabel != "" {
		t.Fatalf("no payout date may be invented: %+v", items[0])
	}
}

// TestCaregiverEarningsRefusesNonCaregiverPrincipal 锁作用域：管理端身份不能读接单端收益列表，
// 且必须在打到账本之前拒掉。
func TestCaregiverEarningsRefusesNonCaregiverPrincipal(t *testing.T) {
	ledger := &fakeLedger{rows: []LedgerEarning{accruedRow()}}
	svc := NewCaregiverEarningService(ledger)
	if _, err := svc.List(context.Background(), httptransport.Principal{ActorType: actor.TypeStaff, UserID: "01STAFF"}, ""); err == nil {
		t.Fatal("a STAFF principal must not read the caregiver earnings list")
	}
	if ledger.calls != 0 {
		t.Fatalf("the read must be refused before touching the ledger, calls=%d", ledger.calls)
	}
	if _, err := svc.List(context.Background(), httptransport.Principal{ActorType: actor.TypeCaregiver}, ""); err == nil {
		t.Fatal("a principal without a caregiver id must be refused")
	}
}

// TestCaregiverEarningsWithoutLedgerPort 锁「不臆造」：账本端口缺失是装配错误，
// 必须显式失败，而不是回落到按费率现算。
func TestCaregiverEarningsWithoutLedgerPort(t *testing.T) {
	svc := NewCaregiverEarningService(nil)
	if _, err := svc.List(context.Background(), cgPrincipal(), ""); err == nil {
		t.Fatal("expected the list to fail without a ledger source")
	}
}

func TestCaregiverEarningsLedgerErrorSurfaces(t *testing.T) {
	svc := NewCaregiverEarningService(&fakeLedger{err: errors.New("db down")})
	if _, err := svc.List(context.Background(), cgPrincipal(), ""); err == nil {
		t.Fatal("the ledger error must surface, not degrade to an empty list")
	}
}

func TestCaregiverEarningsInvalidPeriod(t *testing.T) {
	svc := NewCaregiverEarningService(&fakeLedger{})
	_, err := svc.List(context.Background(), cgPrincipal(), "2026/12")
	ae, ok := errs.As(err)
	if !ok || ae.Code != errs.CodeValidation || ae.HTTPStatus != 422 {
		t.Fatalf("period must be rejected as 422/42200, got %v", err)
	}
}

// readSelfSource reads a file in this package (go test runs with the package directory as cwd).
// A missing or unreadable file is a failure, never a skip.
func readSelfSource(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("required file is missing/unreadable: %s (%v)", name, err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

// TestCaregiverEarningsDoesNotComputeCommission is the static half of PRE-28: the service file must not
// re-derive money. AGENTS.md §4 forbids a second implementation of the accrual rule, and the whole
// point of the slice is that 展示口径 stops being a 试算 — so the guard is on the source text, which is
// what a future "just recompute it here" change would edit.
func TestCaregiverEarningsDoesNotComputeCommission(t *testing.T) {
	src := readSelfSource(t, "caregiver_earnings.go")
	for _, banned := range []string{"kernel/fee", "AccrualBaseCents", "fee.Cents(", "PlatformFeeBps", "platform_fee_settings", "config.yaml"} {
		if strings.Contains(src, banned) {
			t.Errorf("caregiver_earnings.go must not compute money (%s found); read the ledger projection instead", banned)
		}
	}
	if !strings.Contains(src, "CaregiverEarnings(ctx, caregiverID, from, to, earningsLimit)") {
		t.Error("the earnings list must read through the EarningLedger port")
	}
}

// --- M-1 / M-2 (2026-12-27 评审) -------------------------------------------------------------
//
// 账本里的 SETTLED 有三种可观测形态，而 write 侧只有 ConfirmPaid 会写 settlement_items.paid_at：
//   1) 批次确认打款（paid_at>0）；
//   2) UnfreezeOrDeduct 扣满应得直接置 SETTLED（无批次、settlement_item_id 仍是空串）；
//   3) SETTLED 但投影 join 不到到账时刻（settlement_items 被软删；仓内无该写路径，只有运维 SQL）。
// 修复前这三种共用一句「结算批次已确认打款，…金额 ¥X」，其中 X 是读侧现算的 payable。
//
// 上一批用例被评审用两支注入验证是盲的：调换 switch 分支优先级、以及缺 paid_at 时回落到别的日期，
// 都不改变任何一条断言。所以下面的夹具刻意让同一行同时满足多个分支条件（既 SETTLED 又有扣减、
// 既扣减又被冻结、既扣减又退款），使相邻分支互换必然改变输出；无日期行则用形制断言封掉日期回落，
// 而不是逐枚点名注入写法。
// 已知例外：FROZEN↔SETTLED 互换在账本构造上分不出来（FreezeEarning 只收 status IN
// ('ACCRUED','FROZEN')，已打款的行不可能再变 FROZEN），该臂注后无差异，回报里如实登记。

func settledPaidRow() LedgerEarning {
	row := accruedRow()
	row.Status = EarningSettled
	row.PaidAt = time.Date(2027, 1, 5, 9, 0, 0, 0, cstZone).UnixMilli()
	return row
}

// settledDeductedOutRow 是形态 2：扣满应得即结清，payable 归零且没有批次。
func settledDeductedOutRow() LedgerEarning {
	row := accruedRow()
	row.Status = EarningSettled
	row.DeductedCents, row.PayableCents = row.NetCents, 0
	return row
}

// settledNoStampRow 是形态 3：状态已 SETTLED，投影里却没有 paid_at。
func settledNoStampRow() LedgerEarning {
	row := accruedRow()
	row.Status = EarningSettled
	return row
}

func withDeduction(row LedgerEarning, deducted int64) LedgerEarning {
	row.DeductedCents = deducted
	row.PayableCents = row.NetCents - deducted
	return row
}

func listOne(t *testing.T, row LedgerEarning) SelfEarning {
	t.Helper()
	items, err := NewCaregiverEarningService(&fakeLedger{rows: []LedgerEarning{row}}).
		List(context.Background(), cgPrincipal(), "")
	if err != nil {
		t.Fatalf("list failed for %+v: %v", row, err)
	}
	if len(items) != 1 {
		t.Fatalf("want one item, got %d", len(items))
	}
	return items[0]
}

func TestCaregiverEarningsSettledShapesHaveDistinctCopy(t *testing.T) {
	freezeRow := accruedRow()
	freezeRow.Status, freezeRow.FrozenReason = EarningFrozen, "服务时长不足核实中"

	refundRow := withDeduction(accruedRow(), 3000)
	refundRow.RefundedCents = 500

	for _, tc := range []struct {
		name, wantNote, wantPaidOn, wantLastTitle, wantLastTimeLabel string
		wantSteps                                                    int
		row                                                          LedgerEarning
	}{
		{"批次打款到账",
			"结算批次已确认打款，打款日 01-05；打款按陪护员在批次内合并出账，本单无逐单实付额。平台服务费按计提时点快照，不随后续费率调整回溯",
			"01-05", "结算打款完成（SETTLED）", "01-05", 3, settledPaidRow()},
		// 部分扣减后入批打款：到账分支必须先于「已扣减」分支，否则这条会被说成尚未打款。
		{"批次打款且此前有扣减",
			"结算批次已确认打款，打款日 01-05；打款按陪护员在批次内合并出账，本单无逐单实付额。平台服务费按计提时点快照，不随后续费率调整回溯",
			"01-05", "结算打款完成（SETTLED）", "01-05", 4, withDeduction(settledPaidRow(), 4000)},
		// 扣满减清：没有批次、没有出账，不得出现「进入结算批次 / 打款完成」。
		{"扣满应得结清",
			"事故结案已扣减 ¥199.00，扣满应得 ¥199.00，本单结清、无应付出账（未进入结算批次）",
			"", "事故扣减结清（SETTLED）", "无出账", 3, settledDeductedOutRow()},
		{"无到账时刻的结清",
			"本单已标记结清（SETTLED），但结算账本里没有批次到账时刻，到账进度以后台结算批次为准",
			"", "已标记结清（SETTLED）", "无到账时刻", 2, settledNoStampRow()},
		// 无到账时刻 + 历史扣减：仍要说结清状态，不能退化成「打款由后台结算批次确认」。
		{"无到账时刻且有扣减",
			"本单已标记结清（SETTLED），但结算账本里没有批次到账时刻，到账进度以后台结算批次为准",
			"", "已标记结清（SETTLED）", "无到账时刻", 3, withDeduction(settledNoStampRow(), 4000)},
		// 冻结优先级最高：部分扣减结案后又被新工单冻住，文案必须仍是冻结口径。
		{"冻结且有扣减",
			"该订单因「服务时长不足核实中」被冻结，应得 ¥159.00 暂停结算（不影响继续接单）；结案后由后台解冻或扣减",
			"", "异常/投诉建单 · 计提冻结（FROZEN）", "核实中", 3, withDeduction(freezeRow, 4000)},
		// 未结清的扣减先于退款口径。
		{"计提中且有扣减与退款",
			"事故结案已扣减 ¥30.00，扣减后应得 ¥169.00；打款由后台结算批次确认",
			"", "可结算日", "01-02（T+7）", 3, refundRow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := listOne(t, tc.row)
			if item.Note != tc.wantNote {
				t.Fatalf("note mismatch:\n got %q\nwant %q", item.Note, tc.wantNote)
			}
			if item.PaidOnLabel != tc.wantPaidOn {
				t.Fatalf("paidOnLabel = %q, want %q", item.PaidOnLabel, tc.wantPaidOn)
			}
			if len(item.Timeline) != tc.wantSteps {
				t.Fatalf("timeline = %+v, want %d steps", item.Timeline, tc.wantSteps)
			}
			last := item.Timeline[len(item.Timeline)-1]
			if last.Title != tc.wantLastTitle || last.TimeLabel != tc.wantLastTimeLabel {
				t.Fatalf("last step = %q / %q, want %q / %q", last.Title, last.TimeLabel,
					tc.wantLastTitle, tc.wantLastTimeLabel)
			}
			if !last.Current {
				t.Fatalf("the terminal step must be the current one: %+v", last)
			}
		})
	}
}

var dayShape = regexp.MustCompile(`^\d{2}-\d{2}`)

// dayInside is the same MM-DD shape without the anchor: a note is prose, so a borrowed day can sit
// anywhere in it. (The settled-without-a-stamp note carries no free-text field, so nothing legitimate
// inside it can match.)
var dayInside = regexp.MustCompile(`\d{2}-\d{2}`)

// TestCaregiverEarningsNeverInventsAPayoutDay 是 M-1 的形制锁：账本没有 paid_at 时，接单端不得从
// completed_at / available_at / 当前时钟借一个日期，也不得把结论写成「打款完成」。逐字文案已经锁住
// 了已知分支，这里再封掉「日期从别处来」这一整类写法——注入把 dayLabel 的参数换成任何别的字段都会红。
func TestCaregiverEarningsNeverInventsAPayoutDay(t *testing.T) {
	now := time.Date(2027, 1, 20, 8, 0, 0, 0, cstZone).UnixMilli()
	for _, row := range []LedgerEarning{
		settledDeductedOutRow(),
		settledNoStampRow(),
		withDeduction(settledNoStampRow(), 4000),
	} {
		item := listOne(t, row)
		if row.PaidAt != 0 {
			t.Fatalf("fixture must carry no payout stamp: %+v", row)
		}
		if item.PaidOnLabel != "" {
			t.Fatalf("paidOnLabel must stay blank without settlement_items.paid_at: %+v", item)
		}
		last := item.Timeline[len(item.Timeline)-1]
		if dayShape.MatchString(last.TimeLabel) {
			t.Fatalf("a settled row without a payout stamp may not show a day: %q", last.TimeLabel)
		}
		for _, borrowed := range []string{dayLabel(row.CompletedAt), dayLabel(row.AvailableAt), dayLabel(now)} {
			if strings.Contains(last.TimeLabel, borrowed) {
				t.Fatalf("timeLabel %q borrows another timestamp (%q)", last.TimeLabel, borrowed)
			}
		}
		if strings.Contains(last.Title, "打款完成") || strings.Contains(item.Note, "已确认打款") {
			t.Fatalf("no payout may be claimed without a stamp: title=%q note=%q", last.Title, item.Note)
		}
		// 文案面上同样不得出现日期形制：note 是接单端最显眼的一行。
		if d := dayInside.FindString(item.Note); d != "" {
			t.Fatalf("note %q quotes a day the ledger never stored", item.Note)
		}
		if !strings.Contains(last.Title, EarningSettled) {
			t.Fatalf("the ledger status must stay visible: %q", last.Title)
		}
	}
}

// TestCaregiverEarningsSourceDoesNotPromisePerOrderPayout is the copy half of M-2. The batch stores one
// amount per caregiver (000014 uq_settlement_item_batch_caregiver), so 「这一单到账/打款多少钱」does not
// exist in the ledger and cannot be joined in later — the read side must stop saying it at all. Static
// because a fake-driven case can be rewritten together with the code it locks.
func TestCaregiverEarningsSourceDoesNotPromisePerOrderPayout(t *testing.T) {
	src := readSelfSource(t, "caregiver_earnings.go")
	for _, banned := range []string{"到账金额", "打款金额"} {
		if strings.Contains(src, banned) {
			t.Errorf("caregiver_earnings.go must not quote a per-order payout figure (%s found); "+
				"point the copy at the 结算批次 instead", banned)
		}
	}
	// 正向锁：区分批次打款与扣满减清的两个谓词必须还在，退掉任何一个都会让形态 2/3 重新被说成已打款。
	for _, want := range []string{"row.Status == EarningSettled && row.PaidAt > 0", "row.DeductedCents >= row.NetCents"} {
		if !strings.Contains(src, want) {
			t.Errorf("the SETTLED dispatch must keep the predicate %q", want)
		}
	}
}
