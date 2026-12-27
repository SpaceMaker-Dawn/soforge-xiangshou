package application

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	"guard-care/internal/shared/kernel/idem"
	appctx "guard-care/internal/shared/kernel/appctx"
)

type RequestMeta struct {
	IP        string
	RequestID string
}

type AuditEntry struct {
	Actor      actor.Actor
	Action     string
	Resource   string
	ResourceID string
	CountyID   string
	RequestID  string
	IP         string
	Detail     map[string]any
}

type AuditRecorder interface {
	Record(ctx context.Context, entry AuditEntry) error
}

type SettlementRecorder interface {
	RecordPayment(ctx context.Context, orderID, paymentOrderID string, totalCents, serviceCents int64) error
	RecordRefund(ctx context.Context, orderID, refundID string, refundCents, orderTotalCents, serviceCents int64) error
}

type ChannelRecord struct {
	ID                string
	Channel           string
	Env               string
	Enabled           bool
	MerchantID        string
	AppID             string
	TradeTypes        []string
	CertSerialNo      string
	SecretsEnc        map[string]string
	NotifyURL         string
	LastValidatedAt   int64
	LastValidateOk    bool
	SandboxVerifiedAt int64
	Version           int
	UpdatedBy         string
	UpdatedByName     string
	UpdatedAt         int64
}

type ChannelView struct {
	Channel           string   `json:"channel"`
	Env               string   `json:"env"`
	Enabled           bool     `json:"enabled"`
	MerchantID        string   `json:"merchantId"`
	AppID             string   `json:"appId"`
	TradeTypes        []string `json:"tradeTypes"`
	CertSerialNo      string   `json:"certSerialNo"`
	NotifyURL         string   `json:"notifyUrl"`
	SecretsConfigured []string `json:"secretsConfigured"`
	LastValidatedAt   int64    `json:"lastValidatedAt"`
	LastValidateOk    bool     `json:"lastValidateOk"`
	SandboxVerifiedAt int64    `json:"sandboxVerifiedAt"`
	Version           int      `json:"version"`
	UpdatedBy         string   `json:"updatedByName"`
	UpdatedAt         int64    `json:"updatedAt"`
}

type ChannelDetailView struct {
	ChannelView
	Secrets map[string]SecretState `json:"secrets"`
}

type SecretState struct {
	Configured bool   `json:"configured"`
	Mask       string `json:"mask,omitempty"`
}

type ChannelUpdateInput struct {
	Env          string            `json:"env"`
	Enabled      *bool             `json:"enabled"`
	MerchantID   string            `json:"merchantId"`
	AppID        string            `json:"appId"`
	CertSerialNo string            `json:"certSerialNo"`
	NotifyURL    string            `json:"notifyUrl"`
	TradeTypes   []string          `json:"tradeTypes"`
	Secrets      map[string]string `json:"secrets"`
	ClearSecrets bool              `json:"clearSecrets"`
}

type CheckItem struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type OrderPayFacts struct {
	OrderID    string
	CustomerID string
	// CountyID feeds the DataScope check (review M3): refunds are an out-fund write, so the order's
	// county must match the caller's resolved scope before any refund_orders row is created.
	CountyID      string
	OrderNo       string
	Status        string
	PaymentStatus string
	TotalCents    int64
	PaidCents     int64
	RefundedCents int64
	ServiceCents  int64
}

type PaymentOrder struct {
	ID            string
	OrderID       string
	OutTradeNo    string
	Channel       string
	TradeType     string
	Env           string
	AmountCents   int64
	Status        string
	PayParams     string
	TransactionID string
	PaidAt        int64
	CreatedAt     int64
}

type PaymentResult struct {
	PaymentOrderID string         `json:"paymentOrderId"`
	OutTradeNo     string         `json:"outTradeNo"`
	Channel        string         `json:"channel"`
	TradeType      string         `json:"tradeType"`
	Env            string         `json:"env"`
	Status         string         `json:"status"`
	AmountCents    int64          `json:"amountCents"`
	PaymentParams  map[string]any `json:"paymentParams"`
}

// PaymentStatusResult is the GET /api/v1/app/orders/:id/payments payload (ISS-12): the latest
// payment order of the order, so a client can poll status instead of scoping this out of the order.
type PaymentStatusResult struct {
	PaymentOrderID string `json:"paymentOrderId"`
	OutTradeNo     string `json:"outTradeNo"`
	Channel        string `json:"channel"`
	TradeType      string `json:"tradeType"`
	Env            string `json:"env"`
	Status         string `json:"status"`
	AmountCents    int64  `json:"amountCents"`
	TransactionID  string `json:"transactionId"`
	PaidAt         int64  `json:"paidAt"`
	CreatedAt      int64  `json:"createdAt"`
}

