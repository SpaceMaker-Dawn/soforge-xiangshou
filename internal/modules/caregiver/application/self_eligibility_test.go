package application

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"testing"
	"time"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// fakeSelfRepo mirrors eligibility_repo.go: Credentials is ordered (type, verified DESC,
// expires_at DESC) and ValidCredentialTypes is "verified AND unexpired" derived from the same rows,
// so the self-view and the dispatch gate cannot drift inside the test either.
type fakeSelfRepo struct {
	cg      *CaregiverSnapshot
	creds   []CredentialItem
	calls   []string
	repoErr error
}

func (f *fakeSelfRepo) FindCaregiver(_ context.Context, id string) (*CaregiverSnapshot, error) {
	f.calls = append(f.calls, "find:"+id)
	if f.repoErr != nil {
		return nil, f.repoErr
	}
	if f.cg == nil {
		return nil, nil
	}
	cp := *f.cg
	return &cp, nil
}

func (f *fakeSelfRepo) ValidCredentialTypes(_ context.Context, caregiverID string, nowMs int64) (map[string]bool, error) {
	if f.repoErr != nil {
		return nil, f.repoErr
	}
	f.calls = append(f.calls, "valid:"+caregiverID+"|"+strconv.FormatInt(nowMs, 10))
	out := map[string]bool{}
	for _, c := range f.creds {
		if c.Verified && c.ExpiresAt > nowMs {
			out[c.Type] = true
		}
	}
	return out, nil
}

func (f *fakeSelfRepo) Credentials(_ context.Context, caregiverID string) ([]CredentialItem, error) {
	if f.repoErr != nil {
		return nil, f.repoErr
	}
	f.calls = append(f.calls, "creds:"+caregiverID)
	out := append([]CredentialItem(nil), f.creds...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		if out[i].Verified != out[j].Verified {
			return out[i].Verified
		}
		return out[i].ExpiresAt > out[j].ExpiresAt
	})
	return out, nil
}

func (f *fakeSelfRepo) ListCaregivers(context.Context, string, string, int) ([]CaregiverListItem, string, bool, error) {
	return nil, "", false, nil
}

func (f *fakeSelfRepo) ListCaregiversFiltered(context.Context, string, string, string, string, int) ([]CaregiverListItem, string, bool, error) {
	return nil, "", false, nil
}

const selfCaregiverID = "01CAREGIVERARCHIVE0000000001"

func selfPrincipal(caregiverID string) httptransport.Principal {
	return httptransport.Principal{
		UserID: "01CAREGIVER00000000000001", ActorType: actor.TypeCaregiver, RoleCode: "caregiver",
		Channel: "caregiver", CountyID: "county-1", CaregiverID: caregiverID,
	}
}

// onCST is the CST wall-clock instant of "YYYY-MM-DD" at the given hour.
func onCST(t *testing.T, day string, hour int) int64 {
	t.Helper()
	cst := time.FixedZone("CST", 8*60*60)
	d, err := time.ParseInLocation("2006-01-02", day, cst)
	if err != nil {
		t.Fatalf("bad date %q: %v", day, err)
	}
	return d.Add(time.Duration(hour) * time.Hour).UnixMilli()
}

// allValidCreds is the reference row set of a fully qualified caregiver.
func allValidCreds(t *testing.T) []CredentialItem {
	return []CredentialItem{
		{Type: CredHealthCert, Verified: true, ExpiresAt: onCST(t, "2027-03-01", 0)},
		{Type: CredTrainingPass, Verified: true, ExpiresAt: onCST(t, "2028-01-15", 0)},
		{Type: CredInsurance, Verified: true, ExpiresAt: onCST(t, "2027-01-10", 0)},
		{Type: CredCareAideLevel, Verified: true, ExpiresAt: onCST(t, "2030-06-30", 0)},
	}
}

func newSelfSvc(creds []CredentialItem, status string) (*EligibilityService, *fakeSelfRepo) {
	repo := &fakeSelfRepo{
		cg:    &CaregiverSnapshot{ID: selfCaregiverID, Name: "张守兰", CountyID: "county-1", Status: status},
		creds: creds,
	}
	return NewEligibilityService(repo), repo
}

