package httptransport

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"guard-care/internal/shared/kernel/errs"
)

type Authorizer interface {
	Enforce(sub, dom, obj, act string) (bool, error)
}

// Casbin enforces the route-level policy (role × route × method, 方案 A): `dom` is always the
// platform wildcard "*" — county data isolation is an application-layer DataScope (orders are
// traced by order id, 数据库设计 §3.9.8), NOT a Casbin domain dimension. Passing the principal's
// county here would make the matcher `p.dom == "*"` trivially true while suggesting a false
// capability; the model keeps the 4-tuple so a future domain dimension stays possible, but no
// role's policy rows are county-scoped.
func Casbin(authz Authorizer) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := GetPrincipal(c)
		if !ok {
			Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
			c.Abort()
			return
		}
		const dom = "*"
		obj := c.FullPath()
		if obj == "" {
			obj = c.Request.URL.Path
		}
		allowed, err := authz.Enforce(p.UserID, dom, obj, c.Request.Method)
		if err != nil || !allowed {
			Fail(c, http.StatusForbidden, errs.CodeForbidden, "无权限或超出数据范围", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}
