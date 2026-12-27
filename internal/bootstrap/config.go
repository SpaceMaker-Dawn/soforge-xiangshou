package bootstrap

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type AppConfig struct {
	Name        string `yaml:"name"`
	DisplayName string `yaml:"displayName"`
	Env         string `yaml:"env"`
}

// ComplianceConfig holds the active consent/contract document versions exposed by /meta/config.
type ComplianceConfig struct {
	ConsentVersion  string `yaml:"consentVersion"`
	ContractVersion string `yaml:"contractVersion"`
	// AuthorizationVersion is the per-order proxy authorization letter version (数据库设计 §3.9.6).
	// Unset keeps the default below; the order create endpoint requires a matching version.
	AuthorizationVersion string `yaml:"authorizationVersion"`
}

type ServerConfig struct {
	HTTPAddr        string `yaml:"httpAddr"`
	ReadTimeout     string `yaml:"readTimeout"`
	WriteTimeout    string `yaml:"writeTimeout"`
	ShutdownTimeout string `yaml:"shutdownTimeout"`
}

type DatabaseConfig struct {
	DSN             string `yaml:"dsn"`
	MaxOpenConns    int    `yaml:"maxOpenConns"`
	MaxIdleConns    int    `yaml:"maxIdleConns"`
	ConnMaxLifetime string `yaml:"connMaxLifetime"`
	SlowThreshold   string `yaml:"slowThreshold"`
}

type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

type RustFSConfig struct {
	Endpoint  string `yaml:"endpoint"`
	AccessKey string `yaml:"accessKey"`
	SecretKey string `yaml:"secretKey"`
	Bucket    string `yaml:"bucket"`
	Region    string `yaml:"region"`
	UseSSL    bool   `yaml:"useSSL"`
}

type AuthConfig struct {
	Issuer     string `yaml:"issuer"`
	AccessTTL  string `yaml:"accessTTL"`
	RefreshTTL string `yaml:"refreshTTL"`
	JWTSecret  string `yaml:"jwtSecret"` // dev 允许 config.local.yaml 覆盖；环境变量 GC_JWT_SECRET 优先
	MFAEncKey  string `yaml:"-"`
}

// SMTPConfig 邮件发送配置（邮箱验证码 / 找回密码 / 通知等）。password 不写进入库 yaml：
// 非 dev 环境仅认 GC_SMTP_PASSWORD；dev 环境允许 config.local.yaml 本地覆盖，环境变量始终最高优先。
type SMTPConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	From     string `yaml:"from"`
}

type CasbinConfig struct {
	ModelPath      string `yaml:"modelPath"`
	PolicyPath     string `yaml:"policyPath"`
	TableName      string `yaml:"tableName"`
	AutoLoadPolicy bool   `yaml:"autoLoadPolicy"`
}

type StorageConfig struct {
	PresignPutTTL string `yaml:"presignPutTTL"`
	PresignGetTTL string `yaml:"presignGetTTL"`
	MaxImageBytes int64  `yaml:"maxImageBytes"`
	MaxVideoBytes int64  `yaml:"maxVideoBytes"`
}

type LogConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

type WebSiteConfig struct {
	ContactPhone string `yaml:"contactPhone"`
}

type WebConfig struct {
	AllowedOrigins []string      `yaml:"allowedOrigins"`
	Website        WebSiteConfig `yaml:"website"`
}

// SettlementConfig holds the settlement defaults. Since the 2026-12-26 裁决 the platform rate has
// a single source of truth in the DB (platform_fee_settings, read by settlementapp.Service via its
// FeeStore port); PlatformFeeBps here is only the seed for the first row and the fallback when the
// table is still empty. Editing it no longer changes what an accrual uses once a row exists.
// HoldDays stays config-authoritative: it is a settlement rule, not an ops-tunable rate.
type SettlementConfig struct {
	PlatformFeeBps int `yaml:"platformFeeBps"`
	HoldDays       int `yaml:"holdDays"`
}

type Config struct {
	ConfigDir  string
	App        AppConfig        `yaml:"app"`
	Server     ServerConfig     `yaml:"server"`
	Database   DatabaseConfig   `yaml:"database"`
	Redis      RedisConfig      `yaml:"redis"`
	RustFS     RustFSConfig     `yaml:"rustfs"`
	Auth       AuthConfig       `yaml:"auth"`
	SMTP       SMTPConfig       `yaml:"smtp"`
	Casbin     CasbinConfig     `yaml:"casbin"`
	Storage    StorageConfig    `yaml:"storage"`
	Log        LogConfig        `yaml:"log"`
	Web        WebConfig        `yaml:"web"`
	Compliance ComplianceConfig `yaml:"compliance"`
	Settlement SettlementConfig `yaml:"settlement"`
}

