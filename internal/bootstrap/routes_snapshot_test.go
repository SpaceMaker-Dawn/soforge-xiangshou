package bootstrap

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestRouteRegistrySnapshot is the machine-checkable routes <-> contract reconciliation (方案 P-4):
// every route registered on the engine is derived from the source handlers' route calls and the
// bootstrap group wiring. It pins the registered endpoint count per prefix so that adding or removing
// an endpoint without touching this snapshot (and the API contract) fails CI loudly.
//
// The snapshot is intentionally a count per prefix, not a full path list: the full authoritative
// endpoint list is docs/API契约与接口清单.md; this test only detects drift.
func TestRouteRegistrySnapshot(t *testing.T) {
	root := filepath.Join("..", "..")
	routeCall := regexp.MustCompile(`\.(GET|POST|PUT|PATCH|DELETE)\("([^"]+)"`)
	counts := map[string]int{}
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() {
				if e.Name() == "testdata" {
					continue
				}
				walk(filepath.Join(dir, e.Name()))
				continue
			}
			name := e.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatalf("read %s: %v", name, err)
			}
			text := string(raw)
			// only handler files register routes; limit to the interfaces packages
			if !strings.Contains(filepath.ToSlash(dir), "/modules/") || !strings.HasSuffix(filepath.ToSlash(dir), "/interfaces") {
				continue
			}
			// module name is the directory 2 levels up: modules/<mod>/interfaces
			mod := filepath.Base(filepath.Dir(filepath.Dir(filepath.Join(dir, name))))
			matches := routeCall.FindAllStringSubmatch(text, -1)
			if len(matches) == 0 {
				continue
			}
			counts[mod] += len(matches)
		}
	}
	walk(filepath.Join(root, "internal", "modules"))

	// Expected total route registrations per module (2026-12-27 after the governance batch).
	// Update together with docs/API契约与接口清单.md when adding/removing an endpoint.
	want := map[string]int{
		"analytics":  1,
		"audit":      1,
		"caregiver":  12, // 8 admin + 4 self (me, me/eligibility, credentials GET/POST)
		"catalog":    14, // meta 1 + pricebook 5 + quote 1 + app catalog 3 + mini 别名 4（catalog 3 + quotes 1）
		"compliance": 13, // templates 5 + customer compliance 4 + mini 别名 4
		"health":     2,
		"iam":        29,
		"order":      37, // 30 + mini/orders 别名 7
		"partner":    13,
		"patient":    28, // 14 + mini/patients 别名 14
		"payment":    16, // 14 + mini/orders/:id/payments 别名 2
		"platform":   2,
		"settlement": 7,
	}
	for mod, w := range want {
		if counts[mod] != w {
			t.Errorf("module %s: registered routes = %d, snapshot = %d (update the snapshot AND docs/API契约 when an endpoint changes)", mod, counts[mod], w)
		}
	}
	var unknown []string
	for mod := range counts {
		if _, ok := want[mod]; !ok {
			unknown = append(unknown, mod)
		}
	}
	sort.Strings(unknown)
	if len(unknown) > 0 {
		t.Errorf("modules with routes not in snapshot: %v", unknown)
	}
}
