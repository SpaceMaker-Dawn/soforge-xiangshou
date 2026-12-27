package bootstrap

import (
	"context"
	"strings"

	auditapp "guard-care/internal/modules/audit/application"
	caregiverapp "guard-care/internal/modules/caregiver/application"
	catalogapp "guard-care/internal/modules/catalog/application"
	complianceapp "guard-care/internal/modules/compliance/application"
	orderapp "guard-care/internal/modules/order/application"
	orderinfra "guard-care/internal/modules/order/infrastructure"
	partnerapp "guard-care/internal/modules/partner/application"
	paymentapp "guard-care/internal/modules/payment/application"
	platformapp "guard-care/internal/modules/platform/application"
	settlementapp "guard-care/internal/modules/settlement/application"
	"guard-care/internal/shared/kernel/actor"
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

// caregiverAuditAdapter converts the caregiver module's audit port type into the audit module's entry
// (same shape as orderAuditAdapter / partnerAuditAdapter).
type caregiverAuditAdapter struct {
	svc *auditapp.Service
}

func (a *caregiverAuditAdapter) Record(ctx context.Context, e caregiverapp.AuditEntry) error {
	return a.svc.Record(ctx, auditapp.Entry{
		Actor: e.Actor, Action: e.Action, Resource: e.Resource, ResourceID: e.ResourceID,
		CountyID: e.CountyID, RequestID: e.RequestID, IP: e.IP, Detail: e.Detail,
	})
}

// partnerAuditAdapter converts the partner module's own audit port type into the audit module's
// entry. Modules never import each other's application package (AGENTS.md §3.1 依赖方向), so the
// conversion lives here in the assembly layer; see orderAuditAdapter for the same shape.
type partnerAuditAdapter struct {
	svc *auditapp.Service
}

func (a *partnerAuditAdapter) Record(ctx context.Context, e partnerapp.AuditEntry) error {
	return a.svc.Record(ctx, auditapp.Entry{
		Actor: e.Actor, Action: e.Action, Resource: e.Resource, ResourceID: e.ResourceID,
		CountyID: e.CountyID, RequestID: e.RequestID, IP: e.IP, Detail: e.Detail,
	})
}

// settlementOrderAdapter bridges the order module's completion/freeze/release ports to the settlement
// service (accrual on COMPLETED, freeze on incident open, release/deduct on incident close).
type settlementOrderAdapter struct {
	svc *settlementapp.Service
}

func (a *settlementOrderAdapter) OnOrderCompleted(ctx context.Context, orderID string) error {
	return a.svc.Accrue(ctx, orderID)
}

func (a *settlementOrderAdapter) FreezeForIncident(ctx context.Context, orderID string) (int64, error) {
	return a.svc.FreezeForIncident(ctx, orderID)
}

func (a *settlementOrderAdapter) ReleaseForIncident(ctx context.Context, orderID, result string, deductCents int64, incidentID string) error {
	return a.svc.ReleaseForIncident(ctx, orderID, result, deductCents, incidentID)
}

type settlementAuditAdapter struct{ svc *auditapp.Service }

func (a *settlementAuditAdapter) Record(ctx context.Context, e settlementapp.AuditEntry) error {
	return a.svc.Record(ctx, auditapp.Entry{
		Actor: e.Actor, Action: e.Action, Resource: e.Resource, ResourceID: e.ResourceID,
		CountyID: e.CountyID, RequestID: e.RequestID, IP: e.IP, Detail: e.Detail,
	})
}

type catalogAuditAdapter struct{ svc *auditapp.Service }

func (a *catalogAuditAdapter) Record(ctx context.Context, e catalogapp.AuditEntry) error {
	return a.svc.Record(ctx, auditapp.Entry{
		Actor: e.Actor, Action: e.Action, Resource: e.Resource, ResourceID: e.ResourceID,
		CountyID: e.CountyID, RequestID: e.RequestID, IP: e.IP, Detail: e.Detail,
	})
}

type complianceAuditAdapter struct{ svc *auditapp.Service }

func (a *complianceAuditAdapter) Record(ctx context.Context, e complianceapp.AuditEntry) error {
	return a.svc.Record(ctx, auditapp.Entry{
		Actor: e.Actor, Action: e.Action, Resource: e.Resource, ResourceID: e.ResourceID,
		CountyID: e.CountyID, RequestID: e.RequestID, IP: e.IP, Detail: e.Detail,
	})
}

type paymentAuditAdapter struct{ svc *auditapp.Service }

func (a *paymentAuditAdapter) Record(ctx context.Context, e paymentapp.AuditEntry) error {
	return a.svc.Record(ctx, auditapp.Entry{
		Actor: e.Actor, Action: e.Action, Resource: e.Resource, ResourceID: e.ResourceID,
		CountyID: e.CountyID, RequestID: e.RequestID, IP: e.IP, Detail: e.Detail,
	})
}

type paymentSettlementAdapter struct{ svc *settlementapp.Service }

func (a *paymentSettlementAdapter) RecordPayment(ctx context.Context, orderID, paymentOrderID string, totalCents, serviceCents int64) error {
	return a.svc.RecordPayment(ctx, orderID, paymentOrderID, totalCents, serviceCents)
}

func (a *paymentSettlementAdapter) RecordRefund(ctx context.Context, orderID, refundID string, refundCents, orderTotalCents, serviceCents int64) error {
	return a.svc.RecordRefund(ctx, orderID, refundID, refundCents, orderTotalCents, serviceCents)
}

// adminIncidentRepoAdapter adapts the order repository's admin incident queries to the admin service port.
type adminIncidentRepoAdapter struct{ repo *orderinfra.Repo }

func (a *adminIncidentRepoAdapter) List(ctx context.Context, f orderapp.IncidentAdminFilter) ([]orderapp.AdminIncidentItem, string, bool, error) {
	return a.repo.ListAdminIncidents(ctx, f)
}

func (a *adminIncidentRepoAdapter) Get(ctx context.Context, id string) (*orderapp.AdminIncidentDetail, error) {
	return a.repo.GetAdminIncident(ctx, id)
}

func (a *adminIncidentRepoAdapter) StartInvestigate(ctx context.Context, id string, now int64) (bool, error) {
	return a.repo.StartInvestigateIncident(ctx, id, now)
}

func (a *adminIncidentRepoAdapter) Close(ctx context.Context, id, closedBy, resolution, result string, deductCents, now int64) (bool, error) {
	return a.repo.CloseIncident(ctx, id, closedBy, resolution, result, deductCents, now)
}

func (a *adminIncidentRepoAdapter) Reopen(ctx context.Context, id, closedBy string, now int64) (bool, error) {
	return a.repo.ReopenIncident(ctx, id, closedBy, now)
}

// caregiverEarningLedgerAdapter exposes the settlement 应得账本 to the 接单端收益 view through
// orderapp.EarningLedger (PRE-28): the caregiver screen reports caregiver_earnings rows, so it shows
// the accrual snapshot — platformFee/net as booked, plus deducted/available_at and the FROZEN/SETTLED
// state — instead of recomputing base × the live rate. Field-for-field copy; the two structs exist
// because modules must not import each other's application layer (AGENTS.md §3.1).
type caregiverEarningLedgerAdapter struct {
	svc *settlementapp.Service
}

func (a *caregiverEarningLedgerAdapter) CaregiverEarnings(
	ctx context.Context, caregiverID string, from, to int64, limit int,
) ([]orderapp.LedgerEarning, error) {
	rows, err := a.svc.CaregiverEarnings(ctx, caregiverID, from, to, limit)
	if err != nil {
		return nil, err
	}
	out := make([]orderapp.LedgerEarning, 0, len(rows))
	for _, e := range rows {
		out = append(out, orderapp.LedgerEarning{
			ID: e.ID, OrderID: e.OrderID, OrderNo: e.OrderNo, SkuName: e.SkuName,
			Category: e.Category, ItemName: e.ItemName, PatientName: e.PatientName,
			Status: e.Status, FrozenReason: e.FrozenReason,
			CompletedAt: e.CompletedAt, AvailableAt: e.AvailableAt, PaidAt: e.PaidAt,
			GrossCents: e.GrossCents, PlatformFeeCents: e.PlatformFeeCents,
			NetCents: e.NetCents, DeductedCents: e.DeductedCents, PayableCents: e.PayableCents,
			OrderPaidCents: e.OrderPaidCents, RefundedCents: e.RefundedCents,
		})
	}
	return out, nil
}

// expiryAuditRecorder adapts the caregiver expiry scan (T7/PRE-32) to the audit module: one
// CAREGIVER_CREDENTIAL_EXPIRED / PARTNER_LICENSE_EXPIRED entry per newly-expired compliance row,
// written with the SYSTEM sys.expire actor (写入时快照; never via HTTP, AGENTS §6).
type expiryAuditRecorder struct{ audit *auditapp.Service }

func (r *expiryAuditRecorder) RecordExpired(ctx context.Context, item caregiverapp.ExpiringItem, action, requestID string, now int64) error {
	return r.audit.Record(ctx, auditapp.Entry{
		Actor:     actor.System(actor.SysExpire),
		Action:    action,
		Resource:  strings.ToLower(item.Source),
		ResourceID: item.OwnerID + ":" + item.Type,
		CountyID:  item.CountyID,
		RequestID: requestID,
		Detail: map[string]any{
			"source": item.Source, "ownerType": item.OwnerType, "ownerId": item.OwnerID,
			"ownerName": item.OwnerName, "type": item.Type, "expiresAt": item.ExpiresAt,
		},
	})
}
