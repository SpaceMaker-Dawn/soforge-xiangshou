package application

import (
	"context"
	"encoding/json"
	"strings"

	appctx "guard-care/internal/shared/kernel/appctx"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
)

// ConsentCurrent is the GET /api/v1/app/compliance/consents/current payload.
type ConsentCurrent struct {
	ConsentVersion   string   `json:"consentVersion"`
	ContractVersion  string   `json:"contractVersion"`
	AuthorizationVersion string `json:"authorizationVersion"`
	Templates        []ConsentTemplate `json:"templates"`
}

type ConsentTemplate struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Scene   string `json:"scene"`
	Content string `json:"content"`
}

// ConsentInput is the POST /api/v1/app/compliance/consents body.
type ConsentInput struct {
	TemplateCode    string `json:"templateCode"`
	TemplateVersion string `json:"templateVersion"`
	Channel         string `json:"channel"`
	Evidence        any    `json:"evidence"`
}

// ContractPreview is the GET /api/v1/app/contracts/preview payload.
type ContractPreview struct {
	TemplateCode    string `json:"templateCode"`
	TemplateVersion string `json:"templateVersion"`
	Name            string `json:"name"`
	Content         string `json:"content"`
}

// ContractSignInput is the POST /api/v1/app/contracts/sign body.
type ContractSignInput struct {
	TemplateCode    string `json:"templateCode"`
	TemplateVersion string `json:"templateVersion"`
	OrderID         string `json:"orderId"`
}

// CustomerComplianceRepoPort is the persistence port of the customer-facing surfaces.
type CustomerComplianceRepoPort interface {
	// PublishedByCode returns the latest PUBLISHED template of a code (optionally exact version).
	PublishedByCode(ctx context.Context, code, version string) (*TemplateItem, error)
	// ListPublished returns every PUBLISHED template with a non-empty content (current documents).
	ListPublished(ctx context.Context) ([]TemplateItem, error)
	// InsertConsent records a consent_records row.
	InsertConsent(ctx context.Context, row *ConsentRow) error
	// InsertContractInstance records a signed contract_instances row (idempotent on order+template).
	InsertContractInstance(ctx context.Context, row *ContractInstanceRow) error
	// CustomerForUser resolves the customers.id of a CUSTOMER principal ("" when no archive).
	CustomerForUser(ctx context.Context, userID string) (string, error)
}

type ConsentRow struct {
	ID              string
	SubjectID       string
	SubjectType     string
	TemplateCode    string
	TemplateVersion string
	Channel         string
	IP              string
	Device          string
	EvidenceJSON    string
	SignedAt        int64
	CreatedAt       int64
}

type ContractInstanceRow struct {
	ID              string
	OrderID         string
	TemplateCode    string
	TemplateVersion string
	CustomerID      string
	Status          string
	SignedAt        int64
	SignChannel     string
	EvidenceJSON    string
	CreatedAt       int64
	UpdatedAt       int64
}

// CustomerComplianceService serves the customer app compliance / contract endpoints (ISS-04).
type CustomerComplianceService struct {
	repo              CustomerComplianceRepoPort
	consentVersion    string
	contractVersion   string
	authorizationVer  string
}

func NewCustomerComplianceService(repo CustomerComplianceRepoPort, consentVersion, contractVersion, authorizationVersion string) *CustomerComplianceService {
	return &CustomerComplianceService{repo: repo, consentVersion: consentVersion, contractVersion: contractVersion, authorizationVer: authorizationVersion}
}

// Current returns the versions and the published customer-facing documents.
func (s *CustomerComplianceService) Current(ctx context.Context) (*ConsentCurrent, error) {
	rows, err := s.repo.ListPublished(ctx)
	if err != nil {
		return nil, err
	}
	templates := make([]ConsentTemplate, 0, len(rows))
	for _, r := range rows {
		templates = append(templates, ConsentTemplate{Code: r.Code, Name: r.Name, Version: r.Version, Scene: r.Scene, Content: r.Content})
	}
	return &ConsentCurrent{
		ConsentVersion: s.consentVersion, ContractVersion: s.contractVersion,
		AuthorizationVersion: s.authorizationVer, Templates: templates,
	}, nil
}

