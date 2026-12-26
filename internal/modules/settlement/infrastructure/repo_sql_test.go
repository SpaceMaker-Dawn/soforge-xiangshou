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
