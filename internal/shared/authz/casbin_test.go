package authz

import (
	"path/filepath"
	"testing"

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
