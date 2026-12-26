// Package idem 是 Idempotency-Key 的唯一实现（reserve → run once → replay），
// 口径见 docs/API契约与接口清单.md §3 与 docs/工程规范与约定.md §3。
//
// 它按仓内惯例把「存储」留给调用方的端口（Store，由模块 infrastructure 实现或经 bootstrap 适配器注入），
// 只共享算法本身，因此 application 层之外的模块都能复用同一套重放语义，而不必各写一份
// （AGENTS.md §4 不造第二套）。命名空间由 (actor_type, actor_id, route, idem_key) 决定，
// 与 idempotency_keys 表的部分唯一索引同形制（migrations/000005_customer_order_flow.up.sql）。
package idem

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
)

const (
	// TTLMs 是一把 key 的重放窗口（24 小时），过期即视为可复用。
	TTLMs = int64(24 * 60 * 60 * 1000)
	// MaxKeyLen 是客户端可提交的 key 长度上限（与 idempotency_keys.idem_key 列宽一致）。
	MaxKeyLen = 128
)

// Record is one idempotency_keys row.
type Record struct {
	ID             string
	ActorType      string
	ActorID        string
	Route          string
	IdemKey        string
	RequestHash    string
	ResponseStatus int
	ResponseBody   []byte
	CreatedAt      int64
	ExpiresAt      int64
}

// Store is the persistence surface Run needs; the order module's repository implements it, and other
// modules reach the same table through a bootstrap-injected adapter instead of a second implementation.
type Store interface {
	FindIdempotency(ctx context.Context, actorType, actorID, route, key string) (*Record, error)
	InsertIdempotency(ctx context.Context, rec *Record) error
	UpdateIdempotencyResponse(ctx context.Context, id string, status int, body []byte) error
	DeleteIdempotency(ctx context.Context, id string) error
}

// Hash is the request fingerprint stored with the key: identical retries must carry the same body.
func Hash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Run reserves a key, runs fn once and replays the stored response for identical retries.
// actorType keeps the customer / caregiver / STAFF namespaces apart in idempotency_keys (CHECK allows all).
func Run(
	ctx context.Context, store Store, actorType, actorID, route, key, reqHash string,
	fn func() (any, error),
) (json.RawMessage, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, validationField("缺少 Idempotency-Key 请求头", "Idempotency-Key", "required")
	}
	if len(key) > MaxKeyLen {
		return nil, validationField("Idempotency-Key 过长", "Idempotency-Key", "too long")
	}
	now := clock.NowMillis()
	existing, err := store.FindIdempotency(ctx, actorType, actorID, route, key)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.ExpiresAt > now {
		return replay(existing, reqHash)
	}
	if existing != nil {
		_ = store.DeleteIdempotency(ctx, existing.ID)
	}
	rec := &Record{
		ID: id.New(), ActorType: actorType, ActorID: actorID, Route: route,
		IdemKey: key, RequestHash: reqHash, ResponseStatus: 0, ResponseBody: []byte("{}"),
		CreatedAt: now, ExpiresAt: now + TTLMs,
	}
	if err := store.InsertIdempotency(ctx, rec); err != nil {
		cur, ferr := store.FindIdempotency(ctx, actorType, actorID, route, key)
		if ferr == nil && cur != nil {
			return replay(cur, reqHash)
		}
		return nil, err
	}
	payload, err := fn()
	if err != nil {
		_ = store.DeleteIdempotency(ctx, rec.ID)
		return nil, err
	}
	data, err := json.Marshal(payload)
	if err != nil {
		_ = store.DeleteIdempotency(ctx, rec.ID)
		return nil, err
	}
	if err := store.UpdateIdempotencyResponse(ctx, rec.ID, http.StatusOK, data); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

func replay(rec *Record, reqHash string) (json.RawMessage, error) {
	if rec.RequestHash != reqHash {
		return nil, errs.Conflict("该 Idempotency-Key 已用于不同的请求内容")
	}
	if rec.ResponseStatus == 0 || len(rec.ResponseBody) == 0 {
		return nil, errs.Conflict("请求正在处理中，请稍后重试")
	}
	return json.RawMessage(rec.ResponseBody), nil
}

func validationField(message, field, reason string) error {
	return errs.Validation(message, map[string]any{
		"fields": []map[string]string{{"field": field, "reason": reason}},
	})
}
