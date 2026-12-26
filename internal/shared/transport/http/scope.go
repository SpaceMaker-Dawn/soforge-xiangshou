package httptransport

import (
	"strings"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
)

// ResolveCountyScope applies the application-layer DataScope:
// platform_admin may optionally narrow to the requested countyId ("" means all counties);
// every other staff identity is pinned to its own countyId and may never read/write another county.
func ResolveCountyScope(p Principal, requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	if p.ActorType != actor.TypeStaff {
		return "", errs.Forbidden(errs.CodeForbidden, "无权限或超出数据范围")
	}
	if p.RoleCode == "platform_admin" {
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
