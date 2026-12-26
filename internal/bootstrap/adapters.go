package bootstrap

import (
	"context"

	auditapp "guard-care/internal/modules/audit/application"
	caregiverapp "guard-care/internal/modules/caregiver/application"
	catalogapp "guard-care/internal/modules/catalog/application"
	orderapp "guard-care/internal/modules/order/application"
	platformapp "guard-care/internal/modules/platform/application"
)

// priceProviderAdapter converts catalog price quotes into the order module's port type.
type priceProviderAdapter struct {
	svc catalogapp.PriceProvider
}

func (a *priceProviderAdapter) GetPublishedPrice(ctx context.Context, countyID, skuCode string) (*orderapp.CatalogPrice, error) {
	p, err := a.svc.GetPublishedPrice(ctx, countyID, skuCode)
	if err != nil || p == nil {
		return nil, err
	}
	return &orderapp.CatalogPrice{
		PriceBookID: p.PriceBookID, PriceBookVersion: p.PriceBookVersion,
		SkuCode: p.SkuCode, SkuName: p.SkuName, Category: p.Category, Unit: p.Unit,
		PriceCents: p.PriceCents, Included: p.Included, Excluded: p.Excluded,
	}, nil
}

// orderAuditAdapter converts order module audit entries into the audit module's entry type.
type orderAuditAdapter struct {
	svc *auditapp.Service
}

func (a *orderAuditAdapter) Record(ctx context.Context, e orderapp.AuditEntry) error {
	return a.svc.Record(ctx, auditapp.Entry{
		Actor: e.Actor, Action: e.Action, Resource: e.Resource, ResourceID: e.ResourceID,
		CountyID: e.CountyID, RequestID: e.RequestID, IP: e.IP, Detail: e.Detail,
	})
}

// caregiverCheckerAdapter exposes the caregiver eligibility service through the order module's port.
type caregiverCheckerAdapter struct {
	svc *caregiverapp.EligibilityService
}

func (a *caregiverCheckerAdapter) CheckAssignable(ctx context.Context, caregiverID, countyID string, requiresCareAide bool, nowMs int64) (*orderapp.CaregiverBrief, error) {
	res, err := a.svc.CheckAssignable(ctx, caregiverID, countyID, requiresCareAide, nowMs)
	if err != nil {
		return nil, err
	}
	return &orderapp.CaregiverBrief{ID: res.ID, Name: res.Name, CountyID: res.CountyID, Status: res.Status}, nil
}

// credentialFileAdapter exposes the platform file verdict through the caregiver credential slice's own
// port type. Modules never import each other's application package (AGENTS.md §3.1 依赖方向), so the
// conversion lives here in the assembly layer.
type credentialFileAdapter struct {
	svc *platformapp.FileService
}

func (a *credentialFileAdapter) VerifyCredentialFile(
	ctx context.Context, fileID, ownerID string,
) (*caregiverapp.CredentialFile, error) {
	row, err := a.svc.VerifiedCredentialFile(ctx, fileID, ownerID)
	if err != nil || row == nil {
		return nil, err
	}
	return &caregiverapp.CredentialFile{
		ID: row.ID, SizeBytes: row.SizeBytes, ContentType: row.ContentType,
	}, nil
}