func TestSelfEligibilityAllQualified(t *testing.T) {
	base := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC) // 18:00 CST
	clock.SetForTest(func() time.Time { return base })
	t.Cleanup(func() { clock.SetForTest(func() time.Time { return time.Now() }) })

	svc, repo := newSelfSvc(allValidCreds(t), "ACTIVE")
	res, err := svc.Me(context.Background(), selfPrincipal(selfCaregiverID))
	if err != nil {
		t.Fatalf("me failed: %v", err)
	}
	if !res.CanAccept || len(res.MissingReasons) != 0 || !res.InsuranceEffective {
		t.Fatalf("unexpected verdict: %+v", res)
	}
	if res.HealthCertExpiresOn != "2027-03-01" {
		t.Fatalf("healthCertExpiresOn = %q", res.HealthCertExpiresOn)
	}
	wantOrder := []string{CredHealthCert, CredTrainingPass, CredInsurance, CredCareAideLevel}
	if len(res.Checks) != len(wantOrder) {
		t.Fatalf("want 4 checks, got %d", len(res.Checks))
	}
	for i, want := range wantOrder {
		c := res.Checks[i]
		if c.Code != want || !c.Passed || c.StatusLabel != "有效" {
			t.Fatalf("check %d mismatch: %+v", i, c)
		}
		if c.Title == "" || c.Detail != "有效期至 "+expiryLabel(t, c.Code) {
			t.Fatalf("check %d labels mismatch: %+v", i, c)
		}
	}
	// The gate reads the same predicate the dispatch path uses, keyed by the session's archive id.
	wantCalls := []string{"find:" + selfCaregiverID, "valid:" + selfCaregiverID + "|" + strconv.FormatInt(base.UnixMilli(), 10), "creds:" + selfCaregiverID}
	if len(repo.calls) != len(wantCalls) {
		t.Fatalf("unexpected repo calls: %v", repo.calls)
	}
	for i := range wantCalls {
		if repo.calls[i] != wantCalls[i] {
			t.Fatalf("call %d = %q, want %q", i, repo.calls[i], wantCalls[i])
		}
	}
}

func expiryLabel(t *testing.T, code string) string {
	t.Helper()
	switch code {
	case CredHealthCert:
		return "2027-03-01"
	case CredTrainingPass:
		return "2028-01-15"
	case CredInsurance:
		return "2027-01-10"
	case CredCareAideLevel:
		return "2030-06-30"
	}
	t.Fatalf("unknown credential type %q", code)
	return ""
}

