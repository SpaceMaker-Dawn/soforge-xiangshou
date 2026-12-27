package application

import (
	"context"
	"net/http"

	"guard-care/internal/shared/kernel/errs"
)

// Credential types checked by the dispatch eligibility gate.
const (
	CredHealthCert    = "HEALTH_CERT"
	CredTrainingPass  = "TRAINING_PASS"
	CredCareAideLevel = "CARE_AIDE_LEVEL"
	CredInsurance     = "INSURANCE"
)

type CaregiverSnapshot struct {
	ID        string
	Name      string
	CountyID  string
	Status    string
	DeletedAt int64
}

type CredentialItem struct {
	Type      string `json:"type"`
	Verified  bool   `json:"verified"`
	ExpiresAt int64  `json:"expiresAt"`
}

type CaregiverListItem struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	CountyID        string           `json:"countyId"`
	Status          string           `json:"status"`
	Rating          int              `json:"rating"`
	CompletedOrders int              `json:"completedOrders"`
	Credentials     []CredentialItem `json:"credentials"`
}

type CaregiverListResult struct {
	Items      []CaregiverListItem `json:"items"`
	NextCursor string              `json:"nextCursor"`
	HasMore    bool                `json:"hasMore"`
}

type EligibilityRepo interface {
	FindCaregiver(ctx context.Context, id string) (*CaregiverSnapshot, error)
	ValidCredentialTypes(ctx context.Context, caregiverID string, nowMs int64) (map[string]bool, error)
	// Credentials returns every credential row of the caregiver, best candidate per type first
	// (verified DESC, then latest expiry) so the self-view can label each type.
	Credentials(ctx context.Context, caregiverID string) ([]CredentialItem, error)
	ListCaregivers(ctx context.Context, countyID, cursor string, limit int) ([]CaregiverListItem, string, bool, error)
	// ListCaregiversFiltered applies the optional status/keyword filters of GET /admin/caregivers.
	ListCaregiversFiltered(ctx context.Context, countyID, status, keyword, cursor string, limit int) ([]CaregiverListItem, string, bool, error)
}

type EligibilityResult struct {
	ID       string
	Name     string
	CountyID string
	Status   string
}

type EligibilityService struct {
	repo EligibilityRepo
}

func NewEligibilityService(repo EligibilityRepo) *EligibilityService {
	return &EligibilityService{repo: repo}
}

// CheckAssignable enforces the dispatch hard gate: caregiver exists, ACTIVE and holds verified,
// unexpired credentials (health cert, training, insurance; care-aide level when SKU requires it).
// It returns 422 + 43001 with a reasons list when any check fails.
//
// Cross-county service (2026-12-27, 数据库设计 §3.9.8): a caregiver's county_id is the county station
// they registered under and is NO LONGER a refusal reason — a caregiver may serve orders whose
// patient county differs from theirs. The countyID argument is kept for call-site compatibility and
// logging only.
func (s *EligibilityService) CheckAssignable(ctx context.Context, caregiverID, countyID string, requiresCareAide bool, nowMs int64) (*EligibilityResult, error) {
	reasons := make([]string, 0, 4)
	c, err := s.repo.FindCaregiver(ctx, caregiverID)
	if err != nil {
		return nil, err
	}
	if c == nil || c.DeletedAt != 0 {
		return nil, notEligible(caregiverID, append(reasons, "CAREGIVER_NOT_FOUND"))
	}
	if c.Status != "ACTIVE" {
		reasons = append(reasons, "CAREGIVER_NOT_ACTIVE")
	}
	valid, err := s.repo.ValidCredentialTypes(ctx, caregiverID, nowMs)
	if err != nil {
		return nil, err
	}
	required := []string{CredHealthCert, CredTrainingPass, CredInsurance}
	if requiresCareAide {
		required = append(required, CredCareAideLevel)
	}
	for _, t := range required {
		if !valid[t] {
			reasons = append(reasons, "MISSING_OR_EXPIRED_"+t)
		}
	}
	if len(reasons) > 0 {
		return nil, notEligible(caregiverID, reasons)
	}
	return &EligibilityResult{ID: c.ID, Name: c.Name, CountyID: c.CountyID, Status: c.Status}, nil
}

func notEligible(caregiverID string, reasons []string) error {
	return errs.New(errs.CodeCaregiverNotEligible, http.StatusUnprocessableEntity, "陪护员资质、状态或排班不满足派单条件", map[string]any{
		"caregiverId": caregiverID,
		"reasons":     reasons,
	})
}

// List returns caregivers within the given county ("" = all counties) with their credential expiry info.
func (s *EligibilityService) List(ctx context.Context, countyID, cursor string, limit int) (*CaregiverListResult, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	items, next, more, err := s.repo.ListCaregivers(ctx, countyID, cursor, limit)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []CaregiverListItem{}
	}
	return &CaregiverListResult{Items: items, NextCursor: next, HasMore: more}, nil
}
