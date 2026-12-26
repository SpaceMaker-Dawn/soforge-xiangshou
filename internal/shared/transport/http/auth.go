package httptransport

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
)

// Principal is derived only from a verified JWT. Never construct it from headers/body/query.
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

type TokenVerifier interface {
	VerifyAccess(raw string) (Principal, error)
}

// SessionResolver reloads the live account (status, name, role binding, county, must_change_password)
// so that JWT claims can never outlive a disabled account or a role change.
type SessionResolver interface {
	ResolveSession(ctx context.Context, p Principal) (Principal, bool, error)
}

// channelForPath maps a route prefix to the token audience allowed to call it.
func channelForPath(path string) string {
	switch {
	case strings.HasPrefix(path, "/api/v1/admin/"):
		return "admin"
	case strings.HasPrefix(path, "/api/v1/app/"):
		return "app"
	case strings.HasPrefix(path, "/api/v1/mini/"):
		return "mini"
	case strings.HasPrefix(path, "/api/v1/caregiver/"):
		return "caregiver"
	}
	return ""
}

// Auth validates Bearer access tokens, reloads the live principal when a resolver is provided,
// and blocks accounts that must change their initial password.
func Auth(verifier TokenVerifier, resolver SessionResolver) gin.HandlerFunc {
	allowedWhenMustChange := map[string]bool{
		"/api/v1/admin/auth/password/change": true,
		"/api/v1/admin/auth/logout":          true,
		"/api/v1/admin/me":                   true,
	}
	return func(c *gin.Context) {
		raw := bearerToken(c.GetHeader("Authorization"))
		if raw == "" {
			Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
			c.Abort()
			return
		}
		p, err := verifier.VerifyAccess(raw)
		if err != nil {
			Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
			c.Abort()
			return
		}
		if p.ActorType == actor.TypeSystem || p.ActorType == "" {
			Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
			c.Abort()
			return
		}
		if want := channelForPath(c.Request.URL.Path); want != "" && p.Channel != want {
			Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
			c.Abort()
			return
		}
		if resolver != nil {
			live, ok, rerr := resolver.ResolveSession(c.Request.Context(), p)
			if rerr != nil {
				Fail(c, http.StatusInternalServerError, errs.CodeInternal, "服务内部错误", nil)
				c.Abort()
				return
			}
			if !ok {
				Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
				c.Abort()
				return
			}
			p = live
		}
		if p.MustChangePassword && !allowedWhenMustChange[c.FullPath()] {
			Fail(c, http.StatusForbidden, errs.CodePasswordChangeRequired, "首次登录须先修改初始密码", nil)
			c.Abort()
			return
		}
		c.Set(ContextPrincipal, p)
		c.Next()
	}
}

func GetPrincipal(c *gin.Context) (Principal, bool) {
	v, ok := c.Get(ContextPrincipal)
	if !ok {
		return Principal{}, false
	}
	p, ok := v.(Principal)
	return p, ok
}

func bearerToken(h string) string {
	if h == "" {
		return ""
	}
	parts := strings.SplitN(h, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}
