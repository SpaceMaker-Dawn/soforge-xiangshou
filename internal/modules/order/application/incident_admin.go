package application

import (
	"context"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// CompletionHook is invoked after an order first reaches COMPLETED (customer confirm / force complete).
type CompletionHook interface {
	OnOrderCompleted(ctx context.Context, orderID string) error
}

func (s *CustomerService) SetCompletionHook(h CompletionHook) { s.completionHook = h }
func (s *DispatchService) SetCompletionHook(h CompletionHook) { s.completionHook = h }

func runCompletionHook(ctx context.Context, hook CompletionHook, orderID string) {
	if hook == nil {
		return
	}
	if err := hook.OnOrderCompleted(ctx, orderID); err != nil {
		log.Printf("[settlement] accrue order=%s failed: %v", orderID, err)
	}
}

type IncidentAdminFilter struct {
	CountyID string
	Status   string
	Severity string
	OrderID  string
	Cursor   string
	Limit    int
}

type AdminIncidentItem struct {
	ID           string `json:"id"`
	OrderID      string `json:"orderId"`
	OrderNo      string `json:"orderNo"`
	PatientName  string `json:"patientName"`
	SkuName      string `json:"skuName"`
	CaregiverName string `json:"caregiverName"`
	Type         string `json:"type"`
	Severity     string `json:"severity"`
	Description  string `json:"description"`
	Status       string `json:"status"`
	Sos          bool   `json:"sos"`
	FrozenCents  int64  `json:"frozenCents"`
	CreatedAt    int64  `json:"createdAt"`
	ClosedAt     int64  `json:"closedAt"`
	CloseResult  string `json:"closeResult"`
	CountyID     string `json:"countyId"`
}

type AdminIncidentDetail struct {
	AdminIncidentItem
	Resolution    string `json:"resolution"`
	ClosedBy      string `json:"closedBy"`
	DeductCents   int64  `json:"deductCents"`
	ReporterType  string `json:"reporterType"`
	EarningStatus string `json:"earningStatus"`
	NetCents      int64  `json:"netCents"`
	DeductedCents int64  `json:"deductedCents"`
}

type AdminIncidentList struct {
	Items      []AdminIncidentItem `json:"items"`
	NextCursor string              `json:"nextCursor"`
	HasMore    bool                `json:"hasMore"`
}

type AdminIncidentRepo interface {
	List(ctx context.Context, f IncidentAdminFilter) ([]AdminIncidentItem, string, bool, error)
	Get(ctx context.Context, id string) (*AdminIncidentDetail, error)
	StartInvestigate(ctx context.Context, id string, now int64) (bool, error)
	Close(ctx context.Context, id, closedBy, resolution, result string, deductCents, now int64) (bool, error)
	// Reopen undoes a Close that this request won, but only while the ticket still carries that
	// closure stamp (review M6: 裁决与落款同成同败).
	Reopen(ctx context.Context, id, closedBy string, now int64) (bool, error)
}

type IncidentReleaser interface {
	ReleaseForIncident(ctx context.Context, orderID, result string, deductCents int64, incidentID string) error
}

type AdminIncidentService struct {
	repo     AdminIncidentRepo
	audit    AuditRecorder
	releaser IncidentReleaser
	now      func() int64
}

func NewAdminIncidentService(repo AdminIncidentRepo, audit AuditRecorder, releaser IncidentReleaser) *AdminIncidentService {
	return &AdminIncidentService{repo: repo, audit: audit, releaser: releaser, now: clock.NowMillis}
}

func (s *AdminIncidentService) List(ctx context.Context, p httptransport.Principal, f IncidentAdminFilter) (*AdminIncidentList, error) {
	scope, err := httptransport.ResolveCountyScope(p, f.CountyID)
	if err != nil {
		return nil, err
	}
	f.CountyID = scope
	if f.Limit <= 0 {
		f.Limit = 50
	}
	if f.Limit > 100 {
		f.Limit = 100
	}
	f.Status = strings.ToUpper(strings.TrimSpace(f.Status))
	if f.Status != "" && f.Status != "OPEN" && f.Status != "INVESTIGATING" && f.Status != "CLOSED" {
		return nil, errs.Validation("工单状态不合法", nil)
	}
	rows, next, more, err := s.repo.List(ctx, f)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []AdminIncidentItem{}
	}
	return &AdminIncidentList{Items: rows, NextCursor: next, HasMore: more}, nil
}

func (s *AdminIncidentService) visible(ctx context.Context, p httptransport.Principal, id string) (*AdminIncidentDetail, error) {
	scope, err := httptransport.ResolveCountyScope(p, "")
	if err != nil {
		return nil, err
	}
	row, err := s.repo.Get(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("事故工单不存在")
	}
	if scope != "" && row.CountyID != scope {
		return nil, errs.Forbidden(errs.CodeForbidden, "无权访问其他县区的数据")
	}
	return row, nil
}

