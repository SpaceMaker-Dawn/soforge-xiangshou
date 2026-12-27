package application

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"guard-care/internal/shared/kernel/errs"
)

// WebhookMaxSkewMs is the replay window for payment callbacks (5 minutes): a callback whose
// payload timestamp is missing or differs from the server clock by more than this is rejected even
// with a valid signature (S-7 / 方案 §4 webhook 时间戳防重放窗). The same event_key arriving twice
// is additionally deduplicated by webhook_events.event_key.
const WebhookMaxSkewMs = int64(5 * 60 * 1000)

// sandboxProvider is the built-in `sandbox-mock` provider: no gateway is contacted, callbacks are
// authenticated with the GC_PAYMENT_WEBHOOK_SECRET-derived HMAC key, refunds and reconciliation are
// approved synchronously against the local ledger.
type sandboxProvider struct {
	webhookKey []byte
}

// NewSandboxProvider builds the sandbox provider from the derived webhook verification key.
func NewSandboxProvider(webhookKey []byte) PaymentProvider {
	return &sandboxProvider{webhookKey: webhookKey}
}

func (p *sandboxProvider) Name() string { return "sandbox-mock" }

func (p *sandboxProvider) Prepay(po *PaymentOrder, cfg *ChannelRecord) (map[string]any, error) {
	return map[string]any{
		"provider": p.Name(), "channel": po.Channel, "tradeType": po.TradeType, "outTradeNo": po.OutTradeNo,
		"amountCents": po.AmountCents, "merchantId": cfg.MerchantID, "appId": cfg.AppID,
		"notifyUrl": cfg.NotifyURL, "sandbox": po.Env == "SANDBOX",
	}, nil
}

func (p *sandboxProvider) VerifyNotify(_ string, body []byte, signature string, nowMs int64) error {
	signature = strings.TrimSpace(strings.ToLower(signature))
	if signature == "" {
		return errs.New(errs.CodePaymentSignatureInvalid, http.StatusBadRequest, "回调验签失败", nil)
	}
	mac := hmac.New(sha256.New, p.webhookKey)
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(signature)) {
		return errs.New(errs.CodePaymentSignatureInvalid, http.StatusBadRequest, "回调验签失败", nil)
	}
	return checkWebhookTimestamp(body, nowMs)
}

// checkWebhookTimestamp enforces the replay window on the callback payload's timestamp field
// (`timestamp` ms; accepts explicit JSON null / absent only for legacy payloads? No — every
// callback must carry one once this gate is live). The field is inside the signed body so it
// cannot be forged without the webhook key.
func checkWebhookTimestamp(body []byte, nowMs int64) error {
	var meta struct {
		Timestamp int64 `json:"timestamp"`
	}
	if err := json.Unmarshal(body, &meta); err != nil || meta.Timestamp <= 0 {
		return errs.New(errs.CodePaymentSignatureInvalid, http.StatusBadRequest, "回调报文缺少时间戳或格式错误", nil)
	}
	skew := nowMs - meta.Timestamp
	if skew < 0 {
		skew = -skew
	}
	if skew > WebhookMaxSkewMs {
		return errs.New(errs.CodePaymentSignatureInvalid, http.StatusBadRequest, "回调时间戳超出允许窗口（5 分钟），疑似重放", nil)
	}
	return nil
}

func (p *sandboxProvider) Refund(refundNo string) (string, bool) {
	return "MOCK-" + refundNo, true
}

func (p *sandboxProvider) ReconSourceNote() string {
	return "sandbox-mock（渠道账单与本地流水同源）"
}

// compile-time interface check.
var _ PaymentProvider = (*sandboxProvider)(nil)