// 支付密钥域（评审 M1）。GC_PAYMENT_ENC_KEY 加密渠道商户密钥、GC_PAYMENT_WEBHOOK_SECRET 验回调签名，
// 两者必须与 JWT/MFA 密钥域分离（docs/工程规范与约定.md 「支付渠道密钥安全口径」）：旧实现在缺变量时用 cfg.Auth.JWTSecret
// 派生，等于一把钥匙同时能签认证令牌、解渠道凭据、伪造回调验签。生产（env != dev）缺任一项即拒启动；
// dev 用与 JWT 无关的固定占位域并显式告警，便于无密钥的本机联调。
func (c *Config) PaymentKeyDomains() (encKey, webhookKey string, err error) {
	encKey = os.Getenv("GC_PAYMENT_ENC_KEY")
	webhookKey = os.Getenv("GC_PAYMENT_WEBHOOK_SECRET")
	var missing []string
	if encKey == "" {
		missing = append(missing, "GC_PAYMENT_ENC_KEY")
	}
	if webhookKey == "" {
		missing = append(missing, "GC_PAYMENT_WEBHOOK_SECRET")
	}
	if len(missing) == 0 {
		return encKey, webhookKey, nil
	}
	if !c.IsDev() {
		return "", "", fmt.Errorf("生产环境必须显式注入支付密钥域 %s：不再从 JWT 密钥派生（见 docs/工程规范与约定.md 「支付渠道密钥安全口径」）", strings.Join(missing, ", "))
	}
	if encKey == "" {
		encKey = DevPaymentEncDomain
	}
	if webhookKey == "" {
		webhookKey = DevPaymentWebhookDomain
	}
	log.Printf("[warn] dev 环境未注入 %s，改用开发占位密钥域（与 GC_JWT_SECRET 无关，禁止用于生产）", strings.Join(missing, ", "))
	return encKey, webhookKey, nil
}

// Dev key domains are public constants, never secrets: they exist so a dev database can never be
// decrypted or a dev webhook signature verified by a production key (and the other way round).
const (
	DevPaymentEncDomain     = "guard-care-dev-payment-enc-key-domain"
	DevPaymentWebhookDomain = "guard-care-dev-payment-webhook-domain"
)

// SMTPConfigured 表示是否具备发信所需的最小配置（host / username / from）。
func (c *Config) SMTPConfigured() bool {
	return c.SMTP.Host != "" && c.SMTP.Username != "" && c.SMTP.From != ""
}

func (c *Config) IsDev() bool {
	return strings.EqualFold(c.App.Env, "dev") || strings.EqualFold(c.App.Env, "development") || c.App.Env == ""
}

func (c *Config) AccessTTL() time.Duration { return parseDur(c.Auth.AccessTTL, 15*time.Minute) }
func (c *Config) RefreshTTL() time.Duration {
	return parseDur(c.Auth.RefreshTTL, 168*time.Hour)
}
func (c *Config) ReadTimeout() time.Duration  { return parseDur(c.Server.ReadTimeout, 10*time.Second) }
func (c *Config) WriteTimeout() time.Duration { return parseDur(c.Server.WriteTimeout, 15*time.Second) }
func (c *Config) ShutdownTimeout() time.Duration {
	return parseDur(c.Server.ShutdownTimeout, 10*time.Second)
}

func parseDur(s string, def time.Duration) time.Duration {
	if s == "" {
		return def
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return def
	}
	return d
}

