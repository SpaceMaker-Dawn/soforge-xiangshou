package authz

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/casbin/casbin/v2"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"gorm.io/gorm"
)

type CasbinEnforcer struct {
	E *casbin.SyncedEnforcer
	// DB/table are kept so ResetPolicies can clear casbin_rule and re-seed from policy.csv
	// (development/test bootstrap only; see cmd/bootstrap).
	DB        *gorm.DB
	Table     string
	PolicyPath string
}

// PolicyAutoLoadInterval is the poll interval of the auto-load loop when casbin.autoLoadPolicy is
// on: another replica's casbin_rule write (role change, custom policy) becomes visible within it.
const PolicyAutoLoadInterval = 30 * time.Second

// New builds the enforcer backed by casbin_rule (gorm-adapter) and seeds the role policies from
// policy.csv. autoLoad=true starts the SyncedEnforcer auto-load loop (config casbin.autoLoadPolicy);
// when off, callers reload explicitly via ReloadPolicy after a runtime policy write.
func New(db *gorm.DB, modelRel, policyRel, table, configDir string, autoLoad bool) (*CasbinEnforcer, error) {
	if table == "" {
		table = "casbin_rule"
	}
	adapter, err := gormadapter.NewAdapterByDBWithCustomTable(db, nil, table)
	if err != nil {
		return nil, fmt.Errorf("casbin adapter: %w", err)
	}
	modelPath := filepath.Join(configDir, modelRel)
	policyPath := filepath.Join(configDir, policyRel)
	e, err := casbin.NewSyncedEnforcer(modelPath, adapter)
	if err != nil {
		return nil, fmt.Errorf("casbin enforcer: %w", err)
	}
	if err := seedPolicies(e, policyPath); err != nil {
		return nil, err
	}
	if err := e.LoadPolicy(); err != nil {
		return nil, fmt.Errorf("casbin load policy: %w", err)
	}
	if autoLoad {
		e.StartAutoLoadPolicy(PolicyAutoLoadInterval)
	}
	return &CasbinEnforcer{E: e, DB: db, Table: table, PolicyPath: policyPath}, nil
}

// ResetPolicies wipes every row of casbin_rule (all p and g rules) and re-seeds the role policies
// and role inheritance from config/casbin/policy.csv. It is the development/test "每次启动重置
// 权限" primitive: production must never call it (cmd/bootstrap gates it behind GC_RESET_DEV=1).
// The in-memory enforcer is reloaded from the adapter when the seed completes, so the caller sees
// the freshly seeded matrix without restarting.
func (c *CasbinEnforcer) ResetPolicies() error {
	if c == nil || c.DB == nil {
		return fmt.Errorf("casbin reset: enforcer has no database handle")
	}
	if err := c.DB.Exec("DELETE FROM " + c.Table).Error; err != nil {
		return fmt.Errorf("casbin reset: clear %s: %w", c.Table, err)
	}
	if c.E != nil {
		if err := c.E.LoadPolicy(); err != nil {
			return fmt.Errorf("casbin reset: reload after clear: %w", err)
		}
	}
	if err := seedPolicies(c.E, c.PolicyPath); err != nil {
		return err
	}
	if err := c.E.LoadPolicy(); err != nil {
		return fmt.Errorf("casbin reset: load seeded policy: %w", err)
	}
	return nil
}

func seedPolicies(e *casbin.SyncedEnforcer, policyPath string) error {
	f, err := os.Open(policyPath)
	if err != nil {
		return fmt.Errorf("open policy file: %w", err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.TrimLeadingSpace = true
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return fmt.Errorf("read policy file: %w", err)
	}
	for _, row := range rows {
		if len(row) < 2 {
			continue
		}
		ptype := strings.TrimSpace(row[0])
		if strings.HasPrefix(ptype, "\ufeff") {
			ptype = strings.TrimPrefix(ptype, "\ufeff")
		}
		params := make([]string, 0, len(row)-1)
		for _, c := range row[1:] {
			params = append(params, strings.TrimSpace(c))
		}
		switch ptype {
		case "p":
			args := make([]interface{}, len(params))
			for i, v := range params {
				args[i] = v
			}
			if _, err := e.AddNamedPolicy("p", args...); err != nil {
				return fmt.Errorf("seed policy %v: %w", params, err)
			}
		case "g":
			args := make([]interface{}, len(params))
			for i, v := range params {
				args[i] = v
			}
			if _, err := e.AddNamedGroupingPolicy("g", args...); err != nil {
				return fmt.Errorf("seed grouping %v: %w", params, err)
			}
		}
	}
	return nil
}

func (c *CasbinEnforcer) Enforce(sub, dom, obj, act string) (bool, error) {
	return c.E.Enforce(sub, dom, obj, act)
}

// GetRole returns the first role code (without "role:" prefix) bound to a staff user.
func (c *CasbinEnforcer) GetRole(userID string) (string, error) {
	roles, err := c.E.GetRolesForUser(userID)
	if err != nil {
		return "", err
	}
	if len(roles) == 0 {
		return "", nil
	}
	return strings.TrimPrefix(roles[0], "role:"), nil
}

// EnsureRole binds userID to role:<roleCode> idempotently; if already bound to the same role it is a no-op.
func (c *CasbinEnforcer) EnsureRole(userID, roleCode string) error {
	target := "role:" + strings.TrimPrefix(roleCode, "role:")
	roles, err := c.E.GetRolesForUser(userID)
	if err != nil {
		return err
	}
	if len(roles) == 1 && roles[0] == target {
		return nil
	}
	if _, err := c.E.RemoveFilteredGroupingPolicy(0, userID); err != nil {
		return err
	}
	_, err = c.E.AddGroupingPolicy(userID, target)
	return err
}

// SetRole replaces the staff user's role binding.
func (c *CasbinEnforcer) SetRole(userID, roleCode string) error {
	target := "role:" + strings.TrimPrefix(roleCode, "role:")
	if _, err := c.E.RemoveFilteredGroupingPolicy(0, userID); err != nil {
		return err
	}
	_, err := c.E.AddGroupingPolicy(userID, target)
	return err
}

// CapabilityCrossCounty is the Casbin capability probe that answers "may this principal see data
// of every county?" without hard-coding a role name. A principal has it iff the enforcer allows
// GET /api/v1/admin/county-scope (a probe route that only a platform-wide role is granted).
const (
	PlatformScopeProbePath   = "/api/v1/admin/county-scope"
	PlatformScopeProbeMethod = "GET"
)

// CanAnyCounty reports whether the user has the platform-wide data scope capability. It is the
// single source for the former `RoleCode == "platform_admin"` comparisons in
// appctx.ResolveCountyScope and httptransport.CountyQueryGuard (工程规范 §7 禁止硬编码角色白名单).
func (c *CasbinEnforcer) CanAnyCounty(userID string) (bool, error) {
	if c == nil || c.E == nil {
		return false, nil
	}
	return c.E.Enforce(userID, "*", PlatformScopeProbePath, PlatformScopeProbeMethod)
}

// ReloadPolicy re-reads every policy row from the adapter. Call it after a runtime policy write
// (iam role/status change) when autoLoadPolicy is off, or when another replica changed casbin_rule.
func (c *CasbinEnforcer) ReloadPolicy() error {
	if c == nil || c.E == nil {
		return nil
	}
	return c.E.LoadPolicy()
}
