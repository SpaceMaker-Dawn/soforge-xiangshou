package httptransport

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"guard-care/internal/shared/kernel/errs"
)

type Authorizer interface {
	Enforce(sub, dom, obj, act string) (bool, error)
}

// Casbin enforces the route-level policy. Object ownership/county scope is still checked in application.
func Casbin(authz Authorizer) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := GetPrincipal(c)
		if !ok {
			Fail(c, http.StatusUnauthorized, errs.CodeUnauthorized, "未登录或登录已失效", nil)
			c.Abort()
			return
		}
		dom := p.CountyID
		if dom == "" || p.RoleCode == "platform_admin" {
			dom = "*"
		}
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
