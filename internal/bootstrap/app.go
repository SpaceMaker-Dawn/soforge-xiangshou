package bootstrap

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	analyticsapp "guard-care/internal/modules/analytics/application"
	analyticsinfra "guard-care/internal/modules/analytics/infrastructure"
	analyticshttp "guard-care/internal/modules/analytics/interfaces"
	auditapp "guard-care/internal/modules/audit/application"
	auditinfra "guard-care/internal/modules/audit/infrastructure"
	audithttp "guard-care/internal/modules/audit/interfaces"
	caregiverapp "guard-care/internal/modules/caregiver/application"
	caregiverinfra "guard-care/internal/modules/caregiver/infrastructure"
	caregiverhttp "guard-care/internal/modules/caregiver/interfaces"
	catalogapp "guard-care/internal/modules/catalog/application"
	cataloginfra "guard-care/internal/modules/catalog/infrastructure"
	cataloghttp "guard-care/internal/modules/catalog/interfaces"
	complianceapp "guard-care/internal/modules/compliance/application"
	complianceinfra "guard-care/internal/modules/compliance/infrastructure"
	compliancehttp "guard-care/internal/modules/compliance/interfaces"
	healthhttp "guard-care/internal/modules/health/interfaces"
	iamapp "guard-care/internal/modules/iam/application"
	iaminfra "guard-care/internal/modules/iam/infrastructure"
	iamhttp "guard-care/internal/modules/iam/interfaces"
	orderapp "guard-care/internal/modules/order/application"
	orderinfra "guard-care/internal/modules/order/infrastructure"
	orderhttp "guard-care/internal/modules/order/interfaces"
	patientapp "guard-care/internal/modules/patient/application"
	patienthttp "guard-care/internal/modules/patient/interfaces"
	patientinfra "guard-care/internal/modules/patient/infrastructure"
	partnerapp "guard-care/internal/modules/partner/application"
	partnerinfra "guard-care/internal/modules/partner/infrastructure"
	partnerhttp "guard-care/internal/modules/partner/interfaces"
	paymentapp "guard-care/internal/modules/payment/application"
	paymentinfra "guard-care/internal/modules/payment/infrastructure"
	paymenthttp "guard-care/internal/modules/payment/interfaces"
	platformapp "guard-care/internal/modules/platform/application"
	platforminfra "guard-care/internal/modules/platform/infrastructure"
	platformhttp "guard-care/internal/modules/platform/interfaces"
	settlementapp "guard-care/internal/modules/settlement/application"
	settlementinfra "guard-care/internal/modules/settlement/infrastructure"
	settlementhttp "guard-care/internal/modules/settlement/interfaces"
	"guard-care/internal/shared/authz"
	"guard-care/internal/shared/integration/rustfs"
	appctx "guard-care/internal/shared/kernel/appctx"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type App struct {
	Cfg    *Config
	DB     *gorm.DB
	SQLDB  *sql.DB
	RDB    *redis.Client
	Engine *gin.Engine
}

// iamAuditAdapter converts IAM audit entries into the audit module's entry type.
type iamAuditAdapter struct {
	svc *auditapp.Service
}

func (a *iamAuditAdapter) Record(ctx context.Context, e iamapp.AuditEntry) error {
	return a.svc.Record(ctx, auditapp.Entry{
		Actor: e.Actor, Action: e.Action, Resource: e.Resource, ResourceID: e.ResourceID,
		CountyID: e.CountyID, RequestID: e.RequestID, IP: e.IP, Detail: e.Detail,
	})
}

func NewApp(cfg *Config) (*App, error) {
	db, sqlDB, err := OpenDatabase(cfg)
	if err != nil {
		return nil, err
	}
	rdb, err := OpenRedis(cfg)
	if err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	app, err := BuildApp(cfg, db, sqlDB, rdb)
	if err != nil {
		_ = sqlDB.Close()
		_ = rdb.Close()
		return nil, err
	}
	EnsureRustFSBucket(cfg)
	return app, nil
}

