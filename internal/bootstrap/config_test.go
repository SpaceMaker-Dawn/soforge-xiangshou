package bootstrap

import (
	"os"
	"path/filepath"
	"testing"
)

func writeConfigFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestLoadSMTPConfigAndEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	base := `
app:
  name: guard-care
  env: dev
database:
  dsn: "postgres://guard_care:guard_care@localhost:5432/guard_care?sslmode=disable"
redis:
  addr: "localhost:6379"
auth:
  jwtSecret: "local-dev-only-change-me-32-bytes-minimum"
smtp:
  host: "smtp.exmail.qq.com"
  port: 465
  username: "noreply@example.com"
  password: ""
  from: "守伴 <noreply@example.com>"
`
	writeConfigFile(t, dir, "config.yaml", base)
	writeConfigFile(t, dir, "config.local.yaml", "smtp:\n  password: \"local-smtp-pass\"\n")

	t.Setenv("GC_CONFIG_DIR", dir)
	t.Setenv("GC_CONFIG_LOCAL", "config.local.yaml")
	t.Setenv("GC_SMTP_HOST", "")
	t.Setenv("GC_SMTP_PORT", "")
	t.Setenv("GC_SMTP_USERNAME", "")
	t.Setenv("GC_SMTP_PASSWORD", "")
	t.Setenv("GC_SMTP_FROM", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.SMTP.Host != "smtp.exmail.qq.com" || cfg.SMTP.Port != 465 {
		t.Fatalf("unexpected smtp host/port: %+v", cfg.SMTP)
	}
	if cfg.SMTP.Password != "local-smtp-pass" {
		t.Fatalf("dev local override should apply, got %q", cfg.SMTP.Password)
	}
	if !cfg.SMTPConfigured() {
		t.Fatalf("expected SMTPConfigured true")
	}

	// 环境变量最高优先
	t.Setenv("GC_SMTP_HOST", "smtp.env.example.com")
	t.Setenv("GC_SMTP_PORT", "587")
	t.Setenv("GC_SMTP_PASSWORD", "env-smtp-pass")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load with env: %v", err)
	}
	if cfg.SMTP.Host != "smtp.env.example.com" || cfg.SMTP.Port != 587 || cfg.SMTP.Password != "env-smtp-pass" {
		t.Fatalf("env override failed: %+v", cfg.SMTP)
	}

	// 非 dev 环境：未设置 GC_SMTP_PASSWORD 时忽略 yaml 中的密码
	writeConfigFile(t, dir, "config.yaml", `
app:
  env: prod
database:
  dsn: "postgres://guard_care:guard_care@localhost:5432/guard_care?sslmode=disable"
redis:
  addr: "localhost:6379"
auth:
  jwtSecret: "ignored"
smtp:
  host: "smtp.exmail.qq.com"
  username: "noreply@example.com"
  password: "should-not-be-used"
  from: "守伴 <noreply@example.com>"
`)
	t.Setenv("GC_JWT_SECRET", "prod-secret-at-least-32-bytes-long-000000")
	t.Setenv("GC_SMTP_HOST", "")
	t.Setenv("GC_SMTP_PORT", "")
	t.Setenv("GC_SMTP_PASSWORD", "")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load prod: %v", err)
	}
	if cfg.SMTP.Password != "" {
		t.Fatalf("non-dev yaml smtp password must be cleared, got %q", cfg.SMTP.Password)
	}
	if cfg.SMTP.Port != 465 {
		t.Fatalf("default smtp port should be 465, got %d", cfg.SMTP.Port)
	}
}
