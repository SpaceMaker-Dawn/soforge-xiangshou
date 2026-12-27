package infrastructure

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	settlementapp "guard-care/internal/modules/settlement/application"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/id"
)

var (
	ErrNoSettleable    = settlementapp.ErrNoSettleable
	ErrBatchNotPending = settlementapp.ErrBatchNotPending
)

type Repo struct{ DB *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{DB: db} }

const cstOffset = 8 * 60 * 60 * 1000

// OrderFacts reads what the accrual needs. service_cents is the 计提基数 before the paid/refunded
// proration that kernel/fee.AccrualBaseCents applies: 代收代付行（TRANSPORT/MEAL）never accrue, whether the
// number comes from the price snapshot or from the order_items fallback (docs/数据库设计.md §3.8.5).
// The fallback branch used to sum every item row, which let an order without a price snapshot accrue
// its transport money; the same exclusion is applied in the caregiver earnings query so both ends keep
// deriving one identical base.
// order_assignments is append-only (migrations/000002 has no deleted_at column, AGENTS.md §6), so the
// assignment subquery must not filter a soft-delete column: doing so made the whole accrual read fail.
func (r *Repo) OrderFacts(ctx context.Context, orderID string) (*settlementapp.OrderEarningFacts, error) {
	var rows []struct {
		OrderID         string `gorm:"column:order_id"`
		CountyID        string `gorm:"column:county_id"`
		CaregiverID     string `gorm:"column:caregiver_id"`
		TotalCents      int64  `gorm:"column:total_cents"`
		PaidCents       int64  `gorm:"column:paid_cents"`
		RefundedCents   int64  `gorm:"column:refunded_cents"`
		CompletedAt     int64  `gorm:"column:completed_at"`
		ServiceCents    int64  `gorm:"column:service_cents"`
		HasOpenIncident bool   `gorm:"column:has_open_incident"`
	}
	err := r.DB.WithContext(ctx).Raw(`
		SELECT o.id AS order_id, o.county_id, o.total_cents, o.paid_cents, o.refunded_cents,
		       COALESCE((SELECT oa.caregiver_id FROM order_assignments oa
		                 WHERE oa.order_id = o.id AND oa.status = 'ACCEPTED'
		                 ORDER BY oa.created_at DESC LIMIT 1),
		                (SELECT sr.caregiver_id FROM service_records sr
		                 WHERE sr.order_id = o.id AND sr.deleted_at = 0 LIMIT 1), '') AS caregiver_id,
		       COALESCE((SELECT MAX(l.created_at) FROM order_status_logs l
		                 WHERE l.order_id = o.id AND l.to_status = 'COMPLETED'), o.updated_at) AS completed_at,
		       CASE WHEN COALESCE(ops.snapshot ->> 'skuCode', '') IN ('TRANSPORT', 'MEAL') THEN 0
		            ELSE COALESCE((ops.snapshot ->> 'totalCents')::bigint,
		                          (SELECT COALESCE(SUM(oi.amount_cents), 0) FROM order_items oi
		                           WHERE oi.order_id = o.id AND oi.deleted_at = 0
		                             AND oi.sku_code NOT IN ('TRANSPORT', 'MEAL'))) END AS service_cents,
		       EXISTS(SELECT 1 FROM incidents i WHERE i.order_id = o.id AND i.deleted_at = 0 AND i.status <> 'CLOSED') AS has_open_incident
		FROM orders o
		LEFT JOIN order_price_snapshots ops ON ops.order_id = o.id
		WHERE o.id = ? AND o.deleted_at = 0 LIMIT 1`, orderID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	return &settlementapp.OrderEarningFacts{
		OrderID: row.OrderID, CountyID: row.CountyID, CaregiverID: row.CaregiverID,
		TotalCents: row.TotalCents, PaidCents: row.PaidCents, RefundedCents: row.RefundedCents,
		CompletedAt: row.CompletedAt, ServiceCents: row.ServiceCents, HasOpenIncident: row.HasOpenIncident,
	}, nil
}

// earningColumns is the one ledger projection every reader shares: the 后台应得列表 through
// ListEarnings, the 接单端收益 through Service.CaregiverEarnings (PRE-28, 2026-12-26 裁决) and
// FindEarningByOrder through scanEarnings. The display labels and the order payment facts are read
// here — not from a second SELECT in the order module — so the two ends can no longer derive different
// numbers for one order. Every column below is an additive field on the admin response, never a
// redefinition of an existing one.
const earningColumns = `
	e.id, e.order_id, COALESCE(o.order_no, '') AS order_no, COALESCE(o.sku_code, '') AS sku_name,
	e.caregiver_id, COALESCE(cg.name, '') AS caregiver_name, e.county_id,
	e.completed_at, e.gross_cents, e.platform_fee_cents, e.net_cents, e.deducted_cents,
	(e.net_cents - e.deducted_cents) AS payable_cents,
	e.status, e.available_at, e.settlement_item_id, e.frozen_reason,
	COALESCE(o.category, '') AS category, COALESCE(o.paid_cents, 0) AS order_paid_cents,
	COALESCE(o.refunded_cents, 0) AS refunded_cents,
	-- 项目名取首条订单明细（沿用接单端原展示口径），患者名取下单时的患者快照。
	COALESCE((SELECT oi.name FROM order_items oi
	          WHERE oi.order_id = e.order_id AND oi.deleted_at = 0
	          ORDER BY oi.created_at ASC, oi.id ASC LIMIT 1), '') AS item_name,
	COALESCE(ps.snapshot ->> 'name', '') AS patient_name,
	COALESCE(si.paid_at, 0) AS paid_at`

// earningFrom is the join block of that projection. settlement_items joins on its primary key, so one
// ledger row still yields one output row; an un-batched earning stores settlement_item_id as the
// blank-padded char(26) default, which matches no ULID and therefore contributes paid_at = 0.
const earningFrom = `
	FROM caregiver_earnings e
	LEFT JOIN orders o ON o.id = e.order_id
	LEFT JOIN caregivers cg ON cg.id = e.caregiver_id
	LEFT JOIN order_patient_snapshots ps ON ps.order_id = e.order_id
	LEFT JOIN settlement_items si ON si.id = e.settlement_item_id AND si.deleted_at = 0`

func (r *Repo) scanEarnings(ctx context.Context, where string, args ...any) ([]settlementapp.EarningItem, error) {
	var rows []settlementapp.EarningItem
	err := r.DB.WithContext(ctx).Raw(`
		SELECT `+earningColumns+`
		`+earningFrom+`
		WHERE `+where, args...).Scan(&rows).Error
	return rows, err
}

func (r *Repo) FindEarningByOrder(ctx context.Context, orderID string) (*settlementapp.EarningItem, error) {
	rows, err := r.scanEarnings(ctx, "e.order_id = ? AND e.deleted_at = 0 LIMIT 1", orderID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (r *Repo) InsertEarning(ctx context.Context, e *settlementapp.EarningItem) error {
	now := clock.NowMillis()
	return r.DB.WithContext(ctx).Exec(`
		INSERT INTO caregiver_earnings
		(id, order_id, caregiver_id, county_id, gross_cents, platform_fee_cents, net_cents, deducted_cents,
		 status, available_at, completed_at, settlement_item_id, frozen_reason, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, '', ?, ?, ?, 0)`,
		e.ID, e.OrderID, e.CaregiverID, e.CountyID, e.GrossCents, e.PlatformFeeCents, e.NetCents,
		e.Status, e.AvailableAt, e.CompletedAt, e.FrozenReason, now, now).Error
}

func (r *Repo) FreezeEarning(ctx context.Context, orderID, reason string) (*settlementapp.EarningItem, error) {
	now := clock.NowMillis()
	res := r.DB.WithContext(ctx).Exec(`
		UPDATE caregiver_earnings SET status = 'FROZEN', frozen_reason = ?, updated_at = ?
		WHERE order_id = ? AND deleted_at = 0 AND status IN ('ACCRUED','FROZEN')`, reason, now, orderID)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, nil
	}
	return r.FindEarningByOrder(ctx, orderID)
}

func (r *Repo) UnfreezeOrDeduct(ctx context.Context, orderID string, deductCents int64, incidentID string, now int64) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []struct {
			ID            string `gorm:"column:id"`
			NetCents      int64  `gorm:"column:net_cents"`
			DeductedCents int64  `gorm:"column:deducted_cents"`
			Status        string `gorm:"column:status"`
			CountyID      string `gorm:"column:county_id"`
		}
		if err := tx.Raw(`SELECT id, net_cents, deducted_cents, status, county_id FROM caregiver_earnings
			WHERE order_id = ? AND deleted_at = 0 FOR UPDATE`, orderID).Scan(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		e := rows[0]
		if e.Status == "SETTLED" {
			return nil
		}
		deduct := deductCents
		if deduct < 0 {
			deduct = 0
		}
		remaining := e.NetCents - e.DeductedCents
		if deduct > remaining {
			deduct = remaining
		}
		if deduct > 0 {
			newDeducted := e.DeductedCents + deduct
			newStatus := "ACCRUED"
			if newDeducted >= e.NetCents {
				newStatus = "SETTLED"
			}
			if err := tx.Exec(`UPDATE caregiver_earnings SET deducted_cents = ?, status = ?, frozen_reason = '', updated_at = ?
				WHERE id = ?`, newDeducted, newStatus, now, e.ID).Error; err != nil {
				return err
			}
			lines := []settlementapp.LedgerLine{
				{Account: "CAREGIVER_PAYABLE", Direction: "D", Amount: deduct},
				{Account: "PLATFORM_REVENUE", Direction: "C", Amount: deduct},
			}
			if err := insertLedgerTx(tx, orderID, incidentID, "INCIDENT_DEDUCT", lines, now); err != nil {
				return err
			}
			return nil
		}
		return tx.Exec(`UPDATE caregiver_earnings SET status = 'ACCRUED', frozen_reason = '', updated_at = ? WHERE id = ?`,
			now, e.ID).Error
	})
}