func BuildApp(cfg *Config, db *gorm.DB, sqlDB *sql.DB, rdb *redis.Client) (*App, error) {
	enforcer, err := authz.New(db, cfg.Casbin.ModelPath, cfg.Casbin.PolicyPath, cfg.Casbin.TableName, cfg.ConfigDir, cfg.Casbin.AutoLoadPolicy)
	if err != nil {
		return nil, err
	}
	// Platform-wide data scope is a Casbin capability (GET /api/v1/admin/county-scope), not a
	// hard-coded role name: appctx.ResolveCountyScope / CountyQueryGuard consult this probe.
	appctx.SetPlatformScopeChecker(func(p appctx.Principal) (bool, error) {
		return enforcer.CanAnyCounty(p.UserID)
	})
	security := iaminfra.NewSecurity(
		cfg.Auth.JWTSecret, cfg.Auth.MFAEncKey, cfg.Auth.Issuer,
		cfg.AccessTTL(), cfg.RefreshTTL(),
	)

	staffRepo := iaminfra.NewStaffRepo(db)
	refreshRepo := iaminfra.NewRefreshTokenRepo(db)
	loginLogRepo := iaminfra.NewLoginLogRepo(db)
	auditRepo := auditinfra.NewAuditRepo(db)
	auditSvc := auditapp.NewService(auditRepo)
	iamAudit := &iamAuditAdapter{svc: auditSvc}

	orderRepo := orderinfra.NewRepo(db)
	settlementRepo := settlementinfra.NewRepo(db)
	// The fee rate lives in platform_fee_settings, so the repo is both the settlement Repo and the
	// FeeStore (one read port). orderRepo is passed only as the shared idempotency store: it is the
	// existing writer of idempotency_keys, and reusing it keeps a second copy of that SQL out of the
	// tree. cfg.Settlement.* is now the seed/fallback, not the authority (2026-12-26 裁决).
	settlementSvc := settlementapp.NewService(
		settlementRepo, &settlementAuditAdapter{svc: auditSvc}, settlementRepo, orderRepo,
		cfg.Settlement.PlatformFeeBps, cfg.Settlement.HoldDays,
	)
	settlementOrder := &settlementOrderAdapter{svc: settlementSvc}
	settlementHandler := settlementhttp.NewHandler(settlementSvc)

	captchaSvc := iaminfra.NewCaptchaService(rdb, cfg.App.Env)
	smsSvc := iaminfra.NewSMSService(rdb, cfg.App.Env)
	guardStore := iaminfra.NewAuthGuardStore(rdb, cfg.App.Env)

	authSvc := iamapp.NewAuthService(
		staffRepo, refreshRepo, loginLogRepo, security, security, security, enforcer,
		captchaSvc, smsSvc, guardStore, iamAudit, cfg.Auth.Issuer, cfg.RefreshTTL(), cfg.App.Env,
	)
	accountSvc := iamapp.NewAccountService(staffRepo, enforcer, security, security, iamAudit)
	accountSvc.SetRefreshTokens(refreshRepo)
	iamHandler := iamhttp.NewHandler(authSvc, accountSvc)
	customerRepo := iaminfra.NewCustomerUserRepo(db)
	customerAuthSvc := iamapp.NewCustomerAuthService(
		customerRepo, refreshRepo, loginLogRepo, security, security, security, enforcer, smsSvc, cfg.RefreshTTL(),
	)
	customerHandler := iamhttp.NewCustomerHandler(customerAuthSvc)
	caregiverAccountRepo := iaminfra.NewCaregiverAccountRepo(db)
	caregiverAuthSvc := iamapp.NewCaregiverAuthService(
		caregiverAccountRepo, refreshRepo, loginLogRepo, security, security, security, enforcer, smsSvc, cfg.RefreshTTL(),
	)
	caregiverAuthHandler := iamhttp.NewCaregiverHandler(caregiverAuthSvc)
	auditHandler := audithttp.NewHandler(auditSvc)

	analyticsRepo := analyticsinfra.NewRepo(db)
	analyticsSvc := analyticsapp.NewService(analyticsRepo)
	analyticsHandler := analyticshttp.NewHandler(analyticsSvc)

	eligibilitySvc := caregiverapp.NewEligibilityService(caregiverinfra.NewEligibilityRepo(db))
	orderTx := orderinfra.NewTxManager(db)
	orderQuerySvc := orderapp.NewQueryService(orderRepo)
	orderDispatchSvc := orderapp.NewDispatchService(
		orderQuerySvc, orderRepo, orderTx,
		&caregiverCheckerAdapter{svc: eligibilitySvc}, &orderAuditAdapter{svc: auditSvc},
	)
	orderIncidentSvc := orderapp.NewIncidentService(orderQuerySvc, orderRepo, &orderAuditAdapter{svc: auditSvc})
	orderIncidentSvc.SetFreezer(settlementOrder)
	orderDispatchSvc.SetCompletionHook(settlementOrder)
	adminIncidentSvc := orderapp.NewAdminIncidentService(&adminIncidentRepoAdapter{repo: orderRepo}, &orderAuditAdapter{svc: auditSvc}, settlementOrder)
	orderHandler := orderhttp.NewHandler(orderQuerySvc, orderDispatchSvc, orderIncidentSvc)
	orderHandler.SetAdminIncident(adminIncidentSvc)
	caregiverHandler := caregiverhttp.NewHandler(eligibilitySvc)
	caregiverHandler.SetSelfProfile(caregiverinfra.NewEligibilityRepo(db), security)

	// 文件域（PRE-5）：RustFS 预签名 + files 登记表。对象存储不可用时不阻断进程启动，
	// 只让 presign/complete 回 50000（FileService 内 store==nil 分支），其余端点照常工作。
	var store platformapp.ObjectStorage
	rustfsClient, err := rustfs.New(rustfs.Config{
		Endpoint: cfg.RustFS.Endpoint, AccessKey: cfg.RustFS.AccessKey, SecretKey: cfg.RustFS.SecretKey,
		Bucket: cfg.RustFS.Bucket, Region: cfg.RustFS.Region, UseSSL: cfg.RustFS.UseSSL,
	})
	if err == nil {
		store = rustfsClient
	} else if cfg.RustFS.Endpoint != "" {
		log.Printf("rustfs client unavailable, file endpoints will answer 50000: %v", err)
	}
	fileSvc := platformapp.NewFileService(platforminfra.NewFileRepo(db), store, platformapp.Limits{
		MaxImageBytes: cfg.Storage.MaxImageBytes,
		// presignPutTTL is a duration string in yaml; parseDur is the package's single parse point
		// (config.go itself is not this slice's write face).
		PresignTTL: parseDur(cfg.Storage.PresignPutTTL, 5*time.Minute),
	})
	fileHandler := platformhttp.NewFileHandler(fileSvc)

	credentialSvc := caregiverapp.NewCredentialService(
		caregiverinfra.NewCredentialRepo(db), &credentialFileAdapter{svc: fileSvc})
	credentialHandler := caregiverhttp.NewCredentialHandler(credentialSvc)

	// 医院主数据（PRE-16）：hospitals 是签到围栏中心点的唯一来源（order repo FenceCentre），
	// 此前只能手工改库；审计复用后台既有 audit 通道，经 partnerAuditAdapter 转换。
	hospitalSvc := partnerapp.NewHospitalService(
		partnerinfra.NewHospitalRepo(db), &partnerAuditAdapter{svc: auditSvc})
	partnerHandler := partnerhttp.NewHandler(hospitalSvc)

	// 陪护员后台（PRE-20）：档案详情 + 证照补录 + 资质人审。人审身份取会话主体，
	// 手机号/证件编号只以掩码出接口，故直接复用 iam Security 作加解密端口（同 order 模块的 PhoneDecryptor）。
	adminCaregiverSvc := caregiverapp.NewAdminCaregiverService(
		caregiverinfra.NewAdminCaregiverRepo(db), &caregiverAuditAdapter{svc: auditSvc}, security)
	adminCaregiverHandler := caregiverhttp.NewAdminCredentialHandler(adminCaregiverSvc)
	caregiverAccountProvisioner := iamapp.NewCaregiverAccountProvisioner(iaminfra.NewCaregiverAccountAdminRepo(db))
	caregiverAdminSvc := caregiverapp.NewCaregiverAdminService(
		caregiverinfra.NewCaregiverAdminRepo(db), &caregiverAuditAdapter{svc: auditSvc}, security,
		&caregiverAccountAdapter{svc: caregiverAccountProvisioner})
	caregiverAdminHandler := caregiverhttp.NewCaregiverAdminHandler(
		caregiverAdminSvc, caregiverapp.NewExpiringService(caregiverinfra.NewExpiringRepo(db)))

	// 被服务人档案（§2.3.1）：四层示范模块 patient（domain 规则 / application / infrastructure / interfaces）。
	patientSvc := patientapp.NewService(
		patientinfra.NewRepo(db),
		&patientAuditAdapter{svc: auditSvc},
		&patientDataAccessAdapter{repo: &patientDataAccessRepo{DB: db}},
		&patientSmsAdapter{svc: smsSvc},
		&patientCipherAdapter{cipher: patientCipherFromEnv()},
		&hospitalCheckerAdapter{repo: partnerinfra.NewHospitalRepo(db)},
	)
	patientHandler := patienthttp.NewHandler(patientSvc)

	partnerSvc := partnerapp.NewPartnerService(
		partnerinfra.NewPartnerRepo(db), &partnerAuditAdapter{svc: auditSvc}, security)
	partnerAdminHandler := partnerhttp.NewPartnerHandler(partnerSvc)

	complianceSvc := complianceapp.NewService(complianceinfra.NewRepo(db), &complianceAuditAdapter{svc: auditSvc})
	complianceHandler := compliancehttp.NewHandler(complianceSvc)
	complianceCustomerHandler := compliancehttp.NewCustomerHandler(complianceapp.NewCustomerComplianceService(
		complianceinfra.NewRepo(db), cfg.Compliance.ConsentVersion, cfg.Compliance.ContractVersion, cfg.Compliance.AuthorizationVersion))

	priceBookSvc := catalogapp.NewPriceBookService(cataloginfra.NewRepo(db), &catalogAuditAdapter{svc: auditSvc})
	priceBookHandler := cataloghttp.NewPriceBookHandler(priceBookSvc)

	// Review M1: no JWT-derived payment key domains. Outside dev a missing GC_PAYMENT_* is a startup
	// failure; dev falls back to the JWT-unrelated dev placeholder domain with a logged warning.
	payEncKey, payWebhookKey, payKeyErr := cfg.PaymentKeyDomains()
	if payKeyErr != nil {
		return nil, payKeyErr
	}
	// 幂等存储复用订单模块的 idempotency_keys 仓储（AGENTS.md §4「不造第二套」）：同一个 Service
	// 实例上的 SaveChannel / CreateAppPayment / Refund / RunRecon 四个写端点靠它做「预留→执行→重放」。
	paymentSvc := paymentapp.NewService(
		paymentinfra.NewRepo(db), &paymentAuditAdapter{svc: auditSvc},
		&paymentSettlementAdapter{svc: settlementSvc}, orderRepo, payEncKey, payWebhookKey,
	)
	paymentAdminHandler := paymenthttp.NewAdminHandler(paymentSvc)
	paymentAppHandler := paymenthttp.NewAppHandler(paymentSvc)
	paymentWebhookHandler := paymenthttp.NewWebhookHandler(paymentSvc)

	// PRE-28（2026-12-26 裁决）：接单端收益改读结算账本——同一个 settlementapp.Service 的
	// caregiver 作用域读，与后台应得列表共用同一条投影。接单侧不再拿费率、不再按 bps 现算，
	// 「展示＝计提」由读取同一张表的同一份 SQL 构造保证（docs/接口覆盖与补全计划.md PRE-28）。
	orderEarningSvc := orderapp.NewCaregiverEarningService(&caregiverEarningLedgerAdapter{svc: settlementSvc})
	orderEarningHandler := orderhttp.NewCaregiverEarningHandler(orderEarningSvc)

	catalogRepo := cataloginfra.NewRepo(db)
	metaSvc := catalogapp.NewMetaService(
		catalogRepo, cfg.App.DisplayName, cfg.Web.Website.ContactPhone,
		cfg.Compliance.ConsentVersion, cfg.Compliance.ContractVersion, 300,
	)
	metaHandler := cataloghttp.NewMetaHandler(metaSvc)
	catalogAppHandler := cataloghttp.NewAppHandler(catalogapp.NewCatalogService(catalogRepo), metaSvc)
	quoteSvc := catalogapp.NewQuoteService(catalogRepo)
	quoteHandler := cataloghttp.NewQuoteHandler(quoteSvc)
	orderCustomerSvc := orderapp.NewCustomerServiceWithAuthorization(
		orderRepo, orderTx, &priceProviderAdapter{svc: catalogRepo}, security,
		cfg.Compliance.ConsentVersion, cfg.Compliance.ContractVersion, cfg.Compliance.AuthorizationVersion,
	)
	orderCustomerSvc.SetCompletionHook(settlementOrder)
	orderCustomerHandler := orderhttp.NewCustomerHandler(orderCustomerSvc)
	orderCaregiverSvc := orderapp.NewCaregiverService(orderRepo, orderTx, &caregiverCheckerAdapter{svc: eligibilitySvc}, security)
	orderCaregiverFulfilSvc := orderapp.NewCaregiverFulfillment(
		orderCaregiverSvc, orderRepo, orderRepo, orderRepo, orderTx, orderIncidentSvc, &orderAuditAdapter{svc: auditSvc},
	)
	orderCaregiverHandler := orderhttp.NewCaregiverHandler(orderCaregiverSvc, orderCaregiverFulfilSvc)
	healthHandler := &healthhttp.Handler{
		DB: db, RDB: rdb,
		RustFS: healthhttp.RustFSConfig{
			Endpoint: cfg.RustFS.Endpoint, AccessKey: cfg.RustFS.AccessKey, SecretKey: cfg.RustFS.SecretKey,
			Bucket: cfg.RustFS.Bucket, Region: cfg.RustFS.Region, UseSSL: cfg.RustFS.UseSSL,
		},
	}

	session := &sessionResolver{staff: staffRepo, customers: customerRepo, caregivers: caregiverAccountRepo, roles: enforcer}
	return buildEngine(cfg, db, sqlDB, rdb, enforcer, security, session, iamHandler, customerHandler, caregiverAuthHandler,
		auditHandler, analyticsHandler, orderHandler, caregiverHandler, healthHandler, metaHandler, quoteHandler,
		orderCustomerHandler, orderCaregiverHandler, fileHandler, credentialHandler, orderEarningHandler,
		partnerHandler, adminCaregiverHandler, caregiverAdminHandler, partnerAdminHandler, complianceHandler,
		priceBookHandler, settlementHandler, paymentAdminHandler, paymentAppHandler, paymentWebhookHandler, patientHandler, catalogAppHandler, complianceCustomerHandler)
}

