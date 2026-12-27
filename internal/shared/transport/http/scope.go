package httptransport

import "guard-care/internal/shared/kernel/appctx"

// ResolveCountyScope is kept for handler-side callers; the implementation lives in
// shared/kernel/appctx so application code applies the DataScope without importing the HTTP
// transport package.
func ResolveCountyScope(p Principal, requested string) (string, error) {
	return appctx.ResolveCountyScope(p, requested)
}
