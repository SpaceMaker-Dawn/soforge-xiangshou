package application

import "testing"

func TestTemplateValidationHelpers(t *testing.T) {
	if !versionRe.MatchString("v2026-12") || versionRe.MatchString("2026.12") {
		t.Fatalf("version regex mismatch")
	}
	if w := checkBanned("本服务包含陪同就诊与取药，不含治疗建议"); w != "治疗" {
		t.Fatalf("expected banned word 治疗, got %q", w)
	}
	if w := checkBanned("陪同就诊、协助取号取药、记录医嘱"); w != "" {
		t.Fatalf("unexpected banned word %q", w)
	}
	for _, code := range []string{"SERVICE_CONTRACT", "RISK_NOTICE", "PRIVACY_SENSITIVE_CONSENT", "AUTHORIZATION"} {
		if !templateCodes[code] {
			t.Fatalf("template code %s should be allowed", code)
		}
	}
}
