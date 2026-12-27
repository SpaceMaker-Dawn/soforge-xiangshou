// Package appctx holds the transport-free caller context shared by interfaces and application layers.
//
// Principal and ResolveCountyScope used to live in shared/transport/http, which forced 24 application
// files to import the HTTP transport package just to name their caller and apply the county DataScope.
// They now live here (plain Go, no gin/net/http); shared/transport/http keeps type aliases so handler
// code keeps compiling against the same names.
package appctx

import (
	"strings"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
)

// Principal is derived only from a verified JWT and the live session reload. Never construct it from
// headers/body/query on a protected route.
type Principal struct {
	UserID             string
	ActorType          actor.Type
	Name               string
	RoleCode           string
	CountyID           string
	Channel            string
	MustChangePassword bool
	// CaregiverID is caregivers.id linked to a CAREGIVER login account
	// (caregiver_accounts.caregiver_id), filled by the session resolver. It is empty on every
	// other channel. Business services use it as the row-isolation key instead of re-reading
	// the identity tables, so a handler can never trust a client-supplied caregiver id.
	CaregiverID string
}

// IsStaff reports whether the caller is a STAFF identity (admin channel).
func (p Principal) IsStaff() bool { return p.ActorType == actor.TypeStaff }

// DataScopeChecker is the capability probe injected by Casbin (authz.CasbinEnforcer.CanAnyCounty):
// "may this principal see data of every county?" It replaces the former hard-coded
// `p.RoleCode == "platform_admin"` check (工程规范 §7 禁止硬编码角色白名单). Nil defaults to
// "no platform scope" (fail closed) so application unit tests keep compiling without a policy
// store; production wiring injects the Enforce-backed probe at startup.
type DataScopeChecker func(p Principal) (bool, error)

var platformScopeChecker DataScopeChecker

// SetPlatformScopeChecker installs the Casbin capability probe (bootstrap calls it once at startup).
func SetPlatformScopeChecker(checker DataScopeChecker) { platformScopeChecker = checker }

// SetPlatformScopeCheckersForTest is the application-test escape hatch: with no Casbin enforcer,
// a test registers which role codes own the platform-wide scope (production wiring uses the
// Casbin probe SetPlatformScopeChecker instead).
func SetPlatformScopeCheckersForTest(roles ...string) {
	if len(roles) == 0 {
		platformScopeChecker = nil
		return
	}
	set := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		set[r] = struct{}{}
	}
	platformScopeChecker = func(p Principal) (bool, error) {
		_, ok := set[p.RoleCode]
		return ok, nil
	}
}

// HasPlatformScope reports whether the principal holds the platform-wide data scope capability.
func HasPlatformScope(p Principal) bool {
	if p.ActorType != actor.TypeStaff || platformScopeChecker == nil {
		return false
	}
	ok, err := platformScopeChecker(p)
	return err == nil && ok
}

// ResolveCountyScope applies the application-layer DataScope:
// a principal holding the platform-wide capability (Casbin probe `GET /api/v1/admin/county-scope`)
// may optionally narrow to the requested countyId ("" means all counties); every other staff
// identity is pinned to its own countyId and may never read/write another county.
func ResolveCountyScope(p Principal, requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	if p.ActorType != actor.TypeStaff {
		return "", errs.Forbidden(errs.CodeForbidden, "无权限或超出数据范围")
	}
	if HasPlatformScope(p) {
		return requested, nil
	}
	if p.CountyID == "" {
		return "", errs.Forbidden(errs.CodeForbidden, "账号未绑定县区数据范围")
	}
	if requested != "" && requested != p.CountyID {
		return "", errs.Forbidden(errs.CodeForbidden, "无权访问其他县区的数据")
	}
	return p.CountyID, nil
}
