package application

import (
	"context"
	"errors"
	"testing"

	"guard-care/internal/shared/kernel/errs"
)

// TestCheckAssignableAllowsCrossCountyService covers 数据库设计 §3.9.8 (2026-12-27 定稿):
// a caregiver's county_id is no longer a refusal reason — an ACTIVE caregiver with valid credentials
// from county-1 may be assigned to an order whose patient county is county-2.
func TestCheckAssignableAllowsCrossCountyService(t *testing.T) {
	now := int64(1_798_000_000_000)
	repo := &fakeSelfRepo{
		cg: &CaregiverSnapshot{ID: "cg-1", CountyID: "county-1", Status: "ACTIVE"},
		creds: []CredentialItem{
			{Type: CredHealthCert, Verified: true, ExpiresAt: now + 86_400_000},
			{Type: CredTrainingPass, Verified: true, ExpiresAt: now + 86_400_000},
			{Type: CredInsurance, Verified: true, ExpiresAt: now + 86_400_000},
		},
	}
	svc := NewEligibilityService(repo)

	// caregiver county (county-1) != order/patient county (county-2): still assignable.
	res, err := svc.CheckAssignable(context.Background(), "cg-1", "county-2", false, now)
	if err != nil {
		t.Fatalf("cross-county must be allowed, got: %v", err)
	}
	if res == nil || res.ID != "cg-1" || res.CountyID != "county-1" {
		t.Fatalf("unexpected result: %+v", res)
	}

	// ineligible caregiver still fails on credentials (not on county): reason must be missing credential.
	repo.creds = nil
	_, err = svc.CheckAssignable(context.Background(), "cg-1", "county-2", false, now)
	var ae *errs.AppError
	if !errors.As(err, &ae) || ae.Code != errs.CodeCaregiverNotEligible {
		t.Fatalf("want 43001, got %v", err)
	}
	// the missing-certificate reason must be present and COUNTY_MISMATCH absent.
	body, _ := ae.Body.(map[string]any)
	if body == nil {
		t.Fatalf("body missing")
	}
	list, _ := body["reasons"].([]string)
	if len(list) == 0 {
		t.Fatalf("missing-credential reasons expected, got %v", body)
	}
	for _, r := range list {
		if r == "COUNTY_MISMATCH" {
			t.Fatalf("COUNTY_MISMATCH must no longer be a refusal reason: %v", list)
		}
	}
}