// PaymentStatus implements GET /api/v1/app/orders/:id/payments: the latest payment order of one of
// the caller's own orders. Only the ordering customer may read it (shared members get 404 for the
// whole order; non-owners see nothing).
func (s *Service) PaymentStatus(ctx context.Context, p appctx.Principal, orderID string) (*PaymentStatusResult, error) {
	orderID = strings.TrimSpace(orderID)
	if orderID == "" {
		return nil, errs.NotFound("订单不存在")
	}
	facts, err := s.repo.OrderPayFacts(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if facts == nil {
		return nil, errs.NotFound("订单不存在")
	}
	if p.ActorType == actor.TypeCustomer {
		cid, cerr := s.repo.CustomerIDByUser(ctx, p.UserID)
		if cerr != nil {
			return nil, cerr
		}
		if cid == "" || cid != facts.CustomerID {
			return nil, errs.NotFound("订单不存在")
		}
	}
	po, err := s.repo.FindLatestPaymentOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if po == nil {
		return nil, errs.NotFound("该订单尚无支付记录")
	}
	return &PaymentStatusResult{
		PaymentOrderID: po.ID, OutTradeNo: po.OutTradeNo, Channel: po.Channel, TradeType: po.TradeType,
		Env: po.Env, Status: po.Status, AmountCents: po.AmountCents, TransactionID: po.TransactionID,
		PaidAt: po.PaidAt, CreatedAt: po.CreatedAt,
	}, nil
}

type RefundItem struct {
	ID          string `json:"id"`
	RefundNo    string `json:"refundNo"`
	OrderID     string `json:"orderId"`
	OrderNo     string `json:"orderNo"`
	Channel     string `json:"channel"`
	AmountCents int64  `json:"amountCents"`
	Reason      string `json:"reason"`
	Status      string `json:"status"`
	RefundID    string `json:"refundId"`
	RefundedAt  int64  `json:"refundedAt"`
	CreatedAt   int64  `json:"createdAt"`
}

type RefundInput struct {
	AmountCents int64  `json:"amountCents"`
	Reason      string `json:"reason"`
}

type RefundList struct {
	Items      []RefundItem `json:"items"`
	NextCursor string       `json:"nextCursor"`
	HasMore    bool         `json:"hasMore"`
}

type ReconItem struct {
	ID                     string         `json:"id"`
	Channel                string         `json:"channel"`
	Env                    string         `json:"env"`
	BillDate               string         `json:"billDate"`
	Status                 string         `json:"status"`
	ChannelTotalCents      int64          `json:"channelTotalCents"`
	PlatformReceivedCents  int64          `json:"platformReceivedCents"`
	RefundInTransitCents   int64          `json:"refundInTransitCents"`
	DiffCents              int64          `json:"diffCents"`
	DiffCount              int            `json:"diffCount"`
	Summary                map[string]any `json:"summary"`
	CreatedAt              int64          `json:"createdAt"`
}

type ReconList struct {
	Items []ReconItem `json:"items"`
}

type WebhookPayload struct {
	Channel       string `json:"channel"`
	OutTradeNo    string `json:"out_trade_no"`
	TransactionID string `json:"transaction_id"`
	AmountCents   int64  `json:"amount_cents"`
	TradeState    string `json:"trade_state"`
	EventKey      string `json:"event_key"`
}

type Repo interface {
	// FindLatestPaymentOrder returns the newest payment order of an order (any status).
	FindLatestPaymentOrder(ctx context.Context, orderID string) (*PaymentOrder, error)
	ChannelList(ctx context.Context) ([]ChannelRecord, error)
	ChannelGet(ctx context.Context, channel, env string) (*ChannelRecord, error)
	ChannelUpsert(ctx context.Context, rec *ChannelRecord) error
	ChannelSaveValidation(ctx context.Context, channel, env string, ok bool, sandboxPassed bool, now int64) error
	OrderPayFacts(ctx context.Context, orderID string) (*OrderPayFacts, error)
	CustomerIDByUser(ctx context.Context, userID string) (string, error)
	HasActivePayment(ctx context.Context, orderID string) (bool, error)
	CreatePaymentOrder(ctx context.Context, po *PaymentOrder) error
	FindPaymentOrder(ctx context.Context, outTradeNo string) (*PaymentOrder, error)
	FindLatestPaidPaymentOrder(ctx context.Context, orderID string) (*PaymentOrder, error)
	InsertWebhook(ctx context.Context, channel, eventType, eventKey, payload string, now int64) (bool, error)
	MarkWebhookProcessed(ctx context.Context, eventKey string, now int64) error
	MarkPaymentSuccess(ctx context.Context, paymentOrderID, transactionID string, amountCents int64, now int64) (orderID string, totalCents, serviceCents int64, err error)
	CreateRefund(ctx context.Context, r *RefundItem, paymentOrderID string) error
	CompleteRefund(ctx context.Context, refundID, channelRefundID string, now int64) (orderID string, amountCents, totalCents, serviceCents int64, err error)
	FailRefund(ctx context.Context, refundID string, now int64) error
	ListRefunds(ctx context.Context, status, orderID, countyID, cursor string, limit int) ([]RefundItem, string, bool, error)
	GetRefund(ctx context.Context, id, countyID string) (*RefundItem, error)
	UpsertRecon(ctx context.Context, item *ReconItem) error
	ListRecon(ctx context.Context, channel, date string, from, to int64, limit int) ([]ReconItem, error)
	GetRecon(ctx context.Context, id string) (*ReconItem, error)
	ReconFacts(ctx context.Context, channel string, dayStart, dayEnd int64) (paidCents int64, paidCount int, refundInTransitCents int64, refundCount int, err error)
}

// ErrRefundCapExceeded is what Repo.CompleteRefund returns when the guarded UPDATE on orders matches no
// row (review M2): a concurrent refund already consumed the paid amount. The repository aborts the
// transaction, so neither orders nor refund_orders moves; the service reports 422 + 45005.
var ErrRefundCapExceeded = errors.New("refund amount exceeds the paid cap")

// requireOrderCounty pins a money write to the caller's data scope (AGENTS.md §6; the「县区数据范围」
// paragraph of docs/API契约与接口清单.md: 越县区请求 403 + 40300). A platform identity resolves to an
// empty scope and may act on any county; every other staff identity is pinned to its own county_id.
func requireOrderCounty(p appctx.Principal, orderCountyID string) error {
	scope, err := appctx.ResolveCountyScope(p, "")
	if err != nil {
		return err
	}
	if scope != "" && scope != orderCountyID {
		return errs.Forbidden(errs.CodeForbidden, "无权操作其他县区的数据")
	}
	return nil
}

// requirePlatformScope guards the daily reconciliation family (review M3). payment_reconciliation has no
// county dimension — uq_payment_reconciliation_day is (channel, env, bill_date) and the channel bill is
// issued per merchant account — so any county-bound identity that lists, reads or regenerates it necessarily
// sees the whole platform. Casbin keeps finance/ops_read as the route grant; the data scope narrows it to
// platform identities.
func requirePlatformScope(p appctx.Principal) error {
	scope, err := appctx.ResolveCountyScope(p, "")
	if err != nil {
		return err
	}
	if scope != "" {
		return errs.Forbidden(errs.CodeForbidden, "日终对账是平台级数据，超出县区数据范围")
	}
	return nil
}

// Idempotency-Key namespaces (docs/API契约与接口清单.md: these four endpoints are documented 必填).
// The route string is part of the idempotency_keys primary namespace, so it must stay stable across
// releases; one key never replays across two endpoints.
const (
	saveChannelRoute = "PUT /api/v1/admin/payment-channels/:channel"
	appPaymentRoute  = "POST /api/v1/app/orders/:id/payments"
	refundRoute      = "POST /api/v1/admin/orders/:id/refund"
	runReconRoute    = "POST /api/v1/admin/payments/reconciliation/run"
)

// idempotent guards the four documented write endpoints with the shared kernel run (reserve → run
// once → replay). Business failures release the reservation inside idem.Run, so a retry after a
// refusal is still possible with the same key.
func (s *Service) idempotent(
	ctx context.Context, p appctx.Principal, route, idemKey, reqHash string,
	fn func() (any, error),
) (json.RawMessage, error) {
	if s.idem == nil {
		return nil, errs.Internal("幂等存储未接入，无法提交该请求")
	}
	if strings.TrimSpace(p.UserID) == "" {
		return nil, errs.Unauthorized(errs.CodeUnauthorized, "登录状态异常，请重新登录")
	}
	return idem.Run(ctx, s.idem, string(p.ActorType), p.UserID, route, idemKey, reqHash, fn)
}

type Service struct {
	repo   Repo
	audit  AuditRecorder
	ledger SettlementRecorder
	// idem 复用订单模块的 idempotency_keys 存储（internal/shared/kernel/idem，AGENTS.md §4 不造第二套）。
	idem idem.Store
	// key 是渠道配置加密密钥域（评审 M1，见 bootstrap.Config.PaymentKeyDomains）；回调验签密钥只由
	// provider 持有（sandbox provider 持有由其派生的 HMAC key）。
	key      []byte
	provider PaymentProvider
	now      func() int64
}

// NewService wires the payment service. keys is the shared idempotency store (the order module
// repository implements it); the four documented write endpoints refuse to run without it, because an
// un-reserved refund or channel save can be replayed by a double click (S10/S11 review, AGENTS.md §6).
func NewService(repo Repo, audit AuditRecorder, ledger SettlementRecorder, keys idem.Store, encKey, webhookKey string) *Service {
	k := sha256.Sum256([]byte(encKey))
	w := sha256.Sum256([]byte(webhookKey))
	return &Service{
		repo: repo, audit: audit, ledger: ledger, idem: keys, key: k[:],
		provider: NewSandboxProvider(w[:]), now: clock.NowMillis,
	}
}

var channelSecrets = map[string][]string{
	"WECHAT": {"apiV3Key", "merchantPrivateKey", "platformCertificate"},
	"ALIPAY": {"appPrivateKey", "alipayPublicKey"},
}

var channelTradeTypes = map[string]map[string]bool{
	"WECHAT": {"APP": true, "JSAPI": true, "MINI": true},
	"ALIPAY": {"APP": true, "WAP": true, "PAGE": true},
}

var channelNotifyPath = map[string]string{
	"WECHAT": "/api/v1/webhooks/wechat-pay",
	"ALIPAY": "/api/v1/webhooks/alipay",
}

func (s *Service) encrypt(plain string) (string, error) {
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

func (s *Service) decrypt(enc string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	nonce, data := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *Service) toView(rec *ChannelRecord) ChannelView {
	configured := make([]string, 0, len(rec.SecretsEnc))
	for _, k := range channelSecrets[rec.Channel] {
		if rec.SecretsEnc[k] != "" {
			configured = append(configured, k)
		}
	}
	tt := rec.TradeTypes
	if tt == nil {
		tt = []string{}
	}
	return ChannelView{
		Channel: rec.Channel, Env: rec.Env, Enabled: rec.Enabled, MerchantID: rec.MerchantID, AppID: rec.AppID,
		TradeTypes: tt, CertSerialNo: rec.CertSerialNo, NotifyURL: rec.NotifyURL,
		SecretsConfigured: configured, LastValidatedAt: rec.LastValidatedAt, LastValidateOk: rec.LastValidateOk,
		SandboxVerifiedAt: rec.SandboxVerifiedAt, Version: rec.Version, UpdatedBy: rec.UpdatedByName, UpdatedAt: rec.UpdatedAt,
	}
}

func (s *Service) toDetail(rec *ChannelRecord) ChannelDetailView {
	d := ChannelDetailView{ChannelView: s.toView(rec), Secrets: map[string]SecretState{}}
	for _, k := range channelSecrets[rec.Channel] {
		enc := rec.SecretsEnc[k]
		st := SecretState{Configured: enc != ""}
		if enc != "" {
			if plain, err := s.decrypt(enc); err == nil && len(plain) >= 4 {
				st.Mask = "****" + plain[len(plain)-4:]
			} else if enc != "" {
				st.Mask = "****"
			}
		}
		d.Secrets[k] = st
	}
	return d
}

func (s *Service) ListChannels(ctx context.Context, p appctx.Principal) ([]ChannelView, error) {
	recs, err := s.repo.ChannelList(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ChannelView, 0, len(recs))
	for i := range recs {
		out = append(out, s.toView(&recs[i]))
	}
	return out, nil
}

func (s *Service) GetChannel(ctx context.Context, channel, env string) (*ChannelDetailView, error) {
	ch := strings.ToUpper(strings.TrimSpace(channel))
	env = strings.ToUpper(strings.TrimSpace(env))
	if env == "" {
		env = "PRODUCTION"
	}
	rec, err := s.repo.ChannelGet(ctx, ch, env)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		rec = &ChannelRecord{Channel: ch, Env: env, TradeTypes: []string{}, SecretsEnc: map[string]string{}}
	}
	d := s.toDetail(rec)
	return &d, nil
}

func payValidation(message, field, reason string) error {
	return errs.New(errs.CodeValidation, http.StatusUnprocessableEntity, message, map[string]any{
		"fields": []map[string]string{{"field": field, "reason": reason}},
	})
}

func merchantValid(channel, merchantID string) bool {
	if channel == "WECHAT" {
		if len(merchantID) < 8 || len(merchantID) > 12 {
			return false
		}
		for _, c := range merchantID {
			if c < '0' || c > '9' {
				return false
			}
		}
		return true
	}
	if len(merchantID) != 16 || !strings.HasPrefix(merchantID, "2088") {
		return false
	}
	for _, c := range merchantID {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func notifyURLValid(channel, url string) bool {
	if !strings.HasPrefix(url, "https://") || strings.Contains(url, "localhost") || strings.Contains(url, "127.0.0.1") {
		return false
	}
	return strings.HasSuffix(url, channelNotifyPath[channel])
}

func secretFormatValid(key, val string) bool {
	switch key {
	case "apiV3Key":
		return len(val) == 32
	case "merchantPrivateKey", "appPrivateKey":
		return strings.Contains(val, "PRIVATE KEY")
	case "platformCertificate":
		return strings.Contains(val, "CERTIFICATE")
	case "alipayPublicKey":
		return strings.Contains(val, "PUBLIC KEY")
	}
	return true
}

// SaveChannel implements PUT /api/v1/admin/payment-channels/:channel (Idempotency-Key required).
func (s *Service) SaveChannel(
	ctx context.Context, p appctx.Principal, channel string, in ChannelUpdateInput,
	idemKey, reqHash string, meta RequestMeta,
) (json.RawMessage, error) {
	return s.idempotent(ctx, p, saveChannelRoute, idemKey, reqHash, func() (any, error) {
		return s.applyChannelSave(ctx, p, channel, in, meta)
	})
}

func (s *Service) applyChannelSave(ctx context.Context, p appctx.Principal, channel string, in ChannelUpdateInput, meta RequestMeta) (*ChannelDetailView, error) {
	ch := strings.ToUpper(strings.TrimSpace(channel))
	if _, ok := channelSecrets[ch]; !ok {
		return nil, payValidation("不支持的支付渠道", "channel", "invalid")
	}
	env := strings.ToUpper(strings.TrimSpace(in.Env))
	if env != "SANDBOX" && env != "PRODUCTION" {
		return nil, payValidation("环境不合法（SANDBOX / PRODUCTION）", "env", "invalid")
	}
	cur, err := s.repo.ChannelGet(ctx, ch, env)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		cur = &ChannelRecord{Channel: ch, Env: env, SecretsEnc: map[string]string{}}
	}
	merchantID := strings.TrimSpace(in.MerchantID)
	appID := strings.TrimSpace(in.AppID)
	notifyURL := strings.TrimSpace(in.NotifyURL)
	tradeTypes := []string{}
	seen := map[string]bool{}
	for _, t := range in.TradeTypes {
		t = strings.ToUpper(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		if !channelTradeTypes[ch][t] {
			return nil, payValidation("不支持的产品形态："+t, "tradeTypes", "invalid")
		}
		seen[t] = true
		tradeTypes = append(tradeTypes, t)
	}
	if merchantID != "" && !merchantValid(ch, merchantID) {
		return nil, payValidation("商户号格式不正确", "merchantId", "invalid format")
	}
	if notifyURL != "" && !notifyURLValid(ch, notifyURL) {
		return nil, payValidation("回调地址必须为 HTTPS 公网可达地址，且路径以 "+channelNotifyPath[ch]+" 结尾", "notifyUrl", "invalid")
	}
	secrets := map[string]string{}
	for k, v := range cur.SecretsEnc {
		secrets[k] = v
	}
	if in.ClearSecrets {
		secrets = map[string]string{}
	}
	changedFields := []string{}
	if in.Enabled != nil && *in.Enabled != cur.Enabled {
		changedFields = append(changedFields, "enabled")
	}
	if merchantID != cur.MerchantID {
		changedFields = append(changedFields, "merchantId")
	}
	if appID != cur.AppID {
		changedFields = append(changedFields, "appId")
	}
	if strings.TrimSpace(in.CertSerialNo) != cur.CertSerialNo {
		changedFields = append(changedFields, "certSerialNo")
	}
	if notifyURL != cur.NotifyURL {
		changedFields = append(changedFields, "notifyUrl")
	}
	if strings.Join(tradeTypes, ",") != strings.Join(cur.TradeTypes, ",") {
		changedFields = append(changedFields, "tradeTypes")
	}
	for k, v := range in.Secrets {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if !secretFormatValid(k, v) {
			return nil, payValidation("密钥/证书格式不正确："+k, "secrets."+k, "invalid format")
		}
		enc, err := s.encrypt(v)
		if err != nil {
			return nil, errs.Internal("密钥加密失败")
		}
		secrets[k] = enc
		changedFields = append(changedFields, k)
	}
	if in.ClearSecrets && len(cur.SecretsEnc) > 0 {
		changedFields = append(changedFields, "clearSecrets")
	}
	enabled := cur.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	// Merge validation-relevant fields before checking enable preconditions.
	next := &ChannelRecord{
		Channel: ch, Env: env, Enabled: enabled, MerchantID: merchantID, AppID: appID, TradeTypes: tradeTypes,
		CertSerialNo: strings.TrimSpace(in.CertSerialNo), SecretsEnc: secrets, NotifyURL: notifyURL,
		LastValidatedAt: cur.LastValidatedAt, LastValidateOk: cur.LastValidateOk, SandboxVerifiedAt: cur.SandboxVerifiedAt,
		Version: cur.Version, UpdatedBy: p.UserID, UpdatedByName: p.Name, UpdatedAt: s.now(),
	}
	if enabled {
		missing := []string{}
		if merchantID == "" {
			missing = append(missing, "merchantId")
		}
		if appID == "" {
			missing = append(missing, "appId")
		}
		if notifyURL == "" {
			missing = append(missing, "notifyUrl")
		}
		if len(tradeTypes) == 0 {
			missing = append(missing, "tradeTypes")
		}
		for _, k := range channelSecrets[ch] {
			if secrets[k] == "" {
				missing = append(missing, "secrets."+k)
			}
		}
		if len(missing) > 0 {
			return nil, errs.New(errs.CodeValidation, http.StatusUnprocessableEntity, "启用前请补全必填项", map[string]any{"fields": missing})
		}
		if !next.LastValidateOk {
			return nil, payValidation("启用前请先通过配置自检", "enabled", "validate required")
		}
		if env == "PRODUCTION" {
			sb, err := s.repo.ChannelGet(ctx, ch, "SANDBOX")
			if err != nil {
				return nil, err
			}
			if sb == nil || sb.SandboxVerifiedAt == 0 {
				return nil, payValidation("生产启用前需先完成沙箱联调（沙箱配置自检全部通过）", "enabled", "sandbox verify required")
			}
		}
	}
	if len(changedFields) > 0 {
		next.Version = cur.Version + 1
		// Any config change invalidates prior validation.
		nonEnabledChange := false
		for _, f := range changedFields {
			if f != "enabled" {
				nonEnabledChange = true
			}
		}
		if nonEnabledChange {
			next.LastValidatedAt = 0
			next.LastValidateOk = false
			if env == "SANDBOX" {
				next.SandboxVerifiedAt = 0
			}
		}
	}
	if err := s.repo.ChannelUpsert(ctx, next); err != nil {
		return nil, err
	}
	if len(changedFields) > 0 {
		s.record(ctx, p, "PAYMENT_CHANNEL_UPDATE", ch+":"+env, map[string]any{
			"channel": ch, "env": env, "changedFields": changedFields,
		}, meta)
	}
	return s.GetChannel(ctx, ch, env)
}

func (s *Service) ValidateChannel(ctx context.Context, p appctx.Principal, channel, env string, meta RequestMeta) ([]CheckItem, error) {
	ch := strings.ToUpper(strings.TrimSpace(channel))
	env = strings.ToUpper(strings.TrimSpace(env))
	if env == "" {
		env = "PRODUCTION"
	}
	if _, ok := channelSecrets[ch]; !ok {
		return nil, payValidation("不支持的支付渠道", "channel", "invalid")
	}
	rec, err := s.repo.ChannelGet(ctx, ch, env)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		rec = &ChannelRecord{Channel: ch, Env: env, SecretsEnc: map[string]string{}}
	}
	checks := []CheckItem{}
	mOK := rec.MerchantID != "" && merchantValid(ch, rec.MerchantID)
	checks = append(checks, CheckItem{Key: "merchantId", Label: "商户号格式", OK: mOK, Message: map[bool]string{true: "格式校验通过", false: "未填写或格式不正确"}[mOK]})
	aOK := strings.TrimSpace(rec.AppID) != ""
	checks = append(checks, CheckItem{Key: "appId", Label: "AppID", OK: aOK, Message: map[bool]string{true: "已填写", false: "未填写"}[aOK]})
	uOK := rec.NotifyURL != "" && notifyURLValid(ch, rec.NotifyURL)
	checks = append(checks, CheckItem{Key: "notifyUrl", Label: "回调地址与域名", OK: uOK, Message: map[bool]string{true: "HTTPS 且路径匹配", false: "需 HTTPS 公网可达且路径以 " + channelNotifyPath[ch] + " 结尾"}[uOK]})
	tOK := len(rec.TradeTypes) > 0
	checks = append(checks, CheckItem{Key: "tradeTypes", Label: "产品形态", OK: tOK, Message: map[bool]string{true: "已启用 " + strings.Join(rec.TradeTypes, " / "), false: "至少启用 1 种"}[tOK]})
	secretsOK := true
	missing := []string{}
	for _, k := range channelSecrets[ch] {
		if rec.SecretsEnc[k] == "" {
			secretsOK = false
			missing = append(missing, k)
		}
	}
	checks = append(checks, CheckItem{Key: "secrets", Label: "密钥与证书", OK: secretsOK, Message: map[bool]string{true: "全部已配置", false: "缺少：" + strings.Join(missing, "、")}[secretsOK]})
	enableOK := rec.MerchantID != "" && rec.AppID != "" && rec.NotifyURL != "" && len(rec.TradeTypes) > 0 && secretsOK
	checks = append(checks, CheckItem{Key: "enable", Label: "启用前置条件", OK: enableOK, Message: map[bool]string{true: "基础字段与密钥齐全", false: "基础字段或密钥不完整，不能启用"}[enableOK]})
	allOK := true
	failedKeys := []string{}
	for _, c := range checks {
		if !c.OK {
			allOK = false
			failedKeys = append(failedKeys, c.Key)
		}
	}
	now := s.now()
	sandboxPassed := env == "SANDBOX" && allOK
	if err := s.repo.ChannelSaveValidation(ctx, ch, env, allOK, sandboxPassed, now); err != nil {
		return nil, err
	}
	s.record(ctx, p, "PAYMENT_CHANNEL_VALIDATE", ch+":"+env, map[string]any{
		"channel": ch, "env": env, "ok": allOK, "failedKeys": failedKeys,
	}, meta)
	return checks, nil
}

// CreateAppPayment starts a payment for a customer's order.
// CreateAppPayment implements POST /api/v1/app/orders/:id/payments (Idempotency-Key required; the
// customer Android client already sends one, so the server has to honour it).
func (s *Service) CreateAppPayment(
	ctx context.Context, p appctx.Principal, orderID, channel, tradeType, idemKey, reqHash string,
) (json.RawMessage, error) {
	return s.idempotent(ctx, p, appPaymentRoute, idemKey, reqHash, func() (any, error) {
		return s.applyAppPayment(ctx, p, orderID, channel, tradeType)
	})
}

func (s *Service) applyAppPayment(ctx context.Context, p appctx.Principal, orderID, channel, tradeType string) (*PaymentResult, error) {
	ch := strings.ToUpper(strings.TrimSpace(channel))
	tradeType = strings.ToUpper(strings.TrimSpace(tradeType))
	if tradeType == "" {
		tradeType = "APP"
	}
	if _, ok := channelSecrets[ch]; !ok {
		return nil, payValidation("不支持的支付渠道", "channel", "invalid")
	}
	if !channelTradeTypes[ch][tradeType] {
		return nil, payValidation("不支持的支付类型", "tradeType", "invalid")
	}
	facts, err := s.repo.OrderPayFacts(ctx, strings.TrimSpace(orderID))
	if err != nil {
		return nil, err
	}
	if facts == nil {
		return nil, errs.NotFound("订单不存在")
	}
	if p.ActorType == actor.TypeCustomer {
		cid, cerr := s.repo.CustomerIDByUser(ctx, p.UserID)
		if cerr != nil {
			return nil, cerr
		}
		if cid == "" || cid != facts.CustomerID {
			return nil, errs.NotFound("订单不存在")
		}
	}
	if facts.Status == "PAID" || facts.PaymentStatus == "PAID" || facts.PaidCents > 0 {
		return nil, errs.New(errs.CodePaymentAlreadyPaid, http.StatusConflict, "订单已支付，请勿重复支付", nil)
	}
	if facts.Status != "PENDING_PAY" && facts.Status != "DRAFT" {
		return nil, errs.New(errs.CodeOrderNotPayable, http.StatusUnprocessableEntity, "订单当前状态不可支付", nil)
	}
	env := "PRODUCTION"
	cfg, err := s.repo.ChannelGet(ctx, ch, env)
	if err != nil {
		return nil, err
	}
	if cfg == nil || !cfg.Enabled {
		// Fall back to sandbox when production is not configured/enabled.
		cfg, err = s.repo.ChannelGet(ctx, ch, "SANDBOX")
		if err != nil {
			return nil, err
		}
		env = "SANDBOX"
	}
	if cfg == nil || !cfg.Enabled {
		return nil, errs.New(errs.CodePaymentChannelDisabled, http.StatusUnprocessableEntity, "支付渠道未启用或未配置", nil)
	}
	active, err := s.repo.HasActivePayment(ctx, facts.OrderID)
	if err != nil {
		return nil, err
	}
	if active {
		return nil, errs.New(errs.CodePaymentAlreadyPaid, http.StatusConflict, "订单存在进行中或已完成的支付单", nil)
	}
	now := s.now()
	po := &PaymentOrder{
		ID: id.New(), OrderID: facts.OrderID, OutTradeNo: "PO" + time.UnixMilli(now).UTC().Format("060102150405") + id.New()[22:],
		Channel: ch, TradeType: tradeType, Env: env, AmountCents: facts.TotalCents, Status: "PENDING",
		PayParams: "{}",
	}
	// The provider builds the client pull-up params; a real SDK would issue the unified order here.
	params, perr := s.provider.Prepay(po, cfg)
	if perr != nil {
		return nil, perr
	}
	pb, _ := json.Marshal(params)
	po.PayParams = string(pb)
	if err := s.repo.CreatePaymentOrder(ctx, po); err != nil {
		if errs.IsUniqueViolation(err) {
			return nil, errs.Conflict("支付单创建冲突，请重试")
		}
		return nil, err
	}
	return &PaymentResult{
		PaymentOrderID: po.ID, OutTradeNo: po.OutTradeNo, Channel: ch, TradeType: tradeType,
		Env: env, Status: po.Status, AmountCents: po.AmountCents, PaymentParams: params,
	}, nil
}

// HandleWebhook processes a verified payment callback. It returns nil on idempotent replays.
func (s *Service) HandleWebhook(ctx context.Context, channel string, body []byte, signature string) error {
	if err := s.provider.VerifyNotify(channel, body, signature, s.now()); err != nil {
		return err
	}
	var payload WebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return errs.New(errs.CodeBadRequest, http.StatusBadRequest, "回调报文格式错误", nil)
	}
	ch := strings.ToUpper(strings.TrimSpace(channel))
	if payload.Channel != "" {
		ch = strings.ToUpper(strings.TrimSpace(payload.Channel))
	}
	now := s.now()
	eventKey := strings.TrimSpace(payload.EventKey)
	if eventKey == "" {
		eventKey = ch + ":" + payload.TransactionID
	}
	if payload.TransactionID == "" || payload.OutTradeNo == "" {
		return errs.New(errs.CodeBadRequest, http.StatusBadRequest, "回调报文缺少交易号", nil)
	}
	fresh, err := s.repo.InsertWebhook(ctx, ch, "PAYMENT_RESULT", eventKey, string(body), now)
	if err != nil {
		return err
	}
	if !fresh {
		return nil
	}
	po, err := s.repo.FindPaymentOrder(ctx, payload.OutTradeNo)
	if err != nil {
		return err
	}
	if po == nil {
		return errs.New(errs.CodePaymentNotFound, http.StatusNotFound, "支付单不存在", nil)
	}
	if payload.AmountCents != po.AmountCents {
		// Record the mismatch without mutating the order.
		_ = s.repo.MarkWebhookProcessed(ctx, eventKey, now)
		return errs.New(errs.CodePaymentAmountMismatch, http.StatusConflict, "支付金额与订单应付不一致", nil)
	}
	if strings.ToUpper(payload.TradeState) == "SUCCESS" && po.Status == "PENDING" {
		orderID, total, service, err := s.repo.MarkPaymentSuccess(ctx, po.ID, payload.TransactionID, payload.AmountCents, now)
		if err != nil {
			return err
		}
		if s.ledger != nil && orderID != "" {
			if err := s.ledger.RecordPayment(ctx, orderID, po.ID, total, service); err != nil {
				return err
			}
		}
	}
	_ = s.repo.MarkWebhookProcessed(ctx, eventKey, now)
	return nil
}

// Refund implements POST /api/v1/admin/orders/:id/refund (Idempotency-Key required: out-fund write).
func (s *Service) Refund(
	ctx context.Context, p appctx.Principal, orderID string, in RefundInput,
	idemKey, reqHash string, meta RequestMeta,
) (json.RawMessage, error) {
	return s.idempotent(ctx, p, refundRoute, idemKey, reqHash, func() (any, error) {
		return s.applyRefund(ctx, p, orderID, in, meta)
	})
}

func (s *Service) applyRefund(ctx context.Context, p appctx.Principal, orderID string, in RefundInput, meta RequestMeta) (*RefundItem, error) {
	if in.AmountCents <= 0 {
		return nil, payValidation("退款金额必须大于 0", "amountCents", "required")
	}
	facts, err := s.repo.OrderPayFacts(ctx, strings.TrimSpace(orderID))
	if err != nil {
		return nil, err
	}
	if facts == nil {
		return nil, errs.NotFound("订单不存在")
	}
	if err := requireOrderCounty(p, facts.CountyID); err != nil {
		return nil, err
	}
	if facts.Status == "COMPLETED" || facts.Status == "AFTER_SALES" {
		return nil, errs.New(errs.CodeOrderStateInvalid, http.StatusConflict, "已完成订单的退款请走事故扣减或售后流程", nil)
	}
	if facts.PaidCents <= 0 {
		return nil, errs.New(errs.CodeOrderNotPayable, http.StatusUnprocessableEntity, "订单未支付，不能退款", nil)
	}
	refundable := facts.PaidCents - facts.RefundedCents
	if in.AmountCents > refundable {
		return nil, errs.New(errs.CodeRefundExceedsPaid, http.StatusUnprocessableEntity, "退款金额超过可退金额", nil)
	}
	po, err := s.repo.FindLatestPaidPaymentOrder(ctx, facts.OrderID)
	if err != nil {
		return nil, err
	}
	if po == nil {
		return nil, errs.New(errs.CodePaymentNotFound, http.StatusNotFound, "未找到已支付的支付单", nil)
	}
	now := s.now()
	r := &RefundItem{
		ID: id.New(), RefundNo: "RF" + time.UnixMilli(now).UTC().Format("060102150405") + id.New()[22:],
		OrderID: facts.OrderID, Channel: po.Channel, AmountCents: in.AmountCents, Reason: strings.TrimSpace(in.Reason),
		Status: "PENDING", CreatedAt: now,
	}
	if err := s.repo.CreateRefund(ctx, r, po.ID); err != nil {
		return nil, err
	}
	// The provider executes the refund: sandbox approves synchronously; an async gateway leaves the
	// refund PENDING until its refund notify arrives.
	refundID, settled := s.provider.Refund(r.RefundNo)
	if settled {
		orderID2, amount, total, service, err := s.repo.CompleteRefund(ctx, r.ID, refundID, now)
		if err != nil {
			_ = s.repo.FailRefund(ctx, r.ID, now)
			if errors.Is(err, ErrRefundCapExceeded) {
				return nil, errs.New(errs.CodeRefundExceedsPaid, http.StatusUnprocessableEntity, "退款金额超过可退金额", nil)
			}
			return nil, err
		}
		r.Status = "SUCCESS"
		r.RefundID = refundID
		r.RefundedAt = now
		if s.ledger != nil && orderID2 != "" {
			_ = s.ledger.RecordRefund(ctx, orderID2, r.ID, amount, total, service)
		}
	}
	s.record(ctx, p, "REFUND_APPROVE", r.ID, map[string]any{
		"orderId": facts.OrderID, "refundId": r.ID, "amountCents": in.AmountCents, "reasonRunes": len([]rune(r.Reason)),
	}, meta)
	return r, nil
}

func (s *Service) ListRefunds(ctx context.Context, p appctx.Principal, status, orderID, cursor string, limit int) (*RefundList, error) {
	scope, err := appctx.ResolveCountyScope(p, "")
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	rows, next, more, err := s.repo.ListRefunds(ctx, strings.ToUpper(strings.TrimSpace(status)), strings.TrimSpace(orderID), scope, cursor, limit)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []RefundItem{}
	}
	return &RefundList{Items: rows, NextCursor: next, HasMore: more}, nil
}

