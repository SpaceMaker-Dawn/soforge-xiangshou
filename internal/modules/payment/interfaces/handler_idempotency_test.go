package interfaces

// Static regression lock for review S11.
//
// Why static: the payment handlers have no httptest fixtures in this module, so an endpoint that quietly
// drops back to c.ShouldBindJSON — and therefore stops reading Idempotency-Key — would still pass every
// unit test (the application layer is covered, the wiring above it is not). The contract documents all
// four payment writes as 「Idempotency-Key 必填」 — docs/API契约与接口清单.md:645 (PUT 渠道，速览表同口径见
// :304)、:654 (APP 发起支付)、:662 (退款)、:667 (手工对账) — and
// the reservation must fingerprint the *raw* body: gin's ShouldBindJSON consumes the stream, so a later
// hash of a re-read body would be empty and every replay would look identical.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// idempotencyHandlers are the write endpoints whose key requirement is documented, in the order the
// routes are mounted.
var idempotencyHandlers = []string{"saveChannel", "refund", "runRecon", "createPayment"}

func TestWriteHandlersReadIdempotencyKey(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "handler.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse handler.go: %v", err)
	}
	found := map[string]*ast.FuncDecl{}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if ok && fn.Name != nil {
			found[fn.Name.Name] = fn
		}
	}
	for _, name := range idempotencyHandlers {
		fn, ok := found[name]
		if !ok {
			t.Fatalf("handler %s not found in handler.go", name)
		}
		var rawRead, header, hashOfRaw bool
		ast.Inspect(fn, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch sel.Sel.Name {
			case "GetRawData":
				rawRead = true
			case "ShouldBindJSON":
				t.Errorf("%s must bind the parsed body itself: ShouldBindJSON drains the request stream", name)
			case "GetHeader":
				if len(call.Args) == 1 && stringLit(call.Args[0]) == "Idempotency-Key" {
					header = true
				}
			case "Hash":
				// idem.Hash(raw) — the fingerprint has to be taken from the raw body variable.
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == "idem" && len(call.Args) == 1 {
					if arg, ok := call.Args[0].(*ast.Ident); ok && arg.Name == "raw" {
						hashOfRaw = true
					}
				}
			}
			return true
		})
		for _, need := range []struct {
			label string
			ok    bool
		}{
			{"c.GetRawData()", rawRead},
			{`c.GetHeader("Idempotency-Key")`, header},
			{"idem.Hash(raw)", hashOfRaw},
		} {
			if !need.ok {
				t.Errorf("%s: missing %s — the endpoint is documented as Idempotency-Key 必填", name, need.label)
			}
		}
	}
}

func stringLit(e ast.Expr) (lit string) {
	b, ok := e.(*ast.BasicLit)
	if !ok || b.Kind != token.STRING {
		return ""
	}
	return strings.Trim(b.Value, "`\"")
}

// TestNoSecondIdempotencyImplementation guards AGENTS.md §4: the replay semantics live only
// in internal/shared/kernel/idem, and the package must not grow its own hash/store helpers.
func TestNoSecondIdempotencyImplementation(t *testing.T) {
	raw, err := os.ReadFile("handler.go")
	if err != nil {
		t.Fatalf("required file is missing/unreadable: handler.go (err %v)", err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for _, banned := range []string{"sha256.Sum256", "idempotency_keys", "func hash("} {
		if strings.Contains(src, banned) {
			t.Errorf("handler.go re-implements idempotency internals (%s); use internal/shared/kernel/idem", banned)
		}
	}
	if !strings.Contains(src, `"guard-care/internal/shared/kernel/idem"`) {
		t.Error("handler.go must route Idempotency-Key handling through the shared kernel package")
	}
}
