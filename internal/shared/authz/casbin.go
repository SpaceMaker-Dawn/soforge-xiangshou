package authz

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/casbin/casbin/v2"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"gorm.io/gorm"
)

type CasbinEnforcer struct {
	E *casbin.SyncedEnforcer
}

// New builds the enforcer backed by casbin_rule (gorm-adapter) and seeds the role policies from policy.csv.
func New(db *gorm.DB, modelRel, policyRel, table, configDir string) (*CasbinEnforcer, error) {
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
	return &CasbinEnforcer{E: e}, nil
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