// Load reads config.yaml under GC_CONFIG_DIR (default "config"), merges config.local.yaml when present,
// then applies GC_* environment overrides (highest priority) and validates required values (fail fast).
func Load() (*Config, error) {
	dir := os.Getenv("GC_CONFIG_DIR")
	if dir == "" {
		dir = "config"
	}
	file := os.Getenv("GC_CONFIG_FILE")
	if file == "" {
		file = "config.yaml"
	}
	cfg := &Config{ConfigDir: dir}
	mainPath := filepath.Join(dir, file)
	if err := unmarshalFile(mainPath, cfg); err != nil {
		return nil, fmt.Errorf("load %s: %w", mainPath, err)
	}
	localName := os.Getenv("GC_CONFIG_LOCAL")
	if localName == "" {
		localName = "config.local.yaml"
	}
	localPath := filepath.Join(dir, localName)
	if _, err := os.Stat(localPath); err == nil {
		if err := unmarshalFile(localPath, cfg); err != nil {
			return nil, fmt.Errorf("load %s: %w", localPath, err)
		}
	}
	applyEnv(cfg)
	applyDefaults(cfg)
	if err := validate(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func unmarshalFile(path string, cfg *Config) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return yaml.Unmarshal(b, cfg)
}

func applyEnv(c *Config) {
	if v := os.Getenv("GC_APP_ENV"); v != "" {
		c.App.Env = v
	}
	if v := os.Getenv("GC_HTTP_ADDR"); v != "" {
		c.Server.HTTPAddr = v
	}
	if v := os.Getenv("GC_DATABASE_DSN"); v != "" {
		c.Database.DSN = v
	}
	if v := os.Getenv("GC_REDIS_ADDR"); v != "" {
		c.Redis.Addr = v
	}
	if v := os.Getenv("GC_REDIS_PASSWORD"); v != "" {
		c.Redis.Password = v
	}
	if v := os.Getenv("GC_RUSTFS_ENDPOINT"); v != "" {
		c.RustFS.Endpoint = v
	}
	if v := os.Getenv("GC_RUSTFS_ACCESS_KEY"); v != "" {
		c.RustFS.AccessKey = v
	}
	if v := os.Getenv("GC_RUSTFS_SECRET_KEY"); v != "" {
		c.RustFS.SecretKey = v
	}
	if v := os.Getenv("GC_RUSTFS_BUCKET"); v != "" {
		c.RustFS.Bucket = v
	}
	// GC_JWT_SECRET 最高优先；未设置时仅 dev 环境允许使用 yaml（config.local.yaml）里的本地开发值，
	// 非 dev 环境清空以强制走环境变量注入。
	if v := os.Getenv("GC_JWT_SECRET"); v != "" {
		c.Auth.JWTSecret = v
	} else if !c.IsDev() {
		c.Auth.JWTSecret = ""
	}
	c.Auth.MFAEncKey = os.Getenv("GC_MFA_ENC_KEY")
	if v := os.Getenv("GC_SMTP_HOST"); v != "" {
		c.SMTP.Host = v
	}
	if v := os.Getenv("GC_SMTP_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil && port > 0 && port <= 65535 {
			c.SMTP.Port = port
		}
	}
	if v := os.Getenv("GC_SMTP_USERNAME"); v != "" {
		c.SMTP.Username = v
	}
	if v := os.Getenv("GC_SMTP_PASSWORD"); v != "" {
		c.SMTP.Password = v
	} else if !c.IsDev() {
		c.SMTP.Password = ""
	}
	if v := os.Getenv("GC_SMTP_FROM"); v != "" {
		c.SMTP.From = v
	}
}

func applyDefaults(c *Config) {
	if c.App.Name == "" {
		c.App.Name = "guard-care"
	}
	if c.App.Env == "" {
		c.App.Env = "dev"
	}
	if c.App.DisplayName == "" {
		c.App.DisplayName = "守伴"
	}
	if c.Compliance.ConsentVersion == "" {
		c.Compliance.ConsentVersion = "consent-2026-12"
	}
	if c.Compliance.ContractVersion == "" {
		c.Compliance.ContractVersion = "contract-2026-12"
	}
	if c.Compliance.AuthorizationVersion == "" {
		c.Compliance.AuthorizationVersion = "auth-2026-12"
	}
	// 0 stays illegal *in yaml* (it would be indistinguishable from "unset"), so a 免抽成 policy has to
	// be set from the console after seeding rather than by writing 0 here.
	if c.Settlement.PlatformFeeBps <= 0 || c.Settlement.PlatformFeeBps >= 10000 {
		c.Settlement.PlatformFeeBps = 2000
	}
	if c.Settlement.HoldDays <= 0 {
		c.Settlement.HoldDays = 7
	}
	if c.Server.HTTPAddr == "" {
		c.Server.HTTPAddr = ":8080"
	}
	if c.Auth.Issuer == "" {
		c.Auth.Issuer = "guard-care"
	}
	if c.Auth.AccessTTL == "" {
		c.Auth.AccessTTL = "15m"
	}
	if c.Auth.RefreshTTL == "" {
		c.Auth.RefreshTTL = "168h"
	}
	if c.SMTP.Port == 0 {
		c.SMTP.Port = 465
	}
	if c.Casbin.ModelPath == "" {
		c.Casbin.ModelPath = "casbin/model.conf"
	}
	if c.Casbin.PolicyPath == "" {
		c.Casbin.PolicyPath = "casbin/policy.csv"
	}
	if c.Casbin.TableName == "" {
		c.Casbin.TableName = "casbin_rule"
	}
}

func validate(c *Config) error {
	if c.Database.DSN == "" {
		return errors.New("config: database.dsn is required")
	}
	if len(c.Auth.JWTSecret) < 32 || c.Auth.JWTSecret == "change-me-in-env" {
		return errors.New("config: GC_JWT_SECRET must be set to at least 32 bytes (and not the placeholder)")
	}
	if c.Redis.Addr == "" {
		return errors.New("config: redis.addr is required")
	}
	return nil
}
