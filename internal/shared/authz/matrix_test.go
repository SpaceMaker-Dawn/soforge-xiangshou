package authz

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/casbin/casbin/v2"
)

// protectedGroups are the Gin groups that carry Auth + Casbin (internal/bootstrap/app.go): every
// route registered on them must be granted to at least one role in config/casbin/policy.csv.
var protectedGroups = []string{"/api/v1/admin", "/api/v1/app", "/api/v1/caregiver", "/api/v1/mini"}

// allRoles is the full role vocabulary of policy.csv (8 Casbin roles, 工程规范 §7).
var allRoles = []string{
	"role:platform_admin",
	"role:county_manager",
	"role:dispatcher",
	"role:finance",
	"role:customer_service",
	"role:ops_read",
	"role:customer",
	"role:caregiver",
}

// ---------------------------------------------------------------------------
// Route collection: parse bootstrap/app.go group wiring + handler route literals
// ---------------------------------------------------------------------------

type registeredRoute struct {
	method string
	path   string
	// role-independent: prefix (one of protectedGroups) the route was registered on.
	group string
}

var (
	reGroupPrefix = regexp.MustCompile(`(?m)(\w+)\s*:=\s*v1\.Group\("([^"]+)"\)`)
	reVarCtor     = regexp.MustCompile(`(?m)(\w+)\s*:=\s*(\w+)\.New(\w+)\(`)
	reImportAlias = regexp.MustCompile(`(\w+)\s+"guard-care/internal/modules/(\w+)/(?:interfaces|infrastructure)"`)
	reWiring      = regexp.MustCompile(`(?m)^\s*(\w+)\.(Register\w+|Get\w*|Add\w*)\((\w+)`)
	reFuncRecv    = regexp.MustCompile(`^func \((\w+) \*(\w+)\) (\w+)\((\w+) \*gin\.RouterGroup\)`)
	reRouteCall   = regexp.MustCompile(`^\s*\w+\.(GET|POST|PUT|PATCH|DELETE)\("([^"]+)"`)
	reCtorRecv    = regexp.MustCompile(`func New(\w+)\([^)]*\)\s*\*(\w+)`)
)

// collectProtectedRoutes derives the full set of protected routes from the same source the
// bootstrap wiring uses (group prefixes + handler route literals), so a newly registered route
// shows up here without any hand-maintained list.
func collectProtectedRoutes(t *testing.T) []registeredRoute {
	t.Helper()
	root := filepath.Join("..", "..", "..")
	appRaw, err := os.ReadFile(filepath.Join(root, "internal", "bootstrap", "app.go"))
	if err != nil {
		t.Fatalf("read app.go: %v", err)
	}
	app := string(appRaw)

	aliasMod := map[string]string{}
	for _, m := range reImportAlias.FindAllStringSubmatch(app, -1) {
		aliasMod[m[1]] = m[2]
	}
	groupPrefix := map[string]string{"v1": "/api/v1"}
	for _, m := range reGroupPrefix.FindAllStringSubmatch(app, -1) {
		groupPrefix[m[1]] = "/api/v1/" + strings.Trim(m[2], "/")
	}
	varMod := map[string]string{}
	for _, m := range reVarCtor.FindAllStringSubmatch(app, -1) {
		if mod, ok := aliasMod[m[2]]; ok {
			varMod[m[1]] = mod
		}
	}
	varCtor := map[string]string{}
	for _, m := range reVarCtor.FindAllStringSubmatch(app, -1) {
		varCtor[m[1]] = "New" + m[3]
	}

	// handler routes per (module, receiver type, method) + constructor -> receiver type
	type key struct{ mod, recv, method string }
	routes := map[key][]string{}
	ctorRecv := map[[2]string]string{}
	for _, f := range mustGlob(t, filepath.Join(root, "internal", "modules", "*", "interfaces", "*.go")) {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		mod := filepath.Base(filepath.Dir(filepath.Dir(f)))
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		txt := string(raw)
		for _, m := range reCtorRecv.FindAllStringSubmatch(txt, -1) {
			ctorRecv[[2]string{mod, "New" + m[1]}] = m[2]
		}
		var curRecv, curMethod string
		for _, line := range strings.Split(txt, "\n") {
			if m := reFuncRecv.FindStringSubmatch(line); m != nil {
				curRecv, curMethod = m[2], m[3]
				continue
			}
			if strings.HasPrefix(line, "func ") {
				curRecv = ""
				continue
			}
			if curRecv == "" {
				continue
			}
			if m := reRouteCall.FindStringSubmatch(line); m != nil {
				routes[key{mod, curRecv, curMethod}] = append(routes[key{mod, curRecv, curMethod}], m[1]+" "+m[2])
			}
		}
	}

	seen := map[string]bool{}
	var out []registeredRoute
	for _, m := range reWiring.FindAllStringSubmatch(app, -1) {
		vm, method, grp := m[1], m[2], m[3]
		mod, ok := varMod[vm]
		if !ok {
			continue
		}
		recv := ctorRecv[[2]string{mod, varCtor[vm]}]
		if recv == "" {
			continue
		}
		prefix := groupPrefix[grp]
		if prefix == "" {
			continue
		}
		isProtected := false
		for _, g := range protectedGroups {
			// exact group, not the /auth public sub-groups
			if prefix == g {
				isProtected = true
				break
			}
		}
		if !isProtected {
			continue
		}
		for _, r := range routes[key{mod, recv, method}] {
			parts := strings.SplitN(r, " ", 2)
			full := prefix + parts[1]
			k := parts[0] + " " + full
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, registeredRoute{method: parts[0], path: full, group: prefix})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].path != out[j].path {
			return out[i].path < out[j].path
		}
		return out[i].method < out[j].method
	})
	return out
}