func (s *Service) GetRefund(ctx context.Context, p appctx.Principal, id string) (*RefundItem, error) {
	scope, err := appctx.ResolveCountyScope(p, "")
	if err != nil {
		return nil, err
	}
	row, err := s.repo.GetRefund(ctx, strings.TrimSpace(id), scope)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("退款单不存在")
	}
	return row, nil
}

func (s *Service) ListRecon(ctx context.Context, p appctx.Principal, channel, date string, from, to int64, limit int) (*ReconList, error) {
	if err := requirePlatformScope(p); err != nil {
		return nil, err
	}
	if _, err := appctx.ResolveCountyScope(p, ""); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.repo.ListRecon(ctx, strings.ToUpper(strings.TrimSpace(channel)), strings.TrimSpace(date), from, to, limit)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []ReconItem{}
	}
	return &ReconList{Items: rows}, nil
}

func (s *Service) GetRecon(ctx context.Context, p appctx.Principal, id string) (*ReconItem, error) {
	if err := requirePlatformScope(p); err != nil {
		return nil, err
	}
	if _, err := appctx.ResolveCountyScope(p, ""); err != nil {
		return nil, err
	}
	row, err := s.repo.GetRecon(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("对账记录不存在")
	}
	return row, nil
}

// RunRecon implements POST /api/v1/admin/payments/reconciliation/run (Idempotency-Key required: it
// rewrites the day rows, so a replayed click must not run the channel bill pull twice).
func (s *Service) RunRecon(
	ctx context.Context, p appctx.Principal, billDate, channel, idemKey, reqHash string, meta RequestMeta,
) (json.RawMessage, error) {
	return s.idempotent(ctx, p, runReconRoute, idemKey, reqHash, func() (any, error) {
		return s.applyRunRecon(ctx, p, billDate, channel, meta)
	})
}