// RecordConsent stores the customer's agreement to a template version. The template must exist and be
// PUBLISHED (or the version must equal the configured current version for virtual built-ins).
func (s *CustomerComplianceService) RecordConsent(ctx context.Context, p appctx.Principal, in ConsentInput, ip string) (map[string]any, error) {
	code := strings.TrimSpace(in.TemplateCode)
	version := strings.TrimSpace(in.TemplateVersion)
	if code == "" || version == "" {
		return nil, errs.Validation("请提供模板编码与版本", nil)
	}
	tpl, err := s.repo.PublishedByCode(ctx, code, version)
	if err != nil {
		return nil, err
	}
	if tpl == nil {
		return nil, errs.Validation("模板不存在或未发布", nil)
	}
	customerID, err := s.repo.CustomerForUser(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	if customerID == "" {
		customerID = p.UserID // records the account id when no archive exists yet
	}
	evidence, _ := json.Marshal(in.Evidence)
	if len(evidence) == 0 || string(evidence) == "null" {
		evidence = []byte("{}")
	}
	now := clock.NowMillis()
	channel := strings.ToUpper(strings.TrimSpace(in.Channel))
	if channel == "" {
		channel = "APP"
	}
	row := &ConsentRow{
		ID: id.New(), SubjectID: customerID, SubjectType: "CUSTOMER", TemplateCode: tpl.Code, TemplateVersion: tpl.Version,
		Channel: channel, IP: ip, EvidenceJSON: string(evidence), SignedAt: now, CreatedAt: now,
	}
	if err := s.repo.InsertConsent(ctx, row); err != nil {
		return nil, err
	}
	return map[string]any{"consentId": row.ID, "templateCode": tpl.Code, "templateVersion": tpl.Version, "signedAt": now}, nil
}

// Preview returns the contract template preview for a SKU (contract-* code).
func (s *CustomerComplianceService) Preview(ctx context.Context, skuCode string) (*ContractPreview, error) {
	skuCode = strings.TrimSpace(skuCode)
	code := "CONTRACT_ESCORT"
	if strings.Contains(strings.ToUpper(skuCode), "CARE") {
		code = "CONTRACT_CARE"
	}
	tpl, err := s.repo.PublishedByCode(ctx, code, "")
	if err != nil {
		return nil, err
	}
	if tpl == nil {
		// Fall back to any published CONTRACT_* template, then the configured version.
		rows, lerr := s.repo.ListPublished(ctx)
		if lerr != nil {
			return nil, lerr
		}
		for i := range rows {
			if strings.HasPrefix(strings.ToUpper(rows[i].Code), "CONTRACT") {
				tpl = &rows[i]
				break
			}
		}
	}
	if tpl == nil {
		return &ContractPreview{TemplateCode: code, TemplateVersion: s.contractVersion, Name: "服务合同", Content: ""}, nil
	}
	return &ContractPreview{TemplateCode: tpl.Code, TemplateVersion: tpl.Version, Name: tpl.Name, Content: tpl.Content}, nil
}

// Sign records the customer's signed contract instance for an order (one per order+template).
func (s *CustomerComplianceService) Sign(ctx context.Context, p appctx.Principal, in ContractSignInput, ip string) (map[string]any, error) {
	code := strings.TrimSpace(in.TemplateCode)
	if code == "" {
		return nil, errs.Validation("请提供合同模板编码", nil)
	}
	version := strings.TrimSpace(in.TemplateVersion)
	if version == "" {
		version = s.contractVersion
	}
	tpl, err := s.repo.PublishedByCode(ctx, code, version)
	if err != nil {
		return nil, err
	}
	if tpl == nil {
		return nil, errs.Validation("合同模板不存在或未发布", nil)
	}
	orderID := strings.TrimSpace(in.OrderID)
	if orderID == "" {
		return nil, errs.Validation("请提供订单号", nil)
	}
	customerID, err := s.repo.CustomerForUser(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	if customerID == "" {
		customerID = p.UserID
	}
	now := clock.NowMillis()
	evidence, _ := json.Marshal(map[string]any{"channel": "APP", "ip": ip, "signerId": p.UserID})
	row := &ContractInstanceRow{
		ID: id.New(), OrderID: orderID, TemplateCode: tpl.Code, TemplateVersion: tpl.Version,
		CustomerID: customerID, Status: "SIGNED", SignedAt: now, SignChannel: "APP",
		EvidenceJSON: string(evidence), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.InsertContractInstance(ctx, row); err != nil {
		if errs.IsUniqueViolation(err) {
			return map[string]any{"contractId": "", "orderId": orderID, "status": "SIGNED", "signedAt": now, "alreadySigned": true}, nil
		}
		return nil, err
	}
	return map[string]any{"contractId": row.ID, "orderId": orderID, "templateCode": tpl.Code, "templateVersion": tpl.Version, "status": "SIGNED", "signedAt": now}, nil
}

