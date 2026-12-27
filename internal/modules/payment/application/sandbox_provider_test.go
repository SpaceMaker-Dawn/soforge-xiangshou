package application

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"guard-care/internal/shared/kernel/errs"
)

func signWebhook(key []byte, body []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyNotifyEnforcesTimestampWindow(t *testing.T) {
	key := []byte("k")
	p := NewSandboxProvider(key)
	const now int64 = 1_700_000_000_000
	body := func(ts int64) []byte {
		if ts == 0 {
			return []byte(`{"out_trade_no":"T1","transaction_id":"W1","amount_cents":100}`)
		}
		return []byte(`{"out_trade_no":"T1","transaction_id":"W1","amount_cents":100,"timestamp":` +
			itoa(ts) + `}`)
	}
	wantCode := func(err error, code int) {
		t.Helper()
		var ae *errs.AppError
		if !errors.As(err, &ae) || ae.Code != code {
			t.Fatalf("want app code %d, got %v", code, err)
		}
	}

	// in-window + valid signature succeeds
	in := body(now - 60_000)
	if err := p.VerifyNotify("WECHAT", in, signWebhook(key, in), now); err != nil {
		t.Fatalf("fresh callback: %v", err)
	}
	// exactly at the window edge still passes; one ms beyond fails
	edge := body(now - WebhookMaxSkewMs)
	if err := p.VerifyNotify("WECHAT", edge, signWebhook(key, edge), now); err != nil {
		t.Fatalf("edge callback: %v", err)
	}
	stale := body(now - WebhookMaxSkewMs - 1)
	wantCode(p.VerifyNotify("WECHAT", stale, signWebhook(key, stale), now), errs.CodePaymentSignatureInvalid)

	// future timestamp beyond the window fails
	future := body(now + WebhookMaxSkewMs + 1)
	wantCode(p.VerifyNotify("WECHAT", future, signWebhook(key, future), now), errs.CodePaymentSignatureInvalid)

	// missing timestamp is rejected even with a valid signature
	noTs := body(0)
	wantCode(p.VerifyNotify("WECHAT", noTs, signWebhook(key, noTs), now), errs.CodePaymentSignatureInvalid)

	// bad signature fails before the timestamp check
	wantCode(p.VerifyNotify("WECHAT", in, "deadbeef", now), errs.CodePaymentSignatureInvalid)
	wantCode(p.VerifyNotify("WECHAT", in, "", now), errs.CodePaymentSignatureInvalid)
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
