package application

// PaymentProvider is the payment-gateway port (ISS-13). Service keeps all state, idempotency, audit
// and ledger orchestration; a provider only produces client pull-up parameters, authenticates
// callbacks, settles refunds and describes the reconciliation source. The only implementation today
// is sandboxProvider; a real WeChat APIv3 / Alipay RSA2 SDK plugs in here without touching the state
// machine or money-flow code in Service.
type PaymentProvider interface {
	// Name identifies the provider on reconciliation notes and payment params.
	Name() string
	// Prepay returns the client-side pull-up parameters for a created payment order. In sandbox mode
	// no gateway is contacted; a real provider would call the channel's unified-order API here.
	Prepay(po *PaymentOrder, cfg *ChannelRecord) (map[string]any, error)
	// VerifyNotify authenticates a callback body and enforces the replay window (WebhookMaxSkewMs
	// on the callback's timestamp field). It returns an *errs.AppError (45007 / 400) on a bad
	// signature or an expired timestamp; the error itself is safe to surface to the caller.
	VerifyNotify(channel string, body []byte, signature string, nowMs int64) error
	// Refund executes a refund for refundNo. settled=true means the refund is already approved and
	// refundID is the channel's refund id (sandbox approves synchronously); settled=false leaves the
	// refund PENDING for an asynchronous channel notify.
	Refund(refundNo string) (refundID string, settled bool)
	// ReconSourceNote labels where reconciliation numbers came from (sandbox: local ledger, same source).
	ReconSourceNote() string
}
