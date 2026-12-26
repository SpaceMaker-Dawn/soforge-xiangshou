package httptransport

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"guard-care/internal/shared/kernel/actor"
)

type fakeVerifier struct {
	p   Principal
	err error
}

func (f fakeVerifier) VerifyAccess(string) (Principal, error) { return f.p, f.err }

func TestAuthEnforcesChannelByRoutePrefix(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }
	r.GET("/api/v1/app/me", Auth(fakeVerifier{p: Principal{UserID: "u1", ActorType: actor.TypeCustomer, Channel: "app"}}, nil), ok)
	r.GET("/api/v1/admin/me", Auth(fakeVerifier{p: Principal{UserID: "s1", ActorType: actor.TypeStaff, Channel: "admin"}}, nil), ok)

	do := func(path string, v TokenVerifier) int {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer token")
		// rebuild router with the verifier for this request
		rt := gin.New()
		rt.GET(path, Auth(v, nil), ok)
		rt.ServeHTTP(rr, req)
		return rr.Code
	}
	appP := Principal{UserID: "u1", ActorType: actor.TypeCustomer, Channel: "app"}
	adminP := Principal{UserID: "s1", ActorType: actor.TypeStaff, Channel: "admin"}

	if code := do("/api/v1/app/me", fakeVerifier{p: appP}); code != http.StatusOK {
		t.Fatalf("app token on app route: got %d want 200", code)
	}
	if code := do("/api/v1/admin/me", fakeVerifier{p: adminP}); code != http.StatusOK {
		t.Fatalf("admin token on admin route: got %d want 200", code)
	}
	if code := do("/api/v1/admin/me", fakeVerifier{p: appP}); code != http.StatusUnauthorized {
		t.Fatalf("app token on admin route: got %d want 401", code)
	}
	if code := do("/api/v1/app/me", fakeVerifier{p: adminP}); code != http.StatusUnauthorized {
		t.Fatalf("admin token on app route: got %d want 401", code)
	}
	if code := do("/api/v1/app/me", fakeVerifier{p: Principal{UserID: "sys", ActorType: actor.TypeSystem, Channel: "app"}}); code != http.StatusUnauthorized {
		t.Fatalf("SYSTEM actor token: got %d want 401", code)
	}
	if code := do("/api/v1/app/me", fakeVerifier{err: errors.New("bad")}); code != http.StatusUnauthorized {
		t.Fatalf("invalid token: got %d want 401", code)
	}
}