func (s *Service) applyRunRecon(ctx context.Context, p appctx.Principal, billDate, channel string, meta RequestMeta) (*ReconItem, error) {
	if err := requirePlatformScope(p); err != nil {
		return nil, err
	}
	return s.runReconciliation(ctx, billDate, channel, actor.Actor{
		Type: actor.TypeStaff, ID: p.UserID, Name: p.Name, RoleCode: p.RoleCode, CountyID: p.CountyID,
	}, meta.RequestID)
}

// runReconciliation is the shared day-close core (T9): validation, channel loop, recon rows and
// audit. The admin endpoint wraps it with platform-scope + idempotency; the worker calls it with a
// SYSTEM actor (sys.settle — 资金域日终批处理，无专属岗位码，岗位表取最近语义).
func (s *Service) runReconciliation(ctx context.Context, billDate, channel string, act actor.Actor, requestID string) (*ReconItem, error) {
	billDate = strings.TrimSpace(billDate)
	if billDate == "" {
		return nil, payValidation("请填写对账日期（YYYY-MM-DD）", "billDate", "required")
	}
	t, err := time.ParseInLocation("2006-01-02", billDate, time.FixedZone("CST", 8*3600))
	if err != nil {
		return nil, payValidation("对账日期格式应为 YYYY-MM-DD", "billDate", "invalid format")
	}
	dayStart := t.UnixMilli()
	dayEnd := dayStart + 24*3600*1000
	ch := strings.ToUpper(strings.TrimSpace(channel))
	channels := []string{"WECHAT", "ALIPAY"}
	if ch != "" {
		if _, ok := channelSecrets[ch]; !ok {
			return nil, payValidation("不支持的支付渠道", "channel", "invalid")
		}
		channels = []string{ch}
	}
	now := s.now()
	var last *ReconItem
	for _, c := range channels {
		paid, paidCount, refundTransit, refundCount, err := s.repo.ReconFacts(ctx, c, dayStart, dayEnd)
		if err != nil {
			return nil, err
		}
		status := "BALANCED"
		diff := int64(0)
		diffCount := 0
		if refundTransit > 0 {
			status = "REFUND_IN_TRANSIT"
		}
		item := &ReconItem{
			ID: id.New(), Channel: c, Env: "PRODUCTION", BillDate: billDate, Status: status,
			ChannelTotalCents: paid, PlatformReceivedCents: paid, RefundInTransitCents: refundTransit,
			DiffCents: diff, DiffCount: diffCount, CreatedAt: now,
			Summary: map[string]any{
				"paidCount": paidCount, "refundCount": refundCount, "paidCents": paid,
				"refundInTransitCents": refundTransit, "diffCents": diff,
				"diffs": []map[string]any{},
				"provider": s.provider.ReconSourceNote(),
			},
		}
		if err := s.repo.UpsertRecon(ctx, item); err != nil {
			return nil, err
		}
		last = item
	}
	if last != nil {
		s.recordActor(ctx, act, "RECONCILIATION_RUN", last.ID, map[string]any{
			"billDate": billDate, "channel": ch, "diffCount": last.DiffCount, "diffCents": last.DiffCents,
		}, requestID)
	}
	return last, nil
}

