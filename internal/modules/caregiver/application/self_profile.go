package application

import (
	"context"
	"strings"

	appctx "guard-care/internal/shared/kernel/appctx"
	"guard-care/internal/shared/kernel/errs"
)

// SelfProfile is the GET /api/v1/caregiver/me payload (ISS-07): the real caregiver profile instead
// of client-side demo constants. Rating is stored x10 (49 = 4.9), completedOrders is the archive
// counter. Phone fields are server-masked; ciphertext never leaves the service.
type SelfProfile struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	PhoneMasked     string   `json:"phoneMasked"`
	CountyID        string   `json:"countyId"`
	CountyName      string   `json:"countyName"`
	Status          string   `json:"status"`
	Rating          float64  `json:"rating"`
	CompletedOrders int      `json:"completedOrders"`
	Title           string   `json:"title"`
	AvatarText      string   `json:"avatarText"`
	Skills          []string `json:"skills"`
	JoinedAt        int64    `json:"joinedAt"`
}

// SelfProfileRepo reads the archive + masked phone for the caregiver self view.
type SelfProfileRepo interface {
	SelfProfile(ctx context.Context, caregiverID string) (*SelfProfileRow, error)
}

// SelfProfileRow is the raw repository projection (phone ciphertext is decrypted by the service).
type SelfProfileRow struct {
	ID              string
	Name            string
	PhoneEnc        string
	CountyID        string
	CountyName      string
	Status          string
	Rating          int
	CompletedOrders int
	CreatedAt       int64
}

// Me implements GET /api/v1/caregiver/me.
func (s *EligibilityService) SelfProfile(ctx context.Context, p appctx.Principal, repo SelfProfileRepo, mask PhoneMasker) (*SelfProfile, error) {
	caregiverID := strings.TrimSpace(p.CaregiverID)
	if caregiverID == "" {
		return nil, errs.Unauthorized(errs.CodeUnauthorized, "未登录或登录已失效")
	}
	row, err := repo.SelfProfile(ctx, caregiverID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("陪护员档案不存在")
	}
	out := &SelfProfile{
		ID: row.ID, Name: row.Name, CountyID: row.CountyID, CountyName: row.CountyName,
		Status: row.Status, Rating: float64(row.Rating) / 10.0, CompletedOrders: row.CompletedOrders,
		Title: "陪诊员 · 护理员", AvatarText: firstRune(row.Name), Skills: []string{}, JoinedAt: row.CreatedAt,
	}
	if mask != nil && row.PhoneEnc != "" {
		if phone, derr := mask.Decrypt(row.PhoneEnc); derr == nil && phone != "" {
			out.PhoneMasked = mask.MaskPhone(phone)
		}
	}
	return out, nil
}

// PhoneMasker is the tiny port the self profile needs from the IAM cipher.
type PhoneMasker interface {
	Decrypt(enc string) (string, error)
	MaskPhone(phone string) string
}

func firstRune(s string) string {
	rs := []rune(strings.TrimSpace(s))
	if len(rs) == 0 {
		return "护"
	}
	return string(rs[:1])
}

// CaregiverListFilter carries the optional list predicates of GET /api/v1/admin/caregivers
// (PRE-24 partial: status + keyword; county/cursor/limit already existed).
type CaregiverListFilter struct {
	CountyID string
	Status   string
	Keyword  string
	Cursor   string
	Limit    int
}

// ListFiltered implements the admin caregiver list with status/keyword filters. The keyword matches
// name or phone hash prefix? No: name text only (phones are encrypted at rest).
func (s *EligibilityService) ListFiltered(ctx context.Context, in CaregiverListFilter) (*CaregiverListResult, error) {
	if in.Limit <= 0 {
		in.Limit = 50
	}
	if in.Limit > 100 {
		in.Limit = 100
	}
	status := strings.ToUpper(strings.TrimSpace(in.Status))
	switch status {
	case "", "ONBOARDING", "ACTIVE", "SUSPENDED", "BLACKLISTED":
	default:
		return nil, errs.Validation("status 不合法", map[string]any{
			"fields": []map[string]string{{"field": "status", "reason": "unknown status"}},
		})
	}
	keyword := strings.TrimSpace(in.Keyword)
	items, next, more, err := s.repo.ListCaregiversFiltered(ctx, in.CountyID, status, keyword, in.Cursor, in.Limit)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []CaregiverListItem{}
	}
	return &CaregiverListResult{Items: items, NextCursor: next, HasMore: more}, nil
}
