package application

import (
	"os"
	"testing"

	"guard-care/internal/shared/kernel/appctx"
)

// TestMain installs the application-test platform-scope probe: with no Casbin enforcer in a unit
// test, the platform-wide data scope belongs to role code platform_admin (production wiring uses
// the Enforce-backed probe appctx.SetPlatformScopeChecker in bootstrap).
func TestMain(m *testing.M) {
	appctx.SetPlatformScopeCheckersForTest("platform_admin")
	os.Exit(m.Run())
}