func buildEngine(
	cfg *Config, db *gorm.DB, sqlDB *sql.DB, rdb *redis.Client,
	enforcer *authz.CasbinEnforcer, security *iaminfra.Security, session httptransport.SessionResolver,
	iamHandler *iamhttp.Handler, customerHandler *iamhttp.CustomerHandler, caregiverAuthHandler *iamhttp.CaregiverHandler,
	auditHandler *audithttp.Handler,
	analyticsHandler *analyticshttp.Handler, orderHandler *orderhttp.Handler,
	caregiverHandler *caregiverhttp.Handler, healthHandler *healthhttp.Handler,
	metaHandler *cataloghttp.MetaHandler,
	quoteHandler *cataloghttp.QuoteHandler, orderCustomerHandler *orderhttp.CustomerHandler,
	orderCaregiverHandler *orderhttp.CaregiverHandler, fileHandler *platformhttp.FileHandler,
	credentialHandler *caregiverhttp.CredentialHandler, orderEarningHandler *orderhttp.CaregiverEarningHandler,
	partnerHandler *partnerhttp.Handler, adminCaregiverHandler *caregiverhttp.AdminCredentialHandler,
	caregiverAdminHandler *caregiverhttp.CaregiverAdminHandler, partnerAdminHandler *partnerhttp.PartnerHandler,
	complianceHandler *compliancehttp.Handler, priceBookHandler *cataloghttp.PriceBookHandler,
	settlementHandler *settlementhttp.Handler, paymentAdminHandler *paymenthttp.AdminHandler,
	paymentAppHandler *paymenthttp.AppHandler, paymentWebhookHandler *paymenthttp.WebhookHandler,
	patientHandler *patienthttp.Handler, catalogAppHandler *cataloghttp.AppHandler,
	complianceCustomerHandler *compliancehttp.CustomerHandler,
) (*App, error) {
	if cfg.IsDev() {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}
	engine := gin.New()
	// 不信任任何 X-Forwarded-For / X-Real-IP：审计与登录日志的 IP 取 TCP 对端地址，避免客户端伪造。
	// 部署在反向代理后时需在此按代理网段显式 SetTrustedProxies，而不是放开全部。
	_ = engine.SetTrustedProxies(nil)
	engine.Use(
		httptransport.RequestID(),
		httptransport.Recovery(),
		httptransport.CORS(cfg.Web.AllowedOrigins),
		httptransport.BodyLimit(httptransport.DefaultBodyLimitBytes),
		httptransport.RateLimit(rdb, cfg.App.Env),
	)
	engine.NoRoute(func(c *gin.Context) {
		httptransport.Fail(c, http.StatusNotFound, errs.CodeNotFound, "资源不存在", nil)
	})

	healthHandler.Register(engine)

	v1 := engine.Group("/api/v1")
	metaHandler.RegisterPublic(v1)
	iamHandler.RegisterPublic(v1.Group("/admin/auth"))
	customerHandler.RegisterPublic(v1.Group("/app/auth"))
	caregiverAuthHandler.RegisterPublic(v1.Group("/caregiver/auth"))
	paymentWebhookHandler.RegisterPublic(v1.Group("/webhooks"))

	app := v1.Group("/app")
	app.Use(httptransport.Auth(security, session), httptransport.Casbin(enforcer))
	customerHandler.RegisterProtected(app)
	quoteHandler.RegisterProtected(app)
	orderCustomerHandler.RegisterProtected(app)
	paymentAppHandler.RegisterProtected(app)
	patientHandler.RegisterProtected(app)
	catalogAppHandler.RegisterProtected(app)
	complianceCustomerHandler.RegisterProtected(app)

	// 接单端：Auth(aud=caregiver) → Casbin(role:caregiver)。数据隔离在 SQL 内按 caregivers.id 完成，
	// 不挂 DataScope（该中间件只服务后台县区维度，对非 STAFF 一律 403）。
	caregiver := v1.Group("/caregiver")
	caregiver.Use(httptransport.Auth(security, session), httptransport.Casbin(enforcer))
	caregiverAuthHandler.RegisterProtected(caregiver)
	// /api/v1/mini/*：小程序契约（§2.2–§2.5）与 /app/* 同口径，挂载同一组 handler 别名（会话沿用
	// 客户渠道访问令牌，Casbin role:customer 已含 /api/v1/mini/*）。
	mini := v1.Group("/mini")
	mini.Use(httptransport.Auth(security, session), httptransport.Casbin(enforcer))
	catalogAppHandler.RegisterProtectedSameAsApp(mini)
	quoteHandler.RegisterMiniAlias(mini)
	orderCustomerHandler.RegisterMiniAlias(mini)
	paymentAppHandler.RegisterMiniAlias(mini)
	patientHandler.RegisterMiniAlias(mini)
	complianceCustomerHandler.RegisterMiniAlias(mini)

	caregiverHandler.RegisterCaregiverSelf(caregiver)
	orderCaregiverHandler.RegisterProtected(caregiver)
	orderCaregiverHandler.RegisterFulfillment(caregiver)
	fileHandler.RegisterCaregiver(caregiver)
	credentialHandler.RegisterCaregiverSelf(caregiver)
	orderEarningHandler.RegisterProtected(caregiver)

	admin := v1.Group("/admin")
	admin.Use(httptransport.Auth(security, session), httptransport.Casbin(enforcer), httptransport.CountyQueryGuard())
	iamHandler.RegisterProtected(admin)
	auditHandler.RegisterProtected(admin)
	analyticsHandler.RegisterProtected(admin)
	orderHandler.RegisterProtected(admin)
	caregiverHandler.RegisterProtected(admin)
	adminCaregiverHandler.RegisterProtected(admin)
	caregiverAdminHandler.RegisterProtected(admin)
	partnerHandler.RegisterProtected(admin)
	partnerAdminHandler.RegisterProtected(admin)
	complianceHandler.RegisterProtected(admin)
	priceBookHandler.RegisterProtected(admin)
	settlementHandler.RegisterProtected(admin)
	paymentAdminHandler.RegisterProtected(admin)

	return &App{Cfg: cfg, DB: db, SQLDB: sqlDB, RDB: rdb, Engine: engine}, nil
}

