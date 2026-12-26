package domain

import "strings"

// Casbin role codes for management identities (STAFF).
const (
	RolePlatformAdmin   = "platform_admin"   // 超管
	RoleCountyManager   = "county_manager"   // 经理
	RoleDispatcher      = "dispatcher"       // 运营
	RoleFinance         = "finance"          // 财务
	RoleCustomerService = "customer_service" // 客服
	RoleOpsRead         = "ops_read"         // 只读底座（不单列为登录身份）
)

var roleLabels = map[string]string{
	RolePlatformAdmin:   "超管",
	RoleCountyManager:   "经理",
	RoleDispatcher:      "运营",
	RoleFinance:         "财务",
	RoleCustomerService: "客服",
	RoleOpsRead:         "只读底座",
}

// AssignableRoles lists roles that can be bound to a staff account (ops_read is a base role, not an identity).
var AssignableRoles = []string{
	RolePlatformAdmin,
	RoleCountyManager,
	RoleDispatcher,
	RoleFinance,
	RoleCustomerService,
}

func RoleLabel(code string) string {
	if label, ok := roleLabels[strings.TrimPrefix(code, "role:")]; ok {
		return label
	}
	return code
}

func NormalizeRole(code string) string {
	return strings.TrimPrefix(strings.TrimSpace(code), "role:")
}

func IsAssignableRole(code string) bool {
	c := NormalizeRole(code)
	for _, r := range AssignableRoles {
		if r == c {
			return true
		}
	}
	return false
}

// RoleRequiresCounty reports whether a role must be bound to a specific county.
func RoleRequiresCounty(code string) bool {
	return NormalizeRole(code) != RolePlatformAdmin
}
