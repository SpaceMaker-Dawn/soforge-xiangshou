package authz

import (
	"path/filepath"
	"testing"

	"github.com/casbin/casbin/v2"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// newSQLiteEnforcer builds a CasbinEnforcer against an in-memory SQLite casbin_rule table so the
// ResetPolicies contract (wipe + re-seed from policy.csv) is testable without PostgreSQL.
func newSQLiteEnforcer(t *testing.T) *CasbinEnforcer {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	// gorm-adapter creates its table on first use via NewAdapterByDBWithCustomTable
	adapter, err := gormadapter.NewAdapterByDBWithCustomTable(db, nil, "casbin_rule")
	if err != nil {
		t.Fatalf("adapter: %v", err)
	}
	model := filepath.Join("..", "..", "..", "config", "casbin", "model.conf")
	policy := filepath.Join("..", "..", "..", "config", "casbin", "policy.csv")
	e, err := casbin.NewSyncedEnforcer(model, adapter)
	if err != nil {
		t.Fatalf("enforcer: %v", err)
	}
	if err := seedPolicies(e, policy); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := e.LoadPolicy(); err != nil {
		t.Fatalf("load: %v", err)
	}
	return &CasbinEnforcer{E: e, DB: db, Table: "casbin_rule", PolicyPath: policy}
}

// TestResetPoliciesWipesAndReseeds covers 方案 §4 "每次启动测试前重新初始化权限":
// ResetPolicies clears every runtime rule (including bindings created after start) and restores
// the seed matrix from policy.csv.
func TestResetPoliciesWipesAndReseeds(t *testing.T) {
	c := newSQLiteEnforcer(t)
	// baseline: super admin wildcard works, a random binding does not
	if ok, _ := c.E.Enforce("u-super", "*", "/api/v1/admin/orders", "GET"); ok {
		// u-super is not bound yet at seed; binding comes below
	}
	if _, err := c.E.AddGroupingPolicy("u-super", "role:platform_admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.E.AddGroupingPolicy("u-guest", "role:platform_admin"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := c.E.Enforce("u-guest", "*", "/api/v1/admin/orders", "GET"); !ok {
		t.Fatalf("guest binding should be active before reset")
	}
	// runtime noise policy row, outside the seed
	if _, err := c.E.AddPolicy("role:temp_custom", "*", "/api/v1/admin/temp", "GET"); err != nil {
		t.Fatal(err)
	}

	if err := c.ResetPolicies(); err != nil {
		t.Fatalf("ResetPolicies: %v", err)
	}
	// every runtime rule is gone
	if ok, _ := c.E.Enforce("u-guest", "*", "/api/v1/admin/orders", "GET"); ok {
		t.Fatalf("runtime binding must be wiped by reset")
	}
	if ok, _ := c.E.Enforce("u-super", "*", "/api/v1/admin/orders", "GET"); ok {
		t.Fatalf("runtime super binding must be wiped by reset too")
	}
	// the seed matrix is restored: a fresh binding takes effect, the policy.csv rows still grant.
	if _, err := c.E.AddGroupingPolicy("u-reset", "role:platform_admin"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := c.E.Enforce("u-reset", "*", "/api/v1/admin/orders", "GET"); !ok {
		t.Fatalf("seed matrix must grant platform_admin after reset")
	}
	if ok, _ := c.E.Enforce("u-reset", "*", "/api/v1/admin/county-scope", "GET"); !ok {
		t.Fatalf("county-scope capability row must be back after reset")
	}
}