func TestSelfEligibilityReasons(t *testing.T) {
	base := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	clock.SetForTest(func() time.Time { return base })
	t.Cleanup(func() { clock.SetForTest(func() time.Time { return time.Now() }) })
	ctx := context.Background()

	t.Run("expired health cert", func(t *testing.T) {
		creds := allValidCreds(t)
		creds[0] = CredentialItem{Type: CredHealthCert, Verified: true, ExpiresAt: onCST(t, "2026-12-01", 0)}
		svc, _ := newSelfSvc(creds, "ACTIVE")
		res, err := svc.Me(ctx, selfPrincipal(selfCaregiverID))
		if err != nil {
			t.Fatalf("me failed: %v", err)
		}
		if res.CanAccept {
			t.Fatalf("an expired health cert must block accepting")
		}
		if len(res.MissingReasons) != 1 || res.MissingReasons[0] != "MISSING_OR_EXPIRED_"+CredHealthCert {
			t.Fatalf("unexpected reasons: %v", res.MissingReasons)
		}
		// The card still shows the past date so the caregiver knows what to renew.
		if res.HealthCertExpiresOn != "2026-12-01" {
			t.Fatalf("healthCertExpiresOn = %q", res.HealthCertExpiresOn)
		}
		if res.Checks[0].StatusLabel != "已过期" || res.Checks[0].Detail != "已于 2026-12-01 过期" || res.Checks[0].Passed {
			t.Fatalf("unexpected check: %+v", res.Checks[0])
		}
		if !res.InsuranceEffective {
			t.Fatalf("insurance must stay effective")
		}
	})

	// The verified-but-expired row wins the display slot (SQL orders verified DESC first), so the
	// caregiver is told "已过期" instead of "待审核" for a newer pending re-issue.
	t.Run("expired verified row outranks pending reissue", func(t *testing.T) {
		creds := allValidCreds(t)
		creds[0] = CredentialItem{Type: CredHealthCert, Verified: true, ExpiresAt: onCST(t, "2026-12-01", 0)}
		creds = append(creds, CredentialItem{Type: CredHealthCert, Verified: false, ExpiresAt: onCST(t, "2027-09-09", 0)})
		svc, _ := newSelfSvc(creds, "ACTIVE")
		res, err := svc.Me(ctx, selfPrincipal(selfCaregiverID))
		if err != nil {
			t.Fatalf("me failed: %v", err)
		}
		if res.Checks[0].StatusLabel != "已过期" {
			t.Fatalf("want the verified row labelled, got %+v", res.Checks[0])
		}
	})

	t.Run("missing credential never submitted", func(t *testing.T) {
		creds := allValidCreds(t)
		creds = append(creds[:1], creds[2:]...) // drop TRAINING_PASS
		svc, _ := newSelfSvc(creds, "ACTIVE")
		res, err := svc.Me(ctx, selfPrincipal(selfCaregiverID))
		if err != nil {
			t.Fatalf("me failed: %v", err)
		}
		if len(res.MissingReasons) != 1 || res.MissingReasons[0] != "MISSING_OR_EXPIRED_"+CredTrainingPass {
			t.Fatalf("unexpected reasons: %v", res.MissingReasons)
		}
		if res.Checks[1].StatusLabel != "未提交" || res.Checks[1].Detail != "未上传该资质" || res.Checks[1].Passed {
			t.Fatalf("unexpected check: %+v", res.Checks[1])
		}
	})

	t.Run("awaiting station review", func(t *testing.T) {
		creds := allValidCreds(t)
		creds[1] = CredentialItem{Type: CredTrainingPass, Verified: false, ExpiresAt: onCST(t, "2028-01-15", 0)}
		svc, _ := newSelfSvc(creds, "ACTIVE")
		res, err := svc.Me(ctx, selfPrincipal(selfCaregiverID))
		if err != nil {
			t.Fatalf("me failed: %v", err)
		}
		if res.Checks[1].StatusLabel != "待审核" || res.Checks[1].Detail != "等待县站审核" || res.Checks[1].Passed {
			t.Fatalf("unexpected check: %+v", res.Checks[1])
		}
		if len(res.MissingReasons) != 1 || res.MissingReasons[0] != "MISSING_OR_EXPIRED_"+CredTrainingPass {
			t.Fatalf("an unverified credential must block: %v", res.MissingReasons)
		}
	})

	// Care-aide level is only mandatory for SKUs that require it, so its absence must not block
	// the account-level verdict (it shows up as a failing check row instead).
	t.Run("care aide level missing does not block", func(t *testing.T) {
		creds := allValidCreds(t)
		creds = creds[:3]
		svc, _ := newSelfSvc(creds, "ACTIVE")
		res, err := svc.Me(ctx, selfPrincipal(selfCaregiverID))
		if err != nil {
			t.Fatalf("me failed: %v", err)
		}
		if !res.CanAccept || len(res.MissingReasons) != 0 {
			t.Fatalf("missing CARE_AIDE_LEVEL must not block: %+v", res)
		}
		if res.Checks[3].Passed || res.Checks[3].StatusLabel != "未提交" {
			t.Fatalf("care-aide row must still report the gap: %+v", res.Checks[3])
		}
	})

	t.Run("insurance expired", func(t *testing.T) {
		creds := allValidCreds(t)
		creds[2] = CredentialItem{Type: CredInsurance, Verified: true, ExpiresAt: onCST(t, "2026-12-25", 0)}
		svc, _ := newSelfSvc(creds, "ACTIVE")
		res, err := svc.Me(ctx, selfPrincipal(selfCaregiverID))
		if err != nil {
			t.Fatalf("me failed: %v", err)
		}
		if res.InsuranceEffective {
			t.Fatalf("insuranceEffective must be false")
		}
		if len(res.MissingReasons) != 1 || res.MissingReasons[0] != "MISSING_OR_EXPIRED_"+CredInsurance {
			t.Fatalf("unexpected reasons: %v", res.MissingReasons)
		}
	})

	t.Run("suspended archive", func(t *testing.T) {
		svc, _ := newSelfSvc(allValidCreds(t), "SUSPENDED")
		res, err := svc.Me(ctx, selfPrincipal(selfCaregiverID))
		if err != nil {
			t.Fatalf("me failed: %v", err)
		}
		if res.CanAccept || len(res.MissingReasons) != 1 || res.MissingReasons[0] != "CAREGIVER_NOT_ACTIVE" {
			t.Fatalf("unexpected verdict: %+v", res)
		}
		// Credentials stay listed: the block is the account status, not the qualification.
		for _, c := range res.Checks {
			if !c.Passed {
				t.Fatalf("checks must stay truthful while suspended: %+v", res.Checks)
			}
		}
	})

	t.Run("archived caregiver", func(t *testing.T) {
		svc, repo := newSelfSvc(allValidCreds(t), "ACTIVE")
		repo.cg.DeletedAt = base.UnixMilli()
		res, err := svc.Me(ctx, selfPrincipal(selfCaregiverID))
		if err != nil {
			t.Fatalf("me failed: %v", err)
		}
		if res.CanAccept || res.MissingReasons[0] != "CAREGIVER_NOT_FOUND" {
			t.Fatalf("unexpected verdict: %+v", res)
		}
	})

	t.Run("unknown caregiver id", func(t *testing.T) {
		svc, repo := newSelfSvc(allValidCreds(t), "ACTIVE")
		repo.cg = nil
		res, err := svc.Me(ctx, selfPrincipal(selfCaregiverID))
		if err != nil {
			t.Fatalf("me failed: %v", err)
		}
		if res.CanAccept || res.MissingReasons[0] != "CAREGIVER_NOT_FOUND" {
			t.Fatalf("unexpected verdict: %+v", res)
		}
	})

	t.Run("missing reasons serialize as array", func(t *testing.T) {
		svc, _ := newSelfSvc(allValidCreds(t), "SUSPENDED")
		res, err := svc.Me(ctx, selfPrincipal(selfCaregiverID))
		if err != nil {
			t.Fatalf("me failed: %v", err)
		}
		if res.MissingReasons == nil {
			t.Fatalf("missingReasons must never be null for the client")
		}
	})
}