func insertLedgerTx(tx *gorm.DB, orderID, refID, bizType string, lines []settlementapp.LedgerLine, now int64) error {
	for _, l := range lines {
		if l.Amount <= 0 {
			continue
		}
		if err := tx.Exec(`INSERT INTO ledger_entries (id, order_id, account_code, direction, amount_cents, biz_type, ref_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id.New(), orderID, l.Account, l.Direction, l.Amount, bizType, refID, now).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *Repo) InsertLedger(ctx context.Context, orderID, refID, bizType string, lines []settlementapp.LedgerLine) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return insertLedgerTx(tx, orderID, refID, bizType, lines, clock.NowMillis())
	})
}

const batchColumns = `
	b.id, b.batch_no, b.county_id, b.period_start, b.period_end, b.status, b.total_cents, b.item_count,
	COALESCE(s.name, '') AS created_by_name, b.paid_at, b.payout_ref, b.created_at`

func (r *Repo) ListBatches(ctx context.Context, countyID, status, cursor string, limit int) ([]settlementapp.BatchRow, string, bool, error) {
	where := "b.deleted_at = 0"
	args := []any{}
	if countyID != "" {
		where += " AND b.county_id = ?"
		args = append(args, countyID)
	}
	if status != "" {
		where += " AND b.status = ?"
		args = append(args, status)
	}
	if cursor != "" {
		var curs []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("settlement_batches").Select("created_at, id").Where("id = ?", cursor).Limit(1).Scan(&curs).Error; err != nil {
			return nil, "", false, err
		}
		if len(curs) == 1 {
			where += " AND (b.created_at < ? OR (b.created_at = ? AND b.id < ?))"
			args = append(args, curs[0].CreatedAt, curs[0].CreatedAt, curs[0].ID)
		}
	}
	args = append(args, limit+1)
	var rows []settlementapp.BatchRow
	err := r.DB.WithContext(ctx).Raw(`SELECT `+batchColumns+` FROM settlement_batches b
		LEFT JOIN staff_users s ON s.id = b.created_by
		WHERE `+where+` ORDER BY b.created_at DESC, b.id DESC LIMIT ?`, args...).Scan(&rows).Error
	if err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	next := ""
	if hasMore && len(rows) > 0 {
		next = rows[len(rows)-1].ID
	}
	return rows, next, hasMore, nil
}

func (r *Repo) GetBatch(ctx context.Context, id string) (*settlementapp.BatchDetail, error) {
	var rows []settlementapp.BatchRow
	err := r.DB.WithContext(ctx).Raw(`SELECT `+batchColumns+` FROM settlement_batches b
		LEFT JOIN staff_users s ON s.id = b.created_by
		WHERE b.id = ? AND b.deleted_at = 0 LIMIT 1`, id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	detail := &settlementapp.BatchDetail{BatchRow: rows[0], Items: []settlementapp.BatchItem{}}
	if err := r.DB.WithContext(ctx).Raw(`
		SELECT i.id, i.caregiver_id, COALESCE(cg.name, '') AS caregiver_name, i.amount_cents,
		       i.item_count, i.status, i.payout_ref, i.paid_at
		FROM settlement_items i LEFT JOIN caregivers cg ON cg.id = i.caregiver_id
		WHERE i.batch_id = ? AND i.deleted_at = 0 ORDER BY i.amount_cents DESC, i.id ASC`, id).Scan(&detail.Items).Error; err != nil {
		return nil, err
	}
	return detail, nil
}

func (r *Repo) CreateBatch(ctx context.Context, countyID string, periodStart, periodEnd, now int64, createdBy string) (*settlementapp.BatchDetail, error) {
	var batchID string
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []struct {
			ID          string `gorm:"column:id"`
			CaregiverID string `gorm:"column:caregiver_id"`
			Payable     int64  `gorm:"column:payable"`
		}
		if err := tx.Raw(`
			SELECT e.id, e.caregiver_id, (e.net_cents - e.deducted_cents) AS payable
			FROM caregiver_earnings e
			WHERE e.deleted_at = 0 AND e.county_id = ? AND e.status = 'ACCRUED'
			  AND e.settlement_item_id = '' AND (e.net_cents - e.deducted_cents) > 0
			  -- 窗口上界取 min(入参 periodEnd, 数据库当前毫秒)。占位符必须写成带 ::bigint 标注的形式：
			  -- Postgres 会把函数里两个未标注类型的占位符默认解析成 text，真库直接报
			  -- "operator does not exist: bigint <= text"（2026-12-27 评审 M4 在兄弟库真链路上实测到的 500）。
			  -- 上界用数据库时钟而非入参，使 App 侧时钟漂移也无法把未到 T+holdDays 的应得放进批次。
			  AND e.available_at >= ? AND e.available_at <= LEAST(?::bigint, (extract(epoch from now())*1000)::bigint)
			ORDER BY e.caregiver_id ASC, e.id ASC FOR UPDATE`, countyID, periodStart, periodEnd).Scan(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return ErrNoSettleable
		}
		type group struct {
			ids   []string
			total int64
			count int
		}
		groups := map[string]*group{}
		order := []string{}
		for _, row := range rows {
			g, ok := groups[row.CaregiverID]
			if !ok {
				g = &group{}
				groups[row.CaregiverID] = g
				order = append(order, row.CaregiverID)
			}
			g.ids = append(g.ids, row.ID)
			g.total += row.Payable
			g.count++
		}
		day := time.UnixMilli(now + cstOffset).UTC().Format("060102")
		prefix := "SET-" + day + "-"
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", prefix).Error; err != nil {
			return err
		}
		var seq int64
		if err := tx.Raw(`SELECT COUNT(*) FROM settlement_batches WHERE batch_no LIKE ? || '%' AND deleted_at = 0`, prefix).Scan(&seq).Error; err != nil {
			return err
		}
		batchNo := fmt.Sprintf("%s%02d", prefix, seq+1)
		batchID = id.New()
		var total int64
		for _, cid := range order {
			total += groups[cid].total
		}
		if err := tx.Exec(`INSERT INTO settlement_batches
			(id, batch_no, county_id, period_start, period_end, status, total_cents, item_count, created_by, paid_at, payout_ref, created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, ?, ?, 'PENDING', ?, ?, ?, 0, '', ?, ?, 0)`,
			batchID, batchNo, countyID, periodStart, periodEnd, total, len(order), createdBy, now, now).Error; err != nil {
			return err
		}
		for _, cid := range order {
			g := groups[cid]
			itemID := id.New()
			if err := tx.Exec(`INSERT INTO settlement_items
				(id, batch_id, caregiver_id, amount_cents, item_count, status, payout_ref, paid_at, created_at, updated_at, deleted_at)
				VALUES (?, ?, ?, ?, ?, 'PENDING', '', 0, ?, ?, 0)`,
				itemID, batchID, cid, g.total, g.count, now, now).Error; err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE caregiver_earnings SET settlement_item_id = ?, updated_at = ? WHERE id IN ?`,
				itemID, now, g.ids).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return r.GetBatch(ctx, batchID)
}

// batchItemRow is one settlement_items row of a batch, as ConfirmPaid needs it: the amount CreateBatch
// froze at 建批 time, plus the id the rewrite is keyed by.
type batchItemRow struct {
	ItemID      string `gorm:"column:item_id"`
	AmountCents int64  `gorm:"column:amount_cents"`
}

// reconcileBatchAmounts is the PRE-52 rule (2026-12-27 裁决「打款前重算回调」) kept as a pure function:
// every item pays what the ledger owes now, not what was frozen at 建批, and the batch pays the sum of its
// items. Amounts are integer cents added in Go (AGENTS.md §6, no float), and the result depends on nothing
// but the two inputs, so running the recompute twice cannot drift the numbers. It returns the items whose
// amount_cents must be rewritten and the batch total the PAYOUT lines are built from.
//
// Why the frozen figure is stale: an 事故扣减 that is adjudicated after the batch was created only moves
// caregiver_earnings.deducted_cents (Repo.UnfreezeOrDeduct); settlement_items.amount_cents kept the pre-
// deduction sum, so the payout overpaid the caregiver and debited CAREGIVER_PAYABLE twice for the same
// money — once as INCIDENT_DEDUCT, once as PAYOUT.
func reconcileBatchAmounts(items []batchItemRow, payableByItem map[string]int64) ([]batchItemRow, int64) {
	changed := make([]batchItemRow, 0, len(items))
	var total int64
	for _, it := range items {
		payable := payableByItem[it.ItemID]
		total += payable
		if payable != it.AmountCents {
			it.AmountCents = payable
			changed = append(changed, it)
		}
	}
	return changed, total
}

// payoutLines is the PAYOUT 分录 of a batch: the caregiver's payable moves out of CAREGIVER_PAYABLE and
// into BANK_SETTLEMENT, one integer-cent amount on both sides. insertLedgerTx skips a line whose amount is
// not positive, so a batch whose earnings were fully deducted after 建批 writes no payout entry at all
// instead of an amount that would break chk_ledger_amount.
func payoutLines(total int64) []settlementapp.LedgerLine {
	return []settlementapp.LedgerLine{
		{Account: "CAREGIVER_PAYABLE", Direction: "D", Amount: total},
		{Account: "BANK_SETTLEMENT", Direction: "C", Amount: total},
	}
}

func (r *Repo) ConfirmPaid(ctx context.Context, batchID, payoutRef string, paidAt int64, actorID string) (*settlementapp.BatchDetail, error) {
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []struct {
			ID         string `gorm:"column:id"`
			Status     string `gorm:"column:status"`
			TotalCents int64  `gorm:"column:total_cents"`
			CountyID   string `gorm:"column:county_id"`
		}
		if err := tx.Raw("SELECT id, status, total_cents, county_id FROM settlement_batches WHERE id = ? AND deleted_at = 0 FOR UPDATE", batchID).Scan(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return ErrBatchNotPending
		}
		b := rows[0]
		if b.Status != "PENDING" {
			return ErrBatchNotPending
		}
		now := clock.NowMillis()
		// PRE-52: 先锁住本批要出账的账本行，再按当刻 payable 重算金额。并发的结案扣减因此只能在两个
		// 窗口里发生——重算之前落账（被下面的求和计入）或本事务提交之后（被 UnfreezeOrDeduct 的
		// status = 'SETTLED' 早退分支拒掉），不会出现「分录按旧额写、账本已扣减」。
		var locked []struct {
			ItemID  string `gorm:"column:settlement_item_id"`
			Payable int64  `gorm:"column:payable"`
		}
		if err := tx.Raw(`SELECT e.settlement_item_id, (e.net_cents - e.deducted_cents) AS payable
			FROM caregiver_earnings e
			WHERE e.deleted_at = 0 AND e.settlement_item_id IN (SELECT si.id FROM settlement_items si WHERE si.batch_id = ? AND si.deleted_at = 0)
			FOR UPDATE`, batchID).Scan(&locked).Error; err != nil {
			return err
		}
		payableByItem := make(map[string]int64, len(locked))
		for _, l := range locked {
			payableByItem[l.ItemID] += l.Payable
		}
		var items []batchItemRow
		if err := tx.Raw(`SELECT si.id AS item_id, si.amount_cents
			FROM settlement_items si WHERE si.batch_id = ? AND si.deleted_at = 0`, batchID).Scan(&items).Error; err != nil {
			return err
		}
		changed, total := reconcileBatchAmounts(items, payableByItem)
		for _, it := range changed {
			if err := tx.Exec(`UPDATE settlement_items SET amount_cents = ?, updated_at = ? WHERE id = ?`,
				it.AmountCents, now, it.ItemID).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec(`UPDATE settlement_batches SET status = 'PAID', payout_ref = ?, paid_at = ?, updated_at = ?, total_cents = ? WHERE id = ?`,
			payoutRef, paidAt, now, total, batchID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE settlement_items SET status = 'PAID', payout_ref = ?, paid_at = ?, updated_at = ? WHERE batch_id = ? AND deleted_at = 0`,
			payoutRef, paidAt, now, batchID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE caregiver_earnings SET status = 'SETTLED', updated_at = ?
			WHERE settlement_item_id IN (SELECT id FROM settlement_items WHERE batch_id = ? AND deleted_at = 0) AND deleted_at = 0`,
			now, batchID).Error; err != nil {
			return err
		}
		return insertLedgerTx(tx, "", batchID, "PAYOUT", payoutLines(total), now)
	})
	if err != nil {
		return nil, err
	}
	return r.GetBatch(ctx, batchID)
}

