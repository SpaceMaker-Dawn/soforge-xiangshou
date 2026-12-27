package infrastructure

// Static regression lock for the settlement-batch window SQL (2026-12-27 评审 M4).
//
// Why static: the fake Repo used by the application tests mirrors Go structs, not SQL. The service-side
// clamp is covered by application/batch_window_test.go, but two ways this statement can fail are only
// visible to a real Postgres, and both were actually observed against one while landing M4:
//   - an operand of LEAST left untyped is resolved as text by Postgres, so the comparison dies with
//     "operator does not exist: bigint <= text" (HTTP 500, no batch written);
//   - a placeholder/argument mismatch dies with "expected N arguments, got M".
// Both are runtime failures behind a green unit suite, so the lock reads the tracked source text. A
// missing or unparseable file is a failure, never a skip.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// createBatchRawSQL returns the first tx.Raw string literal inside Repo.CreateBatch together with the
// number of arguments passed after it.
func createBatchRawSQL(t *testing.T) (string, int) {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("cannot read working directory: %v", err)
	}
	root := dir
	for i := 0; i < 12; i++ {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			t.Fatalf("go.mod not found walking up from %q", dir)
		}
		root = parent
	}
	raw, err := os.ReadFile(filepath.Join(root, "internal", "modules", "settlement", "infrastructure", "repo.go"))
	if err != nil {
		t.Fatalf("required file is missing/unreadable: %v", err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")

	fnStart := strings.Index(src, "func (r *Repo) CreateBatch(")
	if fnStart < 0 {
		t.Fatal("Repo.CreateBatch not found - the lock must be updated with the function, not deleted")
	}
	rest := src[fnStart:]
	open := strings.Index(rest, "tx.Raw(`")
	if open < 0 {
		t.Fatal("no tx.Raw(` call inside Repo.CreateBatch")
	}
	body := rest[open+len("tx.Raw(`"):]
	tickEnd := strings.Index(body, "`")
	if tickEnd < 0 {
		t.Fatal("unterminated raw SQL literal in Repo.CreateBatch")
	}
	sql := body[:tickEnd]

	// Arguments follow the closing backtick: `..., argA, argB).Scan(...)`.
	tail := body[tickEnd+1:]
	end := strings.Index(tail, ")")
	if end < 0 {
		t.Fatal("cannot find the end of the tx.Raw argument list in Repo.CreateBatch")
	}
	args := 0
	for _, a := range strings.Split(strings.TrimSpace(tail[:end]), ",") {
		if strings.TrimSpace(a) != "" {
			args++
		}
	}
	return sql, args
}

func TestCreateBatchWindowSqlIsTypeSafe(t *testing.T) {
	sql, args := createBatchRawSQL(t)
	if !strings.Contains(sql, "caregiver_earnings") {
		t.Fatalf("the locked SQL no longer reads caregiver_earnings; got:\n%s", sql)
	}

	// 1) every LEAST operand must be an explicitly typed placeholder.
	parts := strings.Split(sql, "LEAST(")
	for _, operand := range parts[1:] {
		if !strings.HasPrefix(operand, "?::bigint") {
			t.Fatalf("LEAST operand is untyped (%q): Postgres resolves it as text and the query fails with "+
				"\"operator does not exist: bigint <= text\"", truncate(operand, 24))
		}
	}
	if len(parts) == 1 {
		t.Fatal("the batch window no longer clamps its upper bound with LEAST (review M4)")
	}

	// 2) placeholders and bound arguments must agree.
	if got := strings.Count(sql, "?"); got != args {
		t.Fatalf("placeholder/argument mismatch in Repo.CreateBatch: SQL has %d '?' but the call binds %d", got, args)
	}

	// 3) the window upper bound must come from the server clock, not only from the request payload
	//    (review M4: a future periodEnd used to pull earnings whose T+holdDays window has not elapsed).
	if !strings.Contains(sql, "extract(epoch from now())") {
		t.Fatal("the batch window upper bound no longer uses the database clock; a client-supplied periodEnd " +
			"would widen the batch again (review M4)")
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// TestLedgerProjectionIsShared locks the structural half of PRE-28 (2026-12-26 裁决): the 后台应得列表,
// FindEarningByOrder and the 接单端收益 all read one projection of caregiver_earnings. A second
// "SELECT … FROM caregiver_earnings" with its own column list is exactly how 展示口径 and 计提口径
// diverged before, so the guard counts the shared fragments instead of trusting a comment.
func TestLedgerProjectionIsShared(t *testing.T) {
	raw, err := os.ReadFile("repo.go")
	if err != nil {
		t.Fatalf("required file is missing/unreadable: repo.go (%v)", err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")

	if got := strings.Count(src, "+earningFrom+"); got != 2 {
		t.Fatalf("scanEarnings and ListEarnings must both append earningFrom, found %d uses", got)
	}
	if got := strings.Count(src, "+earningColumns+"); got != 2 {
		t.Fatalf("scanEarnings and ListEarnings must both select earningColumns, found %d uses", got)
	}
	// The label joins belong to the shared block only. Repo.CreateBatch reads caregiver_earnings too,
	// but as a settleable selection (id/caregiver_id/payable) — it must not grow its own label joins,
	// because that is how a second money口径 starts.
	for _, frag := range []string{
		"LEFT JOIN order_patient_snapshots ps ON ps.order_id = e.order_id",
		"LEFT JOIN settlement_items si ON si.id = e.settlement_item_id",
		"e.gross_cents", "e.platform_fee_cents",
	} {
		if got := strings.Count(src, frag); got != 1 {
			t.Errorf("%q must appear exactly once (inside the shared projection), found %d", frag, got)
		}
	}
	for _, col := range []string{
		"AS item_name", "AS patient_name", "AS category", "AS order_paid_cents", "AS refunded_cents", "AS paid_at",
		"(e.net_cents - e.deducted_cents) AS payable_cents",
	} {
		if !strings.Contains(earningColumns, col) {
			t.Errorf("earningColumns must expose %q — the caregiver view reads these through the same projection", col)
		}
	}
	// settlement_item_id is a blank-padded char(26) until a batch claims the row; the payout date must
	// still not come from a soft-deleted item.
	if !strings.Contains(earningFrom, "si.deleted_at = 0") {
		t.Error("earningFrom must filter settlement_items.deleted_at when joining for paid_at")
	}
}

// TestEarningsWindowIsHalfOpen locks J-5 (2026-12-27): the earnings list window must be 左闭右开 like the
// rest of the codebase (AGENTS.md §6, 《工程规范与约定》§2.1, and the two existing SQL windows in
// analytics/repository.go:53 and order/infrastructure/caregiver_earnings_repo.go:26). Before this fix the
// upper bound was inclusive, which the caregiver read had to cancel with a `to - 1` mapping — two
// half-fixes that only agreed as long as nobody changed either side, and which made the 后台 page include
// the boundary millisecond the 接单端 excluded. The lock is textual because the application tests run
// against a fake repository: only the SQL decides which rows a window returns.
func TestEarningsWindowIsHalfOpen(t *testing.T) {
	raw, err := os.ReadFile("repo.go")
	if err != nil {
		t.Fatalf("required file is missing/unreadable: repo.go (%v)", err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for _, frag := range []string{"e.completed_at >= ?", "e.completed_at < ?"} {
		if got := strings.Count(src, frag); got != 1 {
			t.Errorf("%q must appear exactly once in ListEarnings, found %d", frag, got)
		}
	}
	// Both window bounds must be placeholders, never an interpolated literal: the count above is on the
	// exact `column <=> ?` fragment, so a hardcoded millisecond cannot satisfy it.
	if got := strings.Count(src, "completed_at <="); got != 0 {
		t.Errorf("an inclusive upper bound on completed_at is exactly the J-5 drift, found %d", got)
	}
}

// confirmPaidSource returns the tracked text of Repo.ConfirmPaid, from its signature up to (but not
// including) the next top-level func.
func confirmPaidSource(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("repo.go")
	if err != nil {
		t.Fatalf("required file is missing/unreadable: repo.go (%v)", err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")
	start := strings.Index(src, "func (r *Repo) ConfirmPaid(")
	if start < 0 {
		t.Fatal("Repo.ConfirmPaid not found - the lock must be updated with the function, not deleted")
	}
	rest := src[start+len("func (r *Repo) ConfirmPaid("):]
	end := strings.Index(rest, "\nfunc ")
	if end < 0 {
		t.Fatal("cannot find the end of Repo.ConfirmPaid")
	}
	return src[start : start+end]
}

// flattenSQL collapses every run of whitespace so the lock reads one predicate instead of pinning the
// indentation of the statement it guards.
func flattenSQL(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// TestConfirmPaidRecomputesFromTheLedger is the PRE-52 form lock (2026-12-27 裁决「打款前重算回调」).
//
// Which layer it locks: the SQL inside Repo.ConfirmPaid — the only place where the payout amount is read
// out of caregiver_earnings. repo_reconcile_test.go can only see the arithmetic, because the application
// suite drives a fake Repo that mirrors Go structs; nothing but this statement decides
//   - that the payable comes from net_cents - deducted_cents (the same expression the shared projection
//     earningColumns exposes) and not from the frozen settlement_items.amount_cents,
//   - that both sides of that read keep the deleted_at = 0 projection and lock the rows (FOR UPDATE), so a
//     concurrent 结案扣减 is either counted or refused by the SETTLED guard,
//   - that the batch total, every item amount and the PAYOUT lines are written from the recomputed figure,
//   - and that all of it happens before the rows are flipped to PAID/SETTLED and before the entry is
//     inserted (a payout分录 written first would keep the old imbalance even with the right formula).
//
// A missing or unreadable repo.go is a failure, never a skip.
func TestConfirmPaidRecomputesFromTheLedger(t *testing.T) {
	fn := flattenSQL(confirmPaidSource(t))
	if fn == "" {
		t.Fatal("empty Repo.ConfirmPaid body")
	}

	// 1) the payable comes from the ledger, with the soft-delete projection and the row lock.
	for _, frag := range []string{
		"(e.net_cents - e.deducted_cents) AS payable",
		"WHERE e.deleted_at = 0 AND e.settlement_item_id IN (SELECT si.id FROM settlement_items si WHERE si.batch_id = ? AND si.deleted_at = 0) FOR UPDATE",
		"SELECT si.id AS item_id, si.amount_cents FROM settlement_items si WHERE si.batch_id = ? AND si.deleted_at = 0",
	} {
		if !strings.Contains(fn, frag) {
			t.Errorf("Repo.ConfirmPaid lost the recompute predicate %q; the payout would go back to the 建批 frozen amount (PRE-52)", frag)
		}
	}

	// 2) the recomputed figures are what gets written.
	for _, frag := range []string{
		"UPDATE settlement_items SET amount_cents = ?",
		"UPDATE settlement_batches SET status = 'PAID', payout_ref = ?, paid_at = ?, updated_at = ?, total_cents = ?",
		`insertLedgerTx(tx, "", batchID, "PAYOUT", payoutLines(total), now)`,
	} {
		if !strings.Contains(fn, frag) {
			t.Errorf("Repo.ConfirmPaid no longer writes %q", frag)
		}
	}
	// The frozen batch total must not reach the ledger any more: reading it is still fine (that statement
	// is the row lock), using it is not.
	if got := strings.Count(fn, "b.TotalCents"); got != 0 {
		t.Errorf("b.TotalCents is the 建批 frozen sum and must not be paid out, found %d uses (PRE-52)", got)
	}

	// 3) ordering: recompute -> amounts -> PAID/SETTLED -> PAYOUT entry.
	at := func(frag string) int {
		i := strings.Index(fn, frag)
		if i < 0 {
			t.Fatalf("ordering check needs %q in Repo.ConfirmPaid", frag)
		}
		return i
	}
	read := at("(e.net_cents - e.deducted_cents) AS payable")
	itemWrite := at("UPDATE settlement_items SET amount_cents = ?")
	batchWrite := at("total_cents = ?")
	settled := at("UPDATE caregiver_earnings SET status = 'SETTLED'")
	entry := at(`"PAYOUT"`)
	if !(read < itemWrite && itemWrite < batchWrite && batchWrite < settled && settled < entry) {
		t.Fatalf("PRE-52 needs the amounts recomputed before PAID/SETTLED and before the PAYOUT entry, got offsets read=%d item=%d batch=%d settled=%d entry=%d",
			read, itemWrite, batchWrite, settled, entry)
	}
}
