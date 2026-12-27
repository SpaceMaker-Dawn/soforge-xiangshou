package httptransport

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/appctx"
	"guard-care/internal/shared/kernel/errs"
)

const (
	// DefaultBodyLimitBytes caps every request body handled by the API (2 MiB). Webhook bodies keep
	// their own 1 MiB LimitReader inside the handler; nothing documented needs more than this.
	DefaultBodyLimitBytes int64 = 2 << 20
	// ReadHeaderTimeout bounds slow-header clients on the HTTP server.
	ReadHeaderTimeout = 10 * time.Second

	rateWindowSeconds = 60
	// globalLimitPerMinute is the per-IP ceiling for ordinary /api/v1 traffic.
	globalLimitPerMinute = 300
	// authLimitPerMinute is the tighter per-IP ceiling for credential-bearing paths (login, refresh,
	// sms send/verify, forgot password, activate, captcha). Credential paths are the ones an attacker
	// floods or brute-forces, so they get 1/5 of the general budget.
	authLimitPerMinute = 60
)

// BodyLimit rejects bodies whose declared Content-Length exceeds maxBytes and wraps unknown-length
// bodies with http.MaxBytesReader so reading stops at the cap instead of buffering the whole payload.
func BodyLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > maxBytes {
			Fail(c, http.StatusBadRequest, errs.CodeBadRequest, "请求体过大", nil)
			c.Abort()
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}

// RateLimit is a per-IP fixed-window limiter backed by Redis (so limits hold across replicas).
// It fails open when Redis is unavailable: availability beats throttling for a booking platform, and
// the failure is logged loudly. Health probes are never limited.
func RateLimit(rdb *redis.Client, env string) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if c.Request.Method == http.MethodOptions || path == "/healthz" || path == "/readyz" {
			c.Next()
			return
		}
		if rdb == nil {
			c.Next()
			return
		}
		limit := globalLimitPerMinute
		bucket := "all"
		if isCredentialPath(path) {
			limit = authLimitPerMinute
			bucket = "auth"
		}
		ip := c.ClientIP()
		window := time.Now().Unix() / rateWindowSeconds
		key := "gc:" + env + ":rl:" + bucket + ":" + ip + ":" + strconv.FormatInt(window, 10)
		pipe := rdb.TxPipeline()
		incr := pipe.Incr(c.Request.Context(), key)
		pipe.Expire(c.Request.Context(), key, (rateWindowSeconds+10)*time.Second)
		if _, err := pipe.Exec(c.Request.Context()); err != nil {
			log.Printf("[ratelimit] redis unavailable, failing open: %v", err)
			c.Next()
			return
		}
		if incr.Val() > int64(limit) {
			retry := rateWindowSeconds - int(time.Now().Unix()%rateWindowSeconds)
			if retry <= 0 {
				retry = 1
			}
			c.Header("Retry-After", strconv.Itoa(retry))
			Fail(c, http.StatusTooManyRequests, errs.CodeRateLimited, "操作过于频繁，请稍后重试", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}

// isCredentialPath reports whether the path belongs to the tighter auth bucket. Prefix matching keeps
// the bucket stable when new auth endpoints are added under the same groups.
func isCredentialPath(path string) bool {
	for _, seg := range []string{"/auth/", "/admin/auth/", "/app/auth/", "/caregiver/auth/"} {
		if strings.Contains(path, seg) {
			return true
		}
	}
	return false
}

// CountyQueryGuard is defense in depth on top of the application-layer DataScope: a STAFF
// principal without the platform-wide data scope capability may never pass a countyId query
// parameter that differs from its own county. Routes that do not accept countyId are unaffected.
// The capability comes from the Casbin probe (appctx.HasPlatformScope), not a hard-coded role name.
func CountyQueryGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := GetPrincipal(c)
		if !ok || p.ActorType != actor.TypeStaff || appctx.HasPlatformScope(p) {
			c.Next()
			return
		}
		if requested := strings.TrimSpace(c.Query("countyId")); requested != "" && requested != p.CountyID {
			Fail(c, http.StatusForbidden, errs.CodeForbidden, "无权访问其他县区的数据", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}