func (r *Repo) ListEarnings(ctx context.Context, countyID, status, caregiverID string, from, to int64, cursor string, limit int) ([]settlementapp.EarningItem, string, bool, error) {
	where := "e.deleted_at = 0"
	args := []any{}
	if countyID != "" {
		where += " AND e.county_id = ?"
		args = append(args, countyID)
	}
	if status != "" {
		where += " AND e.status = ?"
		args = append(args, status)
	}
	if caregiverID != "" {
		where += " AND e.caregiver_id = ?"
		args = append(args, caregiverID)
	}
	if from > 0 {
		where += " AND e.completed_at >= ?"
		args = append(args, from)
	}
	if to > 0 {
		// 左闭右开（AGENTS.md §6 与《工程规范与约定》§2.1 的统一区间约定；仓内同形制的窗口谓词见
		// analytics repository.go:53 的 created_at >= ? AND created_at < ? 与
		// order/infrastructure/caregiver_earnings_repo.go:26 的 submitted_at >= ? AND submitted_at < ?）。
		// PRE-28 的 J-5 记录：这里曾把上界写成闭区间，与接单端 [from,to) 的 to-1 换算互相抵消。
		// TestEarningsWindowIsHalfOpen 锁住本行比较符，注释里不要复述被禁形制（字面会让锁自污染）。
		where += " AND e.completed_at < ?"
		args = append(args, to)
	}
	if cursor != "" {
		var curs []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("caregiver_earnings").Select("created_at, id").Where("id = ?", cursor).Limit(1).Scan(&curs).Error; err != nil {
			return nil, "", false, err
		}
		if len(curs) == 1 {
			where += " AND (e.created_at < ? OR (e.created_at = ? AND e.id < ?))"
			args = append(args, curs[0].CreatedAt, curs[0].CreatedAt, curs[0].ID)
		}
	}
	args = append(args, limit+1)
	var rows []settlementapp.EarningItem
	err := r.DB.WithContext(ctx).Raw(`
		SELECT `+earningColumns+`
		`+earningFrom+`
		WHERE `+where+`
		ORDER BY e.created_at DESC, e.id DESC LIMIT ?`, args...).Scan(&rows).Error
	if err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	next := ""
	if hasMore && len(rows) > 0 {
		next = rows[len(rows)-1].ID
	}
	return rows, next, hasMore, nil
}
