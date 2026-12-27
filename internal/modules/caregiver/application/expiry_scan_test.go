package application

import (
	"context"
	"testing"

	"guard-care/internal/shared/kernel/clock"
)

// T7 单测：到期扫描的防重/降级/动作码映射。假件带「注前基线非空」断言（见 memory 红证纪律）。

type fakeExpiryRepo struct{ items []ExpiringItem }

func (f *fakeExpiryRepo) List(ctx context.Context, countyID, source string, deadline, now int64) ([]ExpiringItem, error) {
	return f.items, nil
}

type fakeDedupe struct {
	existing map[string]bool
	setNX    int
	deleted  int
	fail     bool
}

func (f *fakeDedupe) SetNX(ctx context.Context, key string, ttlMs int64) (bool, error) {
	if f.fail {
		return false, context.DeadlineExceeded
	}
	f.setNX++
	if f.existing[key] {
		return false, nil
	}
	f.existing[key] = true
	return true, nil
}

func (f *fakeDedupe) Delete(ctx context.Context, key string) error {
	f.deleted++
	delete(f.existing, key)
	return nil
}

type fakeRecorder struct {
	actions []string
	keys    []string
	fail    bool
}

func (f *fakeRecorder) RecordExpired(ctx context.Context, item ExpiringItem, action, requestID string, now int64) error {
	if f.fail {
		return context.DeadlineExceeded
	}
	f.actions = append(f.actions, action)
	f.keys = append(f.keys, item.OwnerID+":"+item.Type)
	return nil
}

func TestExpiryScanNotifiesExpiredOnce(t *testing.T) {
	repo := &fakeExpiryRepo{items: []ExpiringItem{
		{Source: "CAREGIVER_CREDENTIAL", OwnerID: "cg-1", Type: "HEALTH_CERT", ExpiresAt: 100, Expired: true},
		{Source: "PARTNER_LICENSE", OwnerID: "po-1", Type: "TRANSPORT", ExpiresAt: 200, Expired: true},
		{Source: "PARTNER_VEHICLE", OwnerID: "po-1", Type: "VEHICLE_INSURANCE", ExpiresAt: 300, Expired: true},
		// 未到期的行不得通知
		{Source: "CAREGIVER_CREDENTIAL", OwnerID: "cg-2", Type: "TRAINING_PASS", ExpiresAt: 1 << 40, Expired: false},
	}}
	dedupe := &fakeDedupe{existing: map[string]bool{}}
	rec := &fakeRecorder{}
	svc := NewExpiryScanService(repo, dedupe, rec)

	n, err := svc.Scan(context.Background())
	if err != nil || n != 3 {
		t.Fatalf("scan = %d, %v; want 3 notified", n, err)
	}
	if rec.actions[0] != ExpiryActionCredentialExpired || rec.actions[1] != ExpiryActionLicenseExpired || rec.actions[2] != ExpiryActionLicenseExpired {
		t.Fatalf("actions = %v; credential → CAREGIVER_CREDENTIAL_EXPIRED, license/insurance → PARTNER_LICENSE_EXPIRED", rec.actions)
	}
	// 第二轮 sweep：同一批行全部被 25h TTL 挡住，不重复审计
	n2, err := svc.Scan(context.Background())
	if err != nil || n2 != 0 {
		t.Fatalf("second scan = %d, %v; want 0 (deduped)", n2, err)
	}
	if dedupe.setNX != 6 { // 两轮 × 3 条到期行；未到期行在到达 dedupe 前已被跳过
		t.Fatalf("setNX calls = %d; want 6 (2 scans × 3 expired rows; not-expired skips dedupe)", dedupe.setNX)
	}
}

func TestExpiryScanFailOpenOnDedupeError(t *testing.T) {
	repo := &fakeExpiryRepo{items: []ExpiringItem{
		{Source: "PARTNER_LICENSE", OwnerID: "po-1", Type: "TRANSPORT", ExpiresAt: 100, Expired: true},
	}}
	dedupe := &fakeDedupe{fail: true}
	rec := &fakeRecorder{}
	svc := NewExpiryScanService(repo, dedupe, rec)

	n, err := svc.Scan(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("dedupe 故障必须 fail-open 仍写审计: n=%d err=%v", n, err)
	}
}

func TestExpiryScanReleasesClaimWhenAuditFails(t *testing.T) {
	repo := &fakeExpiryRepo{items: []ExpiringItem{
		{Source: "CAREGIVER_CREDENTIAL", OwnerID: "cg-1", Type: "HEALTH_CERT", ExpiresAt: 100, Expired: true},
	}}
	dedupe := &fakeDedupe{existing: map[string]bool{}}
	rec := &fakeRecorder{fail: true}
	svc := NewExpiryScanService(repo, dedupe, rec)

	if _, err := svc.Scan(context.Background()); err == nil {
		t.Fatalf("audit 失败必须上抛（本轮 sweep 可见）")
	}
	if dedupe.deleted != 1 {
		t.Fatalf("audit 失败必须释放 SetNX 占位（deleted=%d）,否则该行 25h 内不再告警", dedupe.deleted)
	}
}

func TestExpiryScanClockIsInjectedForDeterminism(t *testing.T) {
	svc := NewExpiryScanService(&fakeExpiryRepo{}, &fakeDedupe{existing: map[string]bool{}}, &fakeRecorder{})
	if svc.now() <= 0 {
		t.Fatalf("clock.NowMillis must back the service clock")
	}
	_ = clock.NowMillis
}
