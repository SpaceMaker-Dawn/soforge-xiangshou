package application

import (
	"context"
	"strings"
	"time"

	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

var caregiverCST = time.FixedZone("CST", 8*60*60)

// SelfCredential is one eligibility check row shown on the caregiver "我的资格" card.
type SelfCredential struct {
	Code        string `json:"code"`
	Title       string `json:"title"`
	Detail      string `json:"detail"`
	StatusLabel string `json:"statusLabel"`
	Passed      bool   `json:"passed"`
}

// SelfEligibility is the GET /api/v1/caregiver/me/eligibility payload (Android Eligibility).
// Fields without a server-side data source are omitted on purpose (rest hours, hospital admission,
// policy tail): the Android model carries demo defaults, so a B段 task must drop them client-side.
type SelfEligibility struct {
	CanAccept           bool             `json:"canAccept"`
	MissingReasons      []string         `json:"missingReasons"`
	InsuranceEffective  bool             `json:"insuranceEffective"`
	HealthCertExpiresOn string           `json:"healthCertExpiresOn"`
	Checks              []SelfCredential `json:"checks"`
}

// selfCredentialTitles is the display vocabulary of the four credential types the platform verifies.
var selfCredentialTitles = map[string]string{
	CredHealthCert:    "健康证明",
	CredTrainingPass:  "陪护培训合格证",
	CredCareAideLevel: "护理员等级证",
	CredInsurance:     "陪护责任险",
}

// credentialChecks orders the checks shown to the caregiver (care-aide level last: it is only
// mandatory for SKUs that require it, so it never appears in missingReasons on its own).
var credentialChecks = []string{CredHealthCert, CredTrainingPass, CredInsurance, CredCareAideLevel}

func formatExpiryDate(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).In(caregiverCST).Format("2006-01-02")
}

func credentialStatusLabel(item CredentialItem, nowMs int64, exists bool) (label, detail string) {
	if !exists {
		return "未提交", "未上传该资质"
	}
	if !item.Verified {
		return "待审核", "等待县站审核"
	}
	if item.ExpiresAt <= nowMs {
		if on := formatExpiryDate(item.ExpiresAt); on != "" {
			return "已过期", "已于 " + on + " 过期"
		}
		return "已过期", "缺少有效期记录"
	}
	if on := formatExpiryDate(item.ExpiresAt); on != "" {
		return "有效", "有效期至 " + on
	}
	return "有效", "县站已核验"
}

// Me is the caregiver's own view of the dispatch eligibility gate: it reports the same
// missing-reason vocabulary that makes POST /caregiver/offers/:id/accept return 422 / 43001.
// Unlike CheckAssignable it has no order context, so it skips the county match and the SKU-specific
// care-aide requirement, and it lists every credential instead of only the failing ones.
func (s *EligibilityService) Me(ctx context.Context, p httptransport.Principal) (*SelfEligibility, error) {
	caregiverID := strings.TrimSpace(p.CaregiverID)
	if caregiverID == "" {
		// Same rule as the order module: the isolation key comes from the resolved session only,
		// and a principal without one must not reach the credential tables.
		return nil, errs.Unauthorized(errs.CodeUnauthorized, "未登录或登录已失效")
	}
	now := clock.NowMillis()
	c, err := s.repo.FindCaregiver(ctx, caregiverID)
	if err != nil {
		return nil, err
	}
	// Same predicate as the dispatch gate (verified AND unexpired), so the two views cannot drift.
	valid, err := s.repo.ValidCredentialTypes(ctx, caregiverID, now)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.Credentials(ctx, caregiverID)
	if err != nil {
		return nil, err
	}
	// Rows arrive ordered (verified first, then latest expiry), so the head of each type is the
	// row the caregiver card should describe.
	latest := make(map[string]CredentialItem, len(rows))
	for _, row := range rows {
		if _, seen := latest[row.Type]; !seen {
			latest[row.Type] = row
		}
	}

	reasons := make([]string, 0, 4)
	if c == nil || c.DeletedAt != 0 {
		reasons = append(reasons, "CAREGIVER_NOT_FOUND")
	} else if c.Status != "ACTIVE" {
		reasons = append(reasons, "CAREGIVER_NOT_ACTIVE")
	}
	for _, t := range []string{CredHealthCert, CredTrainingPass, CredInsurance} {
		if !valid[t] {
			reasons = append(reasons, "MISSING_OR_EXPIRED_"+t)
		}
	}

	checks := make([]SelfCredential, 0, len(credentialChecks))
	for _, t := range credentialChecks {
		item, exists := latest[t]
		label, detail := credentialStatusLabel(item, now, exists)
		checks = append(checks, SelfCredential{
			Code: t, Title: selfCredentialTitles[t], Detail: detail,
			StatusLabel: label, Passed: valid[t],
		})
	}

	out := &SelfEligibility{
		CanAccept:          len(reasons) == 0,
		MissingReasons:     reasons,
		InsuranceEffective: valid[CredInsurance],
		Checks:             checks,
	}
	if item, ok := latest[CredHealthCert]; ok {
		out.HealthCertExpiresOn = formatExpiryDate(item.ExpiresAt)
	}
	return out, nil
}