// NewBootstrapService wires the IAM bootstrap use case directly (used by cmd/bootstrap).
func NewBootstrapService(cfg *Config, db *gorm.DB) (*iamapp.BootstrapService, error) {
	enforcer, err := authz.New(db, cfg.Casbin.ModelPath, cfg.Casbin.PolicyPath, cfg.Casbin.TableName, cfg.ConfigDir, cfg.Casbin.AutoLoadPolicy)
	if err != nil {
		return nil, err
	}
	security := iaminfra.NewSecurity(cfg.Auth.JWTSecret, cfg.Auth.MFAEncKey, cfg.Auth.Issuer, cfg.AccessTTL(), cfg.RefreshTTL())
	staffRepo := iaminfra.NewStaffRepo(db)
	systemsRepo := iaminfra.NewSystemActorRepo(db)
	auditSvc := auditapp.NewService(auditinfra.NewAuditRepo(db))
	return iamapp.NewBootstrapService(staffRepo, systemsRepo, enforcer, security, security, &iamAuditAdapter{svc: auditSvc}), nil
}

// NewSettlementFeeService wires the settlement service for cmd/bootstrap only: the repo plays both
// the ledger Repo and the platform_fee_settings FeeStore (one read port), while the audit and
// idempotency collaborators stay nil because seeding writes neither.
func NewSettlementFeeService(cfg *Config, db *gorm.DB) *settlementapp.Service {
	repo := settlementinfra.NewRepo(db)
	return settlementapp.NewService(repo, nil, repo, nil, cfg.Settlement.PlatformFeeBps, cfg.Settlement.HoldDays)
}

func (a *App) Run() error {
	srv := &http.Server{
		Addr:              a.Cfg.Server.HTTPAddr,
		Handler:           a.Engine,
		ReadTimeout:       a.Cfg.ReadTimeout(),
		ReadHeaderTimeout: httptransport.ReadHeaderTimeout,
		WriteTimeout:      a.Cfg.WriteTimeout(),
		MaxHeaderBytes:    1 << 20,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Printf("guard-care api listening on %s (env=%s)", a.Cfg.Server.HTTPAddr, a.Cfg.App.Env)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errCh:
		return err
	case <-sigCh:
	}
	ctx, cancel := context.WithTimeout(context.Background(), a.Cfg.ShutdownTimeout())
	defer cancel()
	_ = srv.Shutdown(ctx)
	if a.RDB != nil {
		_ = a.RDB.Close()
	}
	if a.SQLDB != nil {
		_ = a.SQLDB.Close()
	}
	return nil
}
