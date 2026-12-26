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
