package application

import (
	"context"
	"log"

	"guard-care/internal/shared/kernel/clock"
)

// T7（docs/待办清单-文档同步收口-2026-12-27.md T7 / PRE-32）：证照到期定时扫描。
//
// 「查询时实时判定已落码」保证了过期即不可派单（资格闸），本服务补的是另一重保险：
// worker 定期把**已经到期**的证照/合作方许可/车辆保险写进审计（SYSTEM sys.expire），
// 让运营在审计日志里看到「谁在什么时候自动停派/下架」。动作码沿用文档定稿：
//   - CAREGIVER_CREDENTIAL_EXPIRED（《工程规范与约定》§7.4，API契约 §2.7.1 资质门禁注记）
//   - PARTNER_LICENSE_EXPIRED（API契约 §2.7.3：合作方证照与车辆保险到期都归入此动作）
//
// 幂等：同一个 (source, ownerId, type, expiresAt) 只告警一次 —— DedupeStore.SetNX 以 25h TTL
// 键控；Redis 故障时 fail-open（允许重复告警），因为漏告警比重复告警危害大。

// ExpiryAuditAction 常量与文档 §7.4 一致，禁止在本包另造第三种动作码。
const (
	ExpiryActionCredentialExpired = "CAREGIVER_CREDENTIAL_EXPIRED"
	ExpiryActionLicenseExpired    = "PARTNER_LICENSE_EXPIRED"
)

// DedupeStore is the worker-side idempotency port (Redis SETNX in production); Delete releases a
// claim when the follow-up write failed so the next sweep can retry instead of waiting out the TTL.
type DedupeStore interface {
	SetNX(ctx context.Context, key string, ttlMs int64) (bool, error)
	Delete(ctx context.Context, key string) error
}

// ExpiryRecorder receives one newly-noticed expiry (bootstrap adapter → audit Service).
type ExpiryRecorder interface {
	RecordExpired(ctx context.Context, item ExpiringItem, action, requestID string, now int64) error
}

// ExpiryScanService scans already-expired compliance rows once per sweep; dedupe makes the audit
// write once per (source, owner, type, expiresAt) day.
type ExpiryScanService struct {
	repo   ExpiringRepo
	dedupe DedupeStore
	record ExpiryRecorder
	now    func() int64
}

// NewExpiryScanService wires the scanner. repo is the same ExpiringRepo the console list uses.
func NewExpiryScanService(repo ExpiringRepo, dedupe DedupeStore, record ExpiryRecorder) *ExpiryScanService {
	return &ExpiryScanService{repo: repo, dedupe: dedupe, record: record, now: clock.NowMillis}
}

// Scan notices every row already past its expiry (deadline = now) and writes the audit entry for
// the ones not notified in the last 25h. Returns how many audit entries were written.
func (s *ExpiryScanService) Scan(ctx context.Context) (int, error) {
	now := s.now()
	// ExpiringRepo.List returns rows with expires_at <= deadline, already flagged Expired.
	items, err := s.repo.List(ctx, "", "", now, now)
	if err != nil {
		return 0, err
	}
	notified := 0
	for _, it := range items {
		if !it.Expired {
			continue
		}
		key := dedupeKey(it, now)
		ok, err := s.dedupe.SetNX(ctx, key, 25*60*60*1000)
		if err != nil {
			// fail-open: a broken dedupe store must not silence expiry notices; duplicates are
			// annoying in the audit trail but missing the freeze/stop notifications is worse.
			log.Printf("[worker] expiry dedupe unavailable (%v), writing anyway for %s/%s/%s", err, it.Source, it.OwnerID, it.Type)
		} else if !ok {
			continue // already notified within the TTL window
		}
		action := ExpiryActionLicenseExpired
		if it.Source == "CAREGIVER_CREDENTIAL" {
			action = ExpiryActionCredentialExpired
		}
		if err := s.record.RecordExpired(ctx, it, action, "", now); err != nil {
			// release the claim so the next sweep retries this row instead of losing it for 25h.
			_ = s.dedupe.Delete(ctx, key)
			return notified, err
		}
		notified++
	}
	return notified, nil
}

// dedupeKey is stable for one compliance row at one expiry value: renewing the credential to a new
// expires_at produces a new key, so the renewed row is scanned again when IT expires.
func dedupeKey(it ExpiringItem, now int64) string {
	const prefix = "gc:worker:expire-notify:"
	return prefix + it.Source + ":" + it.OwnerID + ":" + it.Type + ":" + itoa64(it.ExpiresAt)
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