func mustGlob(t *testing.T, pattern string) []string {
	t.Helper()
	matches, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatalf("glob %s: %v", pattern, err)
	}
	if len(matches) == 0 {
		t.Fatalf("glob %s matched nothing", pattern)
	}
	return matches
}

// ---------------------------------------------------------------------------
// The matrix test
// ---------------------------------------------------------------------------

// TestAuthorizationMatrix drives the REAL enforcer built from config/casbin/{model.conf,policy.csv}
// against every protected route for each of the 8 roles:
//
//   - platform_admin must be allowed every /api/v1/admin/* route (it is the super role);
//   - customer must be allowed every /api/v1/app/* + /api/v1/mini/* route and nothing under
//     /api/v1/admin/* or /api/v1/caregiver/*;
//   - caregiver must be allowed every /api/v1/caregiver/* route and nothing else;
//   - every route must be granted to at least one role (catches a newly registered route whose
//     policy row was forgotten — otherwise only super admin could call it, silently);
//   - every admin route used by a known role must actually be in the matrix; the per-role counts
//     are pinned so a policy edit that drops or adds a grant fails loudly until the matrix is
//     updated together with docs/API契约与接口清单.md 权限矩阵.
func TestAuthorizationMatrix(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	e, err := casbin.NewEnforcer(
		filepath.Join(root, "config", "casbin", "model.conf"),
		filepath.Join(root, "config", "casbin", "policy.csv"))
	if err != nil {
		t.Fatalf("build enforcer: %v", err)
	}
	routes := collectProtectedRoutes(t)
	if len(routes) < 140 {
		t.Fatalf("collected only %d protected routes, expected the full set", len(routes))
	}

	// Bind a synthetic user per role and check the (role x route) matrix.
	users := map[string]string{}
	for _, role := range allRoles {
		u := "matrix-" + strings.TrimPrefix(role, "role:")
		users[role] = u
		if _, err := e.AddGroupingPolicy(u, role); err != nil {
			t.Fatalf("bind %s: %v", role, err)
		}
	}
	check := func(role, method, path string) bool {
		ok, err := e.Enforce(users[role], "*", path, method)
		if err != nil {
			t.Fatalf("enforce %s %s %s: %v", role, method, path, err)
		}
		return ok
	}

	if len(routes) == 0 {
		t.Fatalf("no protected routes collected")
	}
	// 1) platform_admin: super role allowed every admin route.
	for _, r := range routes {
		if r.group != "/api/v1/admin" {
			continue
		}
		if !check("role:platform_admin", r.method, r.path) {
			t.Errorf("platform_admin denied admin route %s %s", r.method, r.path)
		}
	}
	// 2) customer: app + mini allowed; admin/caregiver denied.
	for _, r := range routes {
		want := r.group == "/api/v1/app" || r.group == "/api/v1/mini"
		if got := check("role:customer", r.method, r.path); got != want {
			t.Errorf("customer %s %s = %v, want %v", r.method, r.path, got, want)
		}
	}
	// 3) caregiver: caregiver group allowed; everything else denied.
	for _, r := range routes {
		want := r.group == "/api/v1/caregiver"
		if got := check("role:caregiver", r.method, r.path); got != want {
			t.Errorf("caregiver %s %s = %v, want %v", r.method, r.path, got, want)
		}
	}
	// 4) every route is granted to at least one role (no orphan route).
	for _, r := range routes {
		granted := false
		for _, role := range allRoles {
			if check(role, r.method, r.path) {
				granted = true
				break
			}
		}
		if !granted {
			t.Errorf("route %s %s is not granted to any role in policy.csv", r.method, r.path)
		}
	}
	// 5) system roles (SYSTEM) never enter Casbin; customer/caregiver never reach admin.
	if check("role:customer", "GET", "/api/v1/admin/orders") {
		t.Errorf("customer must never reach admin routes")
	}
	if check("role:caregiver", "GET", "/api/v1/admin/orders") {
		t.Errorf("caregiver must never reach admin routes")
	}
	// 6) capability probe: only platform_admin holds the county-wide data scope probe route.
	for _, role := range allRoles {
		got := check(role, PlatformScopeProbeMethod, PlatformScopeProbePath)
		want := role == "role:platform_admin"
		if got != want {
			t.Errorf("county-scope probe for %s = %v, want %v", role, got, want)
		}
	}

	// 7) per-role allowed counts are pinned against the policy file: any policy change must update
	//    this table (and the docs 权限矩阵) in the same change.
	wantCounts := map[string]int{
		"role:platform_admin":   68, // every admin route
		"role:county_manager":   61, // own writes + inherited dispatcher/finance/customer_service/ops_read
		"role:dispatcher":       33,
		"role:finance":          35,
		"role:customer_service": 31,
		"role:ops_read":         29,
		"role:customer":         64, // 33 app + 31 mini
		"role:caregiver":        19,
	}
	for _, role := range allRoles {
		n := 0
		for _, r := range routes {
			if check(role, r.method, r.path) {
				n++
			}
		}
		if n != wantCounts[role] {
			t.Errorf("role %s allowed %d/%d routes, pinned matrix says %d (update the matrix with the policy change)",
				role, n, len(routes), wantCounts[role])
		}
	}

	// 8) inherited read surfaces: county_manager inherits dispatcher/finance/customer_service and
	//    through them ops_read; a county_manager must be allowed GET /api/v1/admin/orders (ops_read)
	//    but denied POST /api/v1/admin/staff-users (platform_admin only).
	if !check("role:county_manager", "GET", "/api/v1/admin/orders") {
		t.Errorf("county_manager must inherit ops_read GET admin/orders")
	}
	if check("role:county_manager", "POST", "/api/v1/admin/staff-users") {
		t.Errorf("county_manager must not create staff users")
	}
	if check("role:ops_read", "POST", "/api/v1/admin/orders/:id/assign") {
		t.Errorf("ops_read must not assign orders")
	}
	if !check("role:dispatcher", "POST", "/api/v1/admin/orders/:id/assign") {
		t.Errorf("dispatcher must assign orders")
	}
	_ = sort.Strings
}
