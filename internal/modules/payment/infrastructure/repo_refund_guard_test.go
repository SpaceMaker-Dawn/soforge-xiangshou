package infrastructure

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// completeRefundSQL returns the literal SQL strings inside Repo.CompleteRefund.
func completeRefundSQL(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	fd, err := parser.ParseFile(fset, "repo.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse repo.go: %v", err)
	}
	var out []string
	ast.Inspect(fd, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "CompleteRefund" {
			return true
		}
		ast.Inspect(fn, func(inner ast.Node) bool {
			bl, ok := inner.(*ast.BasicLit)
			if ok && bl.Kind == token.STRING {
				out = append(out, strings.Trim(bl.Value, "`\""))
			}
			return true
		})
		return false
	})
	if len(out) == 0 {
		t.Fatal("no SQL literal found in Repo.CompleteRefund")
	}
	return out
}

// Review M2: the refund must not be able to push refunded_cents past paid_cents. The pre-check in the
// service is read-then-write, so the cap has to live inside the UPDATE itself and the caller has to
// look at the affected-row count. This lock fails on the pre-fix statement shape.
func TestCompleteRefundCapsRefundedCents(t *testing.T) {
	if _, err := os.Stat("repo.go"); err != nil {
		t.Fatalf("repo.go missing: %v", err)
	}
	stmts := completeRefundSQL(t)
	var ordersUpdate string
	for _, s := range stmts {
		if strings.Contains(s, "UPDATE orders SET refunded_cents") {
			if ordersUpdate != "" {
				t.Fatal("more than one orders refund update in CompleteRefund")
			}
			ordersUpdate = s
		}
	}
	if ordersUpdate == "" {
		t.Fatal("CompleteRefund must update orders.refunded_cents")
	}
	if !strings.Contains(ordersUpdate, "refunded_cents + ? <= paid_cents") {
		t.Fatalf("the refund UPDATE must carry the paid-cap guard in its WHERE clause, got:\n%s", ordersUpdate)
	}
	src, err := os.ReadFile("repo.go")
	if err != nil {
		t.Fatalf("read repo.go: %v", err)
	}
	start := strings.Index(string(src), "func (r *Repo) CompleteRefund")
	if start < 0 {
		t.Fatal("Repo.CompleteRefund is missing from repo.go")
	}
	body := string(src)[start:]
	if end := strings.Index(body[1:], "\nfunc "); end >= 0 {
		body = body[:end+1]
	}
	if !strings.Contains(body, "RowsAffected != 1") {
		t.Fatal("CompleteRefund must branch on RowsAffected (0 rows = the cap guard refused)")
	}
	if !strings.Contains(body, "ErrRefundCapExceeded") {
		t.Fatal("CompleteRefund must return paymentapp.ErrRefundCapExceeded so the service reports 45005")
	}
}
