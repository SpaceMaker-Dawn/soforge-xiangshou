package infrastructure

import (
	"context"

	orderapp "guard-care/internal/modules/order/application"
)

// Earnings is the retired 接单端收益 read (PRE-28, 2026-12-26 裁决). It used to implement
// orderapp.EarningStore: one derived read over the caregiver's submitted handovers joined to the order
// and its order_items snapshot, recomputing base × live rate instead of reading caregiver_earnings.
// GET /api/v1/caregiver/earnings no longer calls it — orderapp.CaregiverEarningService now reads the
// settlement ledger through orderapp.EarningLedger, so 接单端 reports the accrual snapshot (including
// FROZEN/SETTLED and 事故扣减) rather than a 试算. Nothing references this method in the tree; it stays
// only because removing a file needs an explicit 裁决 (AGENTS.md §2.4). 派生金额与账本快照在费率调整后
// 本就可能不同（docs/接口覆盖与补全计划.md PRE-28 记录的实测差异），因此不得再把它接回任何用户可见路径。
//
// Status set is deliberately narrow: only COMPLETED / AFTER_SALES orders have been paid for and
// finished. CANCELLED / REFUNDING / REFUNDED produced no accrual, and anything still in service has
// not been handed over yet.
func (r *Repo) Earnings(ctx context.Context, caregiverID string, fromMs, toMs int64, limit int) ([]orderapp.EarningRow, error) {
	args := []any{caregiverID}
	where := `sr.caregiver_id = ? AND sr.deleted_at = 0 AND sr.submitted_at > 0
	         AND o.deleted_at = 0 AND o.status IN ('COMPLETED', 'AFTER_SALES')`
	if fromMs > 0 && toMs > fromMs {
		where += " AND sr.submitted_at >= ? AND sr.submitted_at < ?"
		args = append(args, fromMs, toMs)
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	args = append(args, limit)
	var rows []orderapp.EarningRow
	err := r.DB.WithContext(ctx).
		Raw(`SELECT o.id AS order_id, o.order_no, o.category, o.hospital_name,
		              o.status AS order_status, o.total_cents, o.paid_cents, o.refunded_cents,
		              COALESCE((SELECT oi.name FROM order_items oi
		                        WHERE oi.order_id = o.id AND oi.deleted_at = 0
		                        ORDER BY oi.created_at ASC, oi.id ASC LIMIT 1), '') AS item_name,
		              -- 计提基数只算服务行：TRANSPORT/MEAL 是代收代付，与 settlement 的 OrderFacts 同规则
		              COALESCE((SELECT SUM(oi.amount_cents) FROM order_items oi
		                        WHERE oi.order_id = o.id AND oi.deleted_at = 0
		                          AND oi.sku_code NOT IN ('TRANSPORT', 'MEAL')), 0) AS service_cents,
		              COALESCE(ops.snapshot ->> 'name', '') AS patient_name,
		              sr.submitted_at AS handover_at,
		              EXISTS(SELECT 1 FROM incidents i
		                     WHERE i.order_id = o.id AND i.deleted_at = 0 AND i.status = 'OPEN') AS has_open_incident
		       FROM service_records sr
		       JOIN orders o ON o.id = sr.order_id
		       LEFT JOIN order_patient_snapshots ops ON ops.order_id = o.id
		       WHERE `+where+`
		       ORDER BY sr.submitted_at DESC, sr.id DESC
		       LIMIT ?`, args...).
		Scan(&rows).Error
	return rows, err
}
