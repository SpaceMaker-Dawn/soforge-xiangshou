package infrastructure

import (
	"context"
	"os"
	"strings"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	settlementapp "guard-care/internal/modules/settlement/application"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/id"
)

// TEMPORARY — PRE-52 真库取证探针，跑完即删，不属于测试套件（本棒授权只覆盖 internal/**）。
// 只连兄弟库 guard_care_p52；DSN 由环境变量注入，共享 dev 库 guard_care 一律拒绝。
func TestRealDBConfirmPaidPaysTheLedgerPayable(t *testing.T) {
	dsn := os.Getenv("GC_P52_DSN")
	if dsn == "" {
		// T20（docs/待办清单-文档同步收口-2026-12-27.md）：按约定隔离——未显式指定真库 DSN 时
		// 跳过而非失败，保证 `go test ./...` 门禁不依赖外部环境；要复跑取证时设 GC_P52_DSN 即可。
		t.Skip("GC_P52_DSN is not set - this probe only runs against the sibling database")
	}
	if !strings.Contains(dsn, "guard_care_p52") {
		t.Fatal("GC_P52_DSN does not point at guard_care_p52 - refusing to touch another database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sibling db: %v", err)
	}
	repo := NewRepo(db)
	ctx := context.Background()

	const msDay = int64(24 * 60 * 60 * 1000)
	now := clock.NowMillis()
	county, actor := id.New(), id.New()

	// 两名陪护员、各一单：A 建批后被事故扣减 5000，B 未扣减。
	type seed struct {
		earning, order, caregiver string
		gross, fee, net           int64
	}
	seeds := []seed{
		{id.New(), id.New(), id.New(), 60000, 3000, 57000},
		{id.New(), id.New(), id.New(), 30000, 2000, 28000},
	}
	for _, s := range seeds {
		if err := repo.InsertEarning(ctx, &settlementapp.EarningItem{
			ID: s.earning, OrderID: s.order, CaregiverID: s.caregiver, CountyID: county,
			GrossCents: s.gross, PlatformFeeCents: s.fee, NetCents: s.net, DeductedCents: 0,
			Status: "ACCRUED", CompletedAt: now - 10*msDay, AvailableAt: now - msDay,
		}); err != nil {
			t.Fatalf("insert earning %s: %v", s.earning, err)
		}
		// 计提分录（镜像 service.RecordPayment 的账户形状），让「CAREGIVER_PAYABLE 归零」可核。
		if err := repo.InsertLedger(ctx, s.order, s.order, "PAYMENT_RECEIVED", []settlementapp.LedgerLine{
			{Account: "CUSTOMER_DEPOSIT", Direction: "D", Amount: s.gross},
			{Account: "CAREGIVER_PAYABLE", Direction: "C", Amount: s.net},
			{Account: "PLATFORM_REVENUE", Direction: "C", Amount: s.fee},
		}); err != nil {
			t.Fatalf("accrue ledger for %s: %v", s.order, err)
		}
	}

	batch, err := repo.CreateBatch(ctx, county, now-30*msDay, now+30*msDay, now, actor)
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	if batch.TotalCents != 85000 || len(batch.Items) != 2 {
		t.Fatalf("the frozen batch is the premise of PRE-52, got total=%d items=%d", batch.TotalCents, len(batch.Items))
	}
	frozenByItem := map[string]int64{}
	for _, it := range batch.Items {
		frozenByItem[it.CaregiverID] = it.AmountCents
	}
	t.Logf("建批冻结：total=%d items=%d/%d（A=57000, B=28000）", batch.TotalCents, frozenByItem[seeds[0].caregiver], frozenByItem[seeds[1].caregiver])

	// 建批之后才结案的事故扣减：只动 caregiver_earnings.deducted_cents。
	if err := repo.UnfreezeOrDeduct(ctx, seeds[0].order, 5000, id.New(), now); err != nil {
		t.Fatalf("deduct: %v", err)
	}
	var payable int64
	if err := db.Raw("SELECT net_cents - deducted_cents FROM caregiver_earnings WHERE id = ?", seeds[0].earning).Scan(&payable).Error; err != nil {
		t.Fatalf("read payable: %v", err)
	}
	if payable != 52000 {
		t.Fatalf("deduct premise broken, payable=%d", payable)
	}

	detail, err := repo.ConfirmPaid(ctx, batch.ID, "RT-P52-1", now, actor)
	if err != nil {
		t.Fatalf("confirm paid: %v", err)
	}
	if detail.TotalCents != 80000 {
		t.Fatalf("the batch total must follow the ledger: got %d, want 80000 (frozen was 85000, deduct 5000)", detail.TotalCents)
	}
	amounts := map[string]int64{}
	for _, it := range detail.Items {
		amounts[it.CaregiverID] = it.AmountCents
		if it.Status != "PAID" {
			t.Fatalf("items must be marked PAID, got %s", it.Status)
		}
	}
	if amounts[seeds[0].caregiver] != 52000 {
		t.Fatalf("the deducted caregiver must be paid 52000, got %d (frozen %d)", amounts[seeds[0].caregiver], frozenByItem[seeds[0].caregiver])
	}
	if amounts[seeds[1].caregiver] != 28000 {
		t.Fatalf("an untouched item must keep 28000, got %d", amounts[seeds[1].caregiver])
	}

	// 分录左右平衡：PAYOUT 两侧同额＝重算后的合计；应付款账户在计提/扣减/打款后归零。
	var payout []struct {
		D   int64 `gorm:"column:d"`
		C   int64 `gorm:"column:c"`
	}
	if err := db.Raw(`SELECT COALESCE(SUM(CASE WHEN direction = 'D' THEN amount_cents END), 0) AS d,
		COALESCE(SUM(CASE WHEN direction = 'C' THEN amount_cents END), 0) AS c
		FROM ledger_entries WHERE ref_id = ? AND biz_type = 'PAYOUT'`, batch.ID).Scan(&payout).Error; err != nil {
		t.Fatalf("read payout entries: %v", err)
	}
	if len(payout) != 1 || payout[0].D != 80000 || payout[0].C != 80000 {
		t.Fatalf("PAYOUT must be 80000 on both sides, got %+v", payout)
	}
	var nets []struct {
		Account string `gorm:"column:account_code"`
		Net     int64  `gorm:"column:net"`
	}
	if err := db.Raw(`SELECT account_code, COALESCE(SUM(CASE WHEN direction = 'C' THEN amount_cents ELSE -amount_cents END), 0) AS net
		FROM ledger_entries GROUP BY account_code ORDER BY account_code`).Scan(&nets).Error; err != nil {
		t.Fatalf("read account nets: %v", err)
	}
	for _, n := range nets {
		t.Logf("账户净额（贷-借）%s = %d", n.Account, n.Net)
	}
	var payableNet int64
	for _, n := range nets {
		if n.Account == "CAREGIVER_PAYABLE" {
			payableNet = n.Net
		}
	}
	if payableNet != 0 {
		t.Fatalf("CAREGIVER_PAYABLE must net to 0 after accrue/deduct/payout, drift=%d cents", payableNet)
	}
	var totals []struct {
		D int64 `gorm:"column:d"`
		C int64 `gorm:"column:c"`
	}
	if err := db.Raw(`SELECT COALESCE(SUM(CASE WHEN direction = 'D' THEN amount_cents END), 0) AS d,
		COALESCE(SUM(CASE WHEN direction = 'C' THEN amount_cents END), 0) AS c FROM ledger_entries`).Scan(&totals).Error; err != nil {
		t.Fatalf("read global totals: %v", err)
	}
	if len(totals) != 1 || totals[0].D != totals[0].C {
		t.Fatalf("the whole ledger must stay balanced, got debit=%d credit=%d", totals[0].D, totals[0].C)
	}
	t.Logf("全账本借贷：debit=%d credit=%d（旧口径此处会差 5000）", totals[0].D, totals[0].C)

	// 状态收敛 + 连点两次确认打款的幂等：第二次被 PENDING 守卫拒掉，读数一字不动。
	var settled int64
	if err := db.Raw(`SELECT COUNT(*) FROM caregiver_earnings WHERE settlement_item_id IN
		(SELECT id FROM settlement_items WHERE batch_id = ?) AND status = 'SETTLED'`, batch.ID).Scan(&settled).Error; err != nil {
		t.Fatalf("count settled: %v", err)
	}
	if settled != 2 {
		t.Fatalf("both earnings must be SETTLED, got %d", settled)
	}
	if _, err := repo.ConfirmPaid(ctx, batch.ID, "RT-P52-2", now+1000, actor); err != settlementapp.ErrBatchNotPending {
		t.Fatalf("the second confirm must be refused, got %v", err)
	}
	var after []struct {
		Total int64 `gorm:"column:total_cents"`
	}
	if err := db.Raw("SELECT total_cents FROM settlement_batches WHERE id = ?", batch.ID).Scan(&after).Error; err != nil {
		t.Fatalf("re-read batch: %v", err)
	}
	if len(after) != 1 || after[0].Total != 80000 {
		t.Fatalf("a repeated confirm must not move the numbers, got %+v", after)
	}
	var entries int64
	if err := db.Raw("SELECT COUNT(*) FROM ledger_entries WHERE ref_id = ? AND biz_type = 'PAYOUT'", batch.ID).Scan(&entries).Error; err != nil {
		t.Fatalf("count payout entries: %v", err)
	}
	if entries != 2 {
		t.Fatalf("a repeated confirm must not write more entries, got %d", entries)
	}
	t.Logf("结论：冻结额 85000 → 出账 80000，扣减 5000 已被出账吸收；二次确认被拒且读数不变")
}