// A principal whose session has no caregiver archive must not reach the credential tables.
func TestSelfEligibilityRequiresSessionScope(t *testing.T) {
	base := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	clock.SetForTest(func() time.Time { return base })
	t.Cleanup(func() { clock.SetForTest(func() time.Time { return time.Now() }) })

	for _, id := range []string{"", "   "} {
		svc, repo := newSelfSvc(allValidCreds(t), "ACTIVE")
		_, err := svc.Me(context.Background(), selfPrincipal(id))
		var ae *errs.AppError
		if !errors.As(err, &ae) || ae.Code != errs.CodeUnauthorized || ae.HTTPStatus != http.StatusUnauthorized {
			t.Fatalf("want 40100/401, got %v", err)
		}
		if len(repo.calls) != 0 {
			t.Fatalf("no query may run without a session scope, got %v", repo.calls)
		}
	}
}

func TestSelfEligibilityRepoErrorPropagates(t *testing.T) {
	base := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	clock.SetForTest(func() time.Time { return base })
	t.Cleanup(func() { clock.SetForTest(func() time.Time { return time.Now() }) })

	svc, repo := newSelfSvc(allValidCreds(t), "ACTIVE")
	repo.repoErr = errors.New("db down")
	if _, err := svc.Me(context.Background(), selfPrincipal(selfCaregiverID)); err == nil {
		t.Fatalf("repo errors must surface, not degrade to canAccept=false")
	}
}
