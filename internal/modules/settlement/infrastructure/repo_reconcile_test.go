package infrastructure

import (
	"testing"

	settlementapp "guard-care/internal/modules/settlement/application"
)

// PRE-52 (2026-12-27 裁决「打款前重算回调」) behaviour lock.
//
// The numbers are the case measured against a real Postgres while landing the M-1/M-2 review: a batch
// froze 57000 for a caregiver, an 事故扣减 of 5000 was adjudicated afterwards, and ConfirmPaid still
// wired 57000. The ledger then carried 62000 of debits against a 57000 credit — the accrual was never
// settled, it was settled twice.
//
// Why the lock is a pure-function test: Repo.ConfirmPaid is SQL, and the application suite runs against
// a fake Repo that mirrors Go structs, so neither layer can execute this statement. The rule itself
// (pay what the ledger owes now, and pay the sum of the items) is arithmetic, so it is tested here and
// the predicate it reads from is locked textually in repo_sql_test.go. A missing predicate there is a
// failure, never a skip.
func TestConfirmPaidPaysLedgerPayableNotTheFrozenAmount(t *testing.T) {
	// 建批后扣减：冻结 57000，账本现值 52000。
	items := []batchItemRow{{ItemID: "01ITEMA", AmountCents: 57000}}
	payable := map[string]int64{"01ITEMA": 52000}

	changed, total := reconcileBatchAmounts(items, payable)
	if total != 52000 {
		t.Fatalf("the batch must pay the current payable, got total=%d (frozen was 57000)", total)
	}
	if len(changed) != 1 || changed[0].ItemID != "01ITEMA" || changed[0].AmountCents != 52000 {
		t.Fatalf("the stale item amount must be rewritten to 52000, got %+v", changed)
	}

	// 分录左右平衡，且用的是重算后的数：借 CAREGIVER_PAYABLE / 贷 BANK_SETTLEMENT 同额。
	lines := payoutLines(total)
	if debit, credit := sideSum(lines, "D"), sideSum(lines, "C"); debit != 52000 || credit != 52000 {
		t.Fatalf("PAYOUT must be 52000 on both sides, got debit=%d credit=%d", debit, credit)
	}
	if acct, dir := accountOf(lines, "CAREGIVER_PAYABLE"); acct == "" || dir != "D" {
		t.Fatalf("the payout must debit the caregiver payable account, got %q/%q", acct, dir)
	}
	if acct, dir := accountOf(lines, "BANK_SETTLEMENT"); acct == "" || dir != "C" {
		t.Fatalf("the payout must credit the bank settlement account, got %q/%q", acct, dir)
	}
	// 同一张应付款账户在三种分录之后归零：计提贷 57000、扣减借 5000、打款借 52000。
	if net := int64(57000) - 5000 - sideSum(lines, "D"); net != 0 {
		t.Fatalf("CAREGIVER_PAYABLE must net to 0 after accrue/deduct/payout, drift=%d cents", net)
	}

	// 幂等：把重算结果再喂一遍（连点两次确认打款），金额与合计都不得再动。
	again, totalAgain := reconcileBatchAmounts(changed, payable)
	if len(again) != 0 {
		t.Fatalf("a settled item must not be rewritten again, got %+v", again)
	}
	if totalAgain != total {
		t.Fatalf("the recompute must be a pure function of the ledger, totals %d then %d", total, totalAgain)
	}
}

// TestConfirmPaidLeavesUntouchedItemsAlone covers the other shapes a batch can hold at 打款确认: an item
// nobody deducted after 建批 (no rewrite, so the common path writes nothing new) and a batch where only
// one of two caregivers was deducted (the total is the sum of the items, not the sum of the frozen
// figures). An item whose ledger rows are gone is owed nothing — that is what the ledger says.
func TestConfirmPaidLeavesUntouchedItemsAlone(t *testing.T) {
	items := []batchItemRow{
		{ItemID: "01ITEMA", AmountCents: 57000},
		{ItemID: "01ITEMB", AmountCents: 30000},
	}
	payable := map[string]int64{"01ITEMA": 52000, "01ITEMB": 30000}

	changed, total := reconcileBatchAmounts(items, payable)
	if total != 82000 {
		t.Fatalf("an untouched item keeps its amount, got total=%d", total)
	}
	if len(changed) != 1 || changed[0].ItemID != "01ITEMA" {
		t.Fatalf("only the deducted item may be rewritten, got %+v", changed)
	}

	// 账本行全部消失（被软删）⇒ 该明细当前应付 0，批次合计随之收敛；insertLedgerTx 跳过非正额，
	// 所以这种批次不会写下金额为 0 的 PAYOUT 分录。
	empty, zeroTotal := reconcileBatchAmounts([]batchItemRow{{ItemID: "01ITEMC", AmountCents: 9000}}, nil)
	if len(empty) != 1 || empty[0].AmountCents != 0 || zeroTotal != 0 {
		t.Fatalf("an item with no ledger rows is owed 0, got %+v total=%d", empty, zeroTotal)
	}
	if got := sideSum(payoutLines(zeroTotal), "D"); got != 0 {
		t.Fatalf("the payout figure must follow the batch total, got %d", got)
	}
}

func sideSum(lines []settlementapp.LedgerLine, direction string) int64 {
	var sum int64
	for _, l := range lines {
		if l.Direction == direction {
			sum += l.Amount
		}
	}
	return sum
}

func accountOf(lines []settlementapp.LedgerLine, account string) (string, string) {
	for _, l := range lines {
		if l.Account == account {
			return l.Account, l.Direction
		}
	}
	return "", ""
}
