package httptransport

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/appctx"
)

func testEngine(mw ...gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(mw...)
	return e
}

func TestBodyLimitRejectsDeclaredOversize(t *testing.T) {
	e := testEngine(BodyLimit(16))
	e.POST("/x", func(c *gin.Context) { OK(c, gin.H{"ok": true}) })
	req := httptest.NewRequest(http.MethodPost, "/x", bytes.NewReader(bytes.Repeat([]byte("a"), 32)))
	req.ContentLength = 32
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "40000") {
		t.Fatalf("want code 40000, got %s", rec.Body.String())
	}
}

func TestBodyLimitPassesSmallBody(t *testing.T) {
	e := testEngine(BodyLimit(64))
	e.POST("/x", func(c *gin.Context) {
		buf := make([]byte, 8)
		n, _ := c.Request.Body.Read(buf)
		OK(c, gin.H{"n": n})
	})
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("hello"))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"n":5`) {
		t.Fatalf("want 200 with n=5, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestRateLimitFailsOpenWithoutRedis(t *testing.T) {
	e := testEngine(RateLimit(nil, "test"))
	e.GET("/api/v1/ping", func(c *gin.Context) { OK(c, gin.H{"pong": true}) })
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("nil redis should fail open, got %d", rec.Code)
	}
}

func TestIsCredentialPath(t *testing.T) {
	yes := []string{
		"/api/v1/admin/auth/login", "/api/v1/admin/auth/password/change",
		"/api/v1/app/auth/sms/send", "/api/v1/caregiver/auth/refresh",
	}
	no := []string{"/api/v1/app/orders", "/api/v1/admin/caregivers", "/api/v1/caregiver/earnings"}
	for _, p := range yes {
		if !isCredentialPath(p) {
			t.Errorf("%s should be a credential path", p)
		}
	}
	for _, p := range no {
		if isCredentialPath(p) {
			t.Errorf("%s should not be a credential path", p)
		}
	}
}

func TestCountyQueryGuardBlocksForeignCounty(t *testing.T) {
	e := testEngine(func(c *gin.Context) {
		c.Set(ContextPrincipal, Principal{UserID: "u1", ActorType: actor.TypeStaff, RoleCode: "county_manager", CountyID: "c1"})
		c.Next()
	}, CountyQueryGuard())
	e.GET("/api/v1/admin/orders", func(c *gin.Context) { OK(c, gin.H{"ok": true}) })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders?countyId=c2", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign countyId must be 403, got %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders?countyId=c1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("own countyId must pass, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("no countyId must pass, got %d", rec.Code)
	}
}

func TestCountyQueryGuardAllowsPlatformScope(t *testing.T) {
	// The platform-wide data scope is a Casbin capability (appctx.HasPlatformScope), not a
	// hard-coded role name: register the probe the way bootstrap does.
	appctx.SetPlatformScopeCheckersForTest("platform_admin")
	defer appctx.SetPlatformScopeCheckersForTest()
	e := testEngine(func(c *gin.Context) {
		c.Set(ContextPrincipal, Principal{UserID: "u0", ActorType: actor.TypeStaff, RoleCode: "platform_admin"})
		c.Next()
	}, CountyQueryGuard())
	e.GET("/api/v1/admin/orders", func(c *gin.Context) { OK(c, gin.H{"ok": true}) })
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders?countyId=c2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("platform scope may pick a county, got %d", rec.Code)
	}
	// a county-scoped role without the capability is still blocked
	e2 := testEngine(func(c *gin.Context) {
		c.Set(ContextPrincipal, Principal{UserID: "u1", ActorType: actor.TypeStaff, RoleCode: "county_manager", CountyID: "c1"})
		c.Next()
	}, CountyQueryGuard())
	e2.GET("/api/v1/admin/orders", func(c *gin.Context) { OK(c, gin.H{"ok": true}) })
	rec = httptest.NewRecorder()
	e2.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders?countyId=c2", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("county-scoped role must still be 403, got %d", rec.Code)
	}
}
