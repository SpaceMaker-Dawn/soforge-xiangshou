package bootstrap

import (
	"strings"
	"testing"
)

// Review M1: the payment encryption and webhook-signing key domains must never be derived from the JWT
// secret. Production refuses to start without explicit injection; dev keeps a JWT-unrelated placeholder so
// local runs still work, but with a domain that cannot be replayed across environments.
func TestPaymentKeyDomains(t *testing.T) {
	jwt := "unit-jwt-secret-that-is-long-enough-32b"
	t.Setenv("GC_JWT_SECRET", jwt)
	t.Setenv("GC_PAYMENT_ENC_KEY", "")
	t.Setenv("GC_PAYMENT_WEBHOOK_SECRET", "")

	prod := &Config{App: AppConfig{Env: "production"}}
	prod.Auth.JWTSecret = jwt
	enc, web, err := prod.PaymentKeyDomains()
	if err == nil {
		t.Fatalf("production must refuse to start when GC_PAYMENT_ENC_KEY / GC_PAYMENT_WEBHOOK_SECRET are absent (got enc=%q webhook=%q)", enc, web)
	}
	if enc != "" || web != "" {
		t.Fatalf("refused production must not hand out derived keys, got %q / %q", enc, web)
	}
	for _, name := range []string{"GC_PAYMENT_ENC_KEY", "GC_PAYMENT_WEBHOOK_SECRET"} {
		if !strings.Contains(err.Error(), name) {
			t.Fatalf("startup error must name the missing variable %s: %v", name, err)
		}
	}
	if strings.Contains(err.Error(), jwt) {
		t.Fatalf("startup error must not echo secret material: %v", err)
	}

	dev := &Config{App: AppConfig{Env: "dev"}}
	dev.Auth.JWTSecret = jwt
	enc, web, err = dev.PaymentKeyDomains()
	if err != nil {
		t.Fatalf("dev may fall back, got %v", err)
	}
	if enc == "" || web == "" {
		t.Fatalf("dev fallback must produce both domains, got %q / %q", enc, web)
	}
	for _, domain := range []string{enc, web} {
		if strings.Contains(domain, jwt) {
			t.Fatalf("payment key domain derived from the JWT secret: %q", domain)
		}
	}
	if enc == web {
		t.Fatal("encryption and webhook signing must not share one dev domain")
	}

	t.Setenv("GC_PAYMENT_ENC_KEY", "injected-enc-domain-32-bytes-long!!")
	t.Setenv("GC_PAYMENT_WEBHOOK_SECRET", "injected-webhook-domain-32-bytes!!")
	for _, env := range []string{"dev", "production"} {
		c := &Config{App: AppConfig{Env: env}}
		c.Auth.JWTSecret = jwt
		enc, web, err := c.PaymentKeyDomains()
		if err != nil {
			t.Fatalf("%s with injected keys: %v", env, err)
		}
		if enc != "injected-enc-domain-32-bytes-long!!" || web != "injected-webhook-domain-32-bytes!!" {
			t.Fatalf("%s must use the injected domains, got %q / %q", env, enc, web)
		}
	}
}