// RunSystemReconciliation is the worker entry (T9 日终对账消费者): same numbers and audit semantics
// as the admin endpoint, without the platform-scope principal (worker side) or idempotency (the
// recon rows are upserts, so a repeated run for the same bill date is safe).
func (s *Service) RunSystemReconciliation(ctx context.Context, billDate, channel string) error {
	_, err := s.runReconciliation(ctx, billDate, channel, actor.System(actor.SysSettle), "worker")
	return err
}

func (s *Service) record(ctx context.Context, p appctx.Principal, action, resourceID string, detail map[string]any, meta RequestMeta) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, AuditEntry{
		Actor: actor.Actor{Type: actor.TypeStaff, ID: p.UserID, Name: p.Name, RoleCode: p.RoleCode, CountyID: p.CountyID, Channel: "admin"},
		Action: action, Resource: "payment_channel_config", ResourceID: resourceID,
		CountyID: p.CountyID, RequestID: meta.RequestID, IP: meta.IP, Detail: detail,
	})
}

// recordActor writes the same audit shape with an explicit actor (worker SYSTEM path, T9).
func (s *Service) recordActor(ctx context.Context, act actor.Actor, action, resourceID string, detail map[string]any, requestID string) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, AuditEntry{
		Actor: act, Action: action, Resource: "payment_reconciliation", ResourceID: resourceID,
		RequestID: requestID, Detail: detail,
	})
}
