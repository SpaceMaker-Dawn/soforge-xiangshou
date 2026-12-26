package domain

import (
	"strings"
	"testing"
	"time"
)

func TestTOTPGenerateAndValidate(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	if len(secret) < 16 {
		t.Fatalf("secret too short: %q", secret)
	}
	at := time.UnixMilli(1766632800000)
	code, err := TOTPCode(secret, at)
	if err != nil {
		t.Fatal(err)
	}
	if len(code) != 6 {
		t.Fatalf("code=%q", code)
	}
	if !ValidateTOTP(secret, code, at) {
		t.Fatal("expected current code valid")
	}
	if !ValidateTOTP(secret, code, at.Add(30*time.Second)) {
		t.Fatal("expected +/-1 window valid")
	}
	if ValidateTOTP(secret, "000000", at) && code != "000000" {
		t.Fatal("wrong code accepted")
	}
	step, ok := MatchTOTPStep(secret, code, at)
	if !ok || step != at.Unix()/30 {
		t.Fatalf("MatchTOTPStep step=%d ok=%v want %d", step, ok, at.Unix()/30)
	}
	// RFC 6238 SHA1 test vector: secret "12345678901234567890" (base32 GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ), T=59 -> 287082
	rfcSecret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	rfcCode, err := TOTPCode(rfcSecret, time.Unix(59, 0))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(rfcCode) != "287082" {
		t.Fatalf("RFC vector code=%s want 287082", rfcCode)
	}
}

func TestOtpauthURI(t *testing.T) {
	uri := OtpauthURI("guard-care", "admin", "ABC")
	if !strings.HasPrefix(uri, "otpauth://totp/") || !strings.Contains(uri, "secret=ABC") {
		t.Fatalf("unexpected uri: %s", uri)
	}
}
