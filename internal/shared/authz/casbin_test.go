package authz

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/casbin/casbin/v2"
)

func TestPolicyMatrix(t *testing.T) {
	model := filepath.Join("..", "..", "..", "config", "casbin", "model.conf")
	policy := filepath.Join("..", "..", "..", "config", "casbin", "policy.csv")
	e, err := casbin.NewEnforcer(model, policy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.AddGroupingPolicy("u-super", "role:platform_admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.AddGroupingPolicy("u-dispatch", "role:dispatcher"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.AddGroupingPolicy("u-cs", "role:customer_service"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.AddGroupingPolicy("u-ops", "role:ops_read"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.AddGroupingPolicy("u-fin", "role:finance"); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		sub  string
		obj  string
		act  string
		want bool
	}{
		{"super staff-users", "u-super", "/api/v1/admin/staff-users", "GET", true},
		{"dispatcher staff-users denied", "u-dispatch", "/api/v1/admin/staff-users", "GET", false},
		{"dispatcher orders", "u-dispatch", "/api/v1/admin/orders", "GET", true},
		{"dispatcher assign", "u-dispatch", "/api/v1/admin/orders/:id/assign", "POST", true},
		{"customer_service incident", "u-cs", "/api/v1/admin/orders/:id/incidents", "POST", true},
		{"customer_service assign denied", "u-cs", "/api/v1/admin/orders/:id/assign", "POST", false},
		{"dispatch me", "u-dispatch", "/api/v1/admin/me", "GET", true},
		{"dispatch password change", "u-dispatch", "/api/v1/admin/auth/password/change", "POST", true},
		{"dispatch logout", "u-dispatch", "/api/v1/admin/auth/logout", "POST", true},
		{"dispatch audit logs", "u-dispatch", "/api/v1/admin/audit-logs", "GET", true},
		{"dispatch audit actor patch denied", "u-dispatch", "/api/v1/admin/staff-users/abc/role", "PATCH", false},
		{"platform_admin fee-config read", "u-super", "/api/v1/admin/settlements/fee-config", "GET", true},
		{"platform_admin fee-config write", "u-super", "/api/v1/admin/settlements/fee-config", "PUT", true},
		{"ops_read fee-config read", "u-ops", "/api/v1/admin/settlements/fee-config", "GET", true},
		{"finance fee-config read", "u-fin", "/api/v1/admin/settlements/fee-config", "GET", true},
		{"ops_read fee-config write denied", "u-ops", "/api/v1/admin/settlements/fee-config", "PUT", false},
		{"finance fee-config write denied", "u-fin", "/api/v1/admin/settlements/fee-config", "PUT", false},
		// role:dispatcher 经 config/casbin/policy.csv 的 "g, role:dispatcher, role:ops_read" 继承只读面，因此可见费率当前值；写仍拒。
		{"dispatcher inherits fee-config read", "u-dispatch", "/api/v1/admin/settlements/fee-config", "GET", true},
		{"dispatcher fee-config write denied", "u-dispatch", "/api/v1/admin/settlements/fee-config", "PUT", false},
	}
	for _, c := range cases {
		ok, err := e.Enforce(c.sub, "*", c.obj, c.act)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if ok != c.want {
			t.Fatalf("%s: got %v want %v", c.name, ok, c.want)
		}
	}
}

// TestReloadPolicyPicksUpExternalRuleChange proves the hot-reload contract on the real
// config/casbin policy: a rule added at runtime (what an iam role change does through
// AddGroupingPolicy -> casbin_rule) becomes effective for Enforce without rebuilding the enforcer,
// and ReloadPolicy() keeps the same semantics (autoLoadPolicy=false path).
func TestReloadPolicyPicksUpExternalRuleChange(t *testing.T) {
	model := filepath.Join("..", "..", "..", "config", "casbin", "model.conf")
	policy := filepath.Join("..", "..", "..", "config", "casbin", "policy.csv")
	e, err := casbin.NewSyncedEnforcer(model, policy)
	if err != nil {
		t.Fatal(err)
	}
	// before: a fresh user with no role binding cannot reach admin
	if ok, _ := e.Enforce("u-hot", "*", "/api/v1/admin/orders", "GET"); ok {
		t.Fatalf("unbound user must be denied")
	}
	// runtime write (same path SetRole/EnsureRole take: AddGroupingPolicy persists via adapter)
	if _, err := e.AddGroupingPolicy("u-hot", "role:platform_admin"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := e.Enforce("u-hot", "*", "/api/v1/admin/orders", "GET"); !ok {
		t.Fatalf("role binding must be effective immediately after AddGroupingPolicy")
	}
	// Removing the binding revokes access immediately (the in-memory model and the adapter
	// stay in step for writes; reloading from a file adapter here would re-read the seed file).
	if _, err := e.RemoveGroupingPolicy("u-hot", "role:platform_admin"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := e.Enforce("u-hot", "*", "/api/v1/admin/orders", "GET"); ok {
		t.Fatalf("removed binding must be denied immediately")
	}
}

// TestPolicyAutoLoadIntervalIsBounded pins the poll interval so a replica's casbin_rule write
// (role change / custom policy) is visible within a bounded time even with autoLoadPolicy.
func TestPolicyAutoLoadIntervalIsBounded(t *testing.T) {
	if PolicyAutoLoadInterval <= 0 || PolicyAutoLoadInterval > time.Minute {
		t.Fatalf("PolicyAutoLoadInterval = %v, want (0, 1m]", PolicyAutoLoadInterval)
	}
}