func (s *AdminIncidentService) Detail(ctx context.Context, p httptransport.Principal, id string) (*AdminIncidentDetail, error) {
	return s.visible(ctx, p, id)
}

func (s *AdminIncidentService) Investigate(ctx context.Context, p httptransport.Principal, id, note string, meta RequestMeta) (*AdminIncidentDetail, error) {
	cur, err := s.visible(ctx, p, id)
	if err != nil {
		return nil, err
	}
	if cur.Status != "OPEN" {
		return nil, errs.New(errs.CodeIncidentStateInvalid, http.StatusConflict, "仅待受理的工单可以受理调查", nil)
	}
	ok, err := s.repo.StartInvestigate(ctx, cur.ID, s.now())
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errs.New(errs.CodeIncidentStateInvalid, http.StatusConflict, "工单状态已变化，请刷新后重试", nil)
	}
	if s.audit != nil {
		_ = s.audit.Record(ctx, AuditEntry{
			Actor: staffActor(p), Action: "INCIDENT_INVESTIGATE", Resource: "incident", ResourceID: cur.ID,
			CountyID: cur.CountyID, RequestID: meta.RequestID, IP: meta.IP,
			Detail: map[string]any{"incidentId": cur.ID, "fromStatus": "OPEN", "toStatus": "INVESTIGATING", "noteRunes": utf8.RuneCountInString(strings.TrimSpace(note))},
		})
	}
	return s.repo.Get(ctx, cur.ID)
}

type IncidentCloseInput struct {
	Resolution  string `json:"resolution"`
	Result      string `json:"result"`
	DeductCents int64  `json:"deductCents"`
	Reason      string `json:"reason"`
}

func (s *AdminIncidentService) Close(ctx context.Context, p httptransport.Principal, id string, in IncidentCloseInput, meta RequestMeta) (*AdminIncidentDetail, error) {
	cur, err := s.visible(ctx, p, id)
	if err != nil {
		return nil, err
	}
	if cur.Status != "INVESTIGATING" {
		return nil, errs.New(errs.CodeIncidentStateInvalid, http.StatusConflict, "仅调查中的工单可以结案（待受理工单请先受理）", nil)
	}
	resolution := strings.TrimSpace(in.Resolution)
	if utf8.RuneCountInString(resolution) < 2 {
		return nil, errs.Validation("请填写结案说明（至少 2 个字）", nil)
	}
	if utf8.RuneCountInString(resolution) > 1000 {
		return nil, errs.Validation("结案说明过长（最多 1000 字）", nil)
	}
	result := strings.ToUpper(strings.TrimSpace(in.Result))
	if result != "UNFREEZE" && result != "DEDUCT" {
		return nil, errs.Validation("结案处理结果不合法（UNFREEZE / DEDUCT）", nil)
	}
	deduct := int64(0)
	if result == "DEDUCT" {
		deduct = in.DeductCents
		if deduct <= 0 || deduct > cur.FrozenCents {
			return nil, errs.Validation("扣减金额必须大于 0 且不超过冻结金额", map[string]any{"fields": []map[string]string{{"field": "deductCents", "reason": "out of range"}}})
		}
	}
	// Review M6: the close is the adjudication, so it has to win its conditional gate BEFORE any money
	// moves. Releasing first let two concurrent closes both drive ReleaseForIncident (the second one only
	// discovered the ticket was closed after the earning had already been deducted), which breaks the
	//「裁决与落款同成同败」 rule in docs/API契约与接口清单.md.
	ok, err := s.repo.Close(ctx, cur.ID, p.UserID, resolution, result, deduct, s.now())
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errs.New(errs.CodeIncidentStateInvalid, http.StatusConflict, "工单状态已变化，请刷新后重试", nil)
	}
	if s.releaser != nil {
		if err := s.releaser.ReleaseForIncident(ctx, cur.OrderID, result, deduct, cur.ID); err != nil {
			// The release owns its transaction and rolled back, so the ledger never moved. Drop the
			// verdict again under the same conditional discipline; if that also fails the operator has to
			// re-adjudicate, which is reported by the original error below.
			if _, rerr := s.repo.Reopen(ctx, cur.ID, p.UserID, s.now()); rerr != nil {
				log.Printf("[incident] release failed and the close could not be reverted incident=%s: %v", cur.ID, rerr)
			}
			return nil, err
		}
	}
	if s.audit != nil {
		_ = s.audit.Record(ctx, AuditEntry{
			Actor: staffActor(p), Action: "INCIDENT_CLOSE", Resource: "incident", ResourceID: cur.ID,
			CountyID: cur.CountyID, RequestID: meta.RequestID, IP: meta.IP,
			Detail: map[string]any{"incidentId": cur.ID, "result": result, "deductCents": deduct, "resolutionRunes": utf8.RuneCountInString(resolution)},
		})
	}
	return s.repo.Get(ctx, cur.ID)
}
