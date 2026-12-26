package application

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	httptransport "guard-care/internal/shared/transport/http"
)

type RequestMeta struct {
	IP        string
	RequestID string
}

type AuditEntry struct {
	Actor      actor.Actor
	Action     string
	Resource   string
	ResourceID string
	CountyID   string
	RequestID  string
	IP         string
	Detail     map[string]any
}

type AuditRecorder interface {
	Record(ctx context.Context, entry AuditEntry) error
}

type PriceBookItem struct {
	SkuCode    string   `json:"skuCode"`
	SkuName    string   `json:"skuName,omitempty"`
	PriceCents int64    `json:"priceCents"`
	Included   []string `json:"included"`
	Excluded   []string `json:"excluded"`
}

type SurchargeRule struct {
	Type       string         `json:"type"`
	ValueBps   int            `json:"valueBps"`
	FlatCents  int64          `json:"flatCents"`
	Config     map[string]any `json:"config"`
}

type PriceBookRow struct {
	ID            string `json:"id"`
	CountyID      string `json:"countyId"`
	CountyName    string `json:"countyName,omitempty"`
	Version       string `json:"version"`
	Status        string `json:"status"`
	EffectiveFrom int64  `json:"effectiveFrom"`
	PublishedAt   int64  `json:"publishedAt"`
	ItemCount     int    `json:"itemCount"`
	CreatedAt     int64  `json:"createdAt"`
	UpdatedAt     int64  `json:"updatedAt"`
}

type PriceBookDetail struct {
	PriceBookRow
	Items []PriceBookItem `json:"items"`
	Rules []SurchargeRule `json:"surchargeRules"`
}

type PriceBookList struct {
	Items      []PriceBookRow   `json:"items"`
	ActiveSKUs []PriceBookItem  `json:"activeSkus"`
	NextCursor string           `json:"nextCursor"`
	HasMore    bool             `json:"hasMore"`
}

type PriceBookInput struct {
	CountyID      string          `json:"countyId"`
	Version       string          `json:"version"`
	EffectiveFrom int64           `json:"effectiveFrom"`
	Items         []PriceBookItem `json:"items"`
	Rules         []SurchargeRule `json:"surchargeRules"`
}

type PriceBookRepo interface {
	ListPriceBooks(ctx context.Context, countyID, status, cursor string, limit int) ([]PriceBookRow, string, bool, error)
	GetPriceBook(ctx context.Context, id string) (*PriceBookDetail, error)
	ActiveSKUs(ctx context.Context) ([]PriceBookItem, error)
	CountyExists(ctx context.Context, countyID string) (bool, error)
	CreatePriceBook(ctx context.Context, row *PriceBookRow, items []PriceBookItem, rules []SurchargeRule) error
	UpdatePriceBook(ctx context.Context, row *PriceBookDetail) error
	PublishPriceBook(ctx context.Context, id string, now int64) (archivedVersion string, err error)
	VersionExists(ctx context.Context, countyID, version, excludeID string) (bool, error)
}

var priceBookVersionRe = regexp.MustCompile(`^v\d{4}\.\d{2}$`)

var validRuleTypes = map[string]bool{
	"NIGHT_EMERGENCY": true, "HOLIDAY": true, "OVERTIME": true, "CROSS_COUNTY": true,
}

type PriceBookService struct {
	repo  PriceBookRepo
	audit AuditRecorder
	now   func() int64
}

func NewPriceBookService(repo PriceBookRepo, audit AuditRecorder) *PriceBookService {
	return &PriceBookService{repo: repo, audit: audit, now: clock.NowMillis}
}

func pbValidation(message, field, reason string) error {
	return errs.New(errs.CodeValidation, http.StatusUnprocessableEntity, message, map[string]any{
		"fields": []map[string]string{{"field": field, "reason": reason}},
	})
}

func (s *PriceBookService) List(ctx context.Context, p httptransport.Principal, countyID, status, cursor string, limit int) (*PriceBookList, error) {
	scope, err := httptransport.ResolveCountyScope(p, countyID)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	status = strings.ToUpper(strings.TrimSpace(status))
	if status != "" && status != "DRAFT" && status != "PUBLISHED" && status != "ARCHIVED" {
		return nil, pbValidation("状态不合法", "status", "unknown status")
	}
	rows, next, more, err := s.repo.ListPriceBooks(ctx, scope, status, cursor, limit)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []PriceBookRow{}
	}
	skus, err := s.repo.ActiveSKUs(ctx)
	if err != nil {
		return nil, err
	}
	if skus == nil {
		skus = []PriceBookItem{}
	}
	return &PriceBookList{Items: rows, ActiveSKUs: skus, NextCursor: next, HasMore: more}, nil
}

func (s *PriceBookService) visible(ctx context.Context, p httptransport.Principal, id string) (*PriceBookDetail, error) {
	scope, err := httptransport.ResolveCountyScope(p, "")
	if err != nil {
		return nil, err
	}
	row, err := s.repo.GetPriceBook(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("价目表不存在")
	}
	if scope != "" && row.CountyID != scope {
		return nil, errs.Forbidden(errs.CodeForbidden, "无权访问其他县区的数据")
	}
	return row, nil
}

func (s *PriceBookService) Detail(ctx context.Context, p httptransport.Principal, id string) (*PriceBookDetail, error) {
	return s.visible(ctx, p, id)
}

func (s *PriceBookService) validateInput(ctx context.Context, in *PriceBookInput, requireCounty bool) error {
	in.Version = strings.TrimSpace(in.Version)
	if !priceBookVersionRe.MatchString(in.Version) {
		return pbValidation("版本号格式应为 vYYYY.MM（如 v2026.12）", "version", "invalid format")
	}
	if in.EffectiveFrom <= 0 {
		return pbValidation("请填写生效时间", "effectiveFrom", "required")
	}
	if len(in.Items) == 0 {
		return pbValidation("价目表至少包含一个服务价格", "items", "required")
	}
	active, err := s.repo.ActiveSKUs(ctx)
	if err != nil {
		return err
	}
	activeSet := make(map[string]bool, len(active))
	for _, a := range active {
		activeSet[a.SkuCode] = true
	}
	seen := make(map[string]bool, len(in.Items))
	for i := range in.Items {
		it := &in.Items[i]
		it.SkuCode = strings.ToUpper(strings.TrimSpace(it.SkuCode))
		if !activeSet[it.SkuCode] {
			return pbValidation("包含未上架或不存在的 SKU："+it.SkuCode, "items", "unknown sku")
		}
		if seen[it.SkuCode] {
			return pbValidation("SKU 重复："+it.SkuCode, "items", "duplicate sku")
		}
		seen[it.SkuCode] = true
		if it.PriceCents <= 0 {
			return pbValidation("服务价格必须大于 0（单位：分）", "items", "price must be positive")
		}
		if it.Included == nil {
			it.Included = []string{}
		}
		if it.Excluded == nil {
			it.Excluded = []string{}
		}
	}
	for _, sku := range active {
		if !seen[sku.SkuCode] {
			return pbValidation("草稿必须覆盖全部上架 SKU，缺少："+sku.SkuCode, "items", "missing sku")
		}
	}
	ruleSeen := map[string]bool{}
	for i := range in.Rules {
		r := &in.Rules[i]
		r.Type = strings.ToUpper(strings.TrimSpace(r.Type))
		if !validRuleTypes[r.Type] {
			return pbValidation("不支持的加价规则类型："+r.Type, "surchargeRules", "unknown type")
		}
		if ruleSeen[r.Type] {
			return pbValidation("加价规则类型重复："+r.Type, "surchargeRules", "duplicate type")
		}
		ruleSeen[r.Type] = true
		if r.ValueBps < 0 || r.ValueBps > 10000 || r.FlatCents < 0 {
			return pbValidation("加价规则数值不合法", "surchargeRules", "invalid value")
		}
		if r.Config == nil {
			r.Config = map[string]any{}
		}
	}
	return nil
}

func staffActor(p httptransport.Principal) actor.Actor {
	return actor.Actor{Type: actor.TypeStaff, ID: p.UserID, Name: p.Name, RoleCode: p.RoleCode, CountyID: p.CountyID, Channel: "admin"}
}

func (s *PriceBookService) Create(ctx context.Context, p httptransport.Principal, in PriceBookInput, meta RequestMeta) (*PriceBookDetail, error) {
	scope, err := httptransport.ResolveCountyScope(p, in.CountyID)
	if err != nil {
		return nil, err
	}
	if scope == "" {
		return nil, pbValidation("请选择所属县区", "countyId", "required")
	}
	exists, err := s.repo.CountyExists(ctx, scope)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, pbValidation("县区不存在", "countyId", "unknown county")
	}
	in.CountyID = scope
	if err := s.validateInput(ctx, &in, true); err != nil {
		return nil, err
	}
	dup, err := s.repo.VersionExists(ctx, scope, in.Version, "")
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, errs.Conflict("该县区已存在同版本号价目表")
	}
	now := s.now()
	row := &PriceBookRow{
		ID: id.New(), CountyID: scope, Version: in.Version, Status: "DRAFT",
		EffectiveFrom: in.EffectiveFrom, CreatedAt: now, UpdatedAt: now, ItemCount: len(in.Items),
	}
	if err := s.repo.CreatePriceBook(ctx, row, in.Items, in.Rules); err != nil {
		if errs.IsUniqueViolation(err) {
			return nil, errs.Conflict("该县区已存在同版本号价目表")
		}
		return nil, err
	}
	s.record(ctx, p, "PRICE_BOOK_CREATE", row.ID, scope, map[string]any{
		"countyId": scope, "version": row.Version, "itemCount": len(in.Items), "ruleCount": len(in.Rules),
	}, meta)
	return s.repo.GetPriceBook(ctx, row.ID)
}

func (s *PriceBookService) Update(ctx context.Context, p httptransport.Principal, bookID string, in PriceBookInput, meta RequestMeta) (*PriceBookDetail, error) {
	cur, err := s.visible(ctx, p, bookID)
	if err != nil {
		return nil, err
	}
	if cur.Status != "DRAFT" {
		return nil, errs.New(errs.CodePriceBookStateInvalid, http.StatusConflict, "仅草稿状态的价目表可编辑", nil)
	}
	if requested := strings.TrimSpace(in.CountyID); requested != "" && requested != cur.CountyID {
		return nil, pbValidation("价目表所属县区不可改动", "countyId", "immutable")
	}
	in.CountyID = cur.CountyID
	in.Version = cur.Version // version immutable after creation
	if err := s.validateInput(ctx, &in, false); err != nil {
		return nil, err
	}
	cur.EffectiveFrom = in.EffectiveFrom
	cur.Items = in.Items
	cur.Rules = in.Rules
	cur.ItemCount = len(in.Items)
	cur.UpdatedAt = s.now()
	if err := s.repo.UpdatePriceBook(ctx, cur); err != nil {
		return nil, err
	}
	s.record(ctx, p, "PRICE_BOOK_UPDATE", cur.ID, cur.CountyID, map[string]any{
		"version": cur.Version, "changedFields": []string{"effectiveFrom", "items", "surchargeRules"},
	}, meta)
	return s.repo.GetPriceBook(ctx, cur.ID)
}

func (s *PriceBookService) Publish(ctx context.Context, p httptransport.Principal, bookID string, meta RequestMeta) (*PriceBookDetail, error) {
	cur, err := s.visible(ctx, p, bookID)
	if err != nil {
		return nil, err
	}
	if cur.Status != "DRAFT" {
		return nil, errs.New(errs.CodePriceBookStateInvalid, http.StatusConflict, "仅草稿状态的价目表可发布", nil)
	}
	now := s.now()
	if cur.EffectiveFrom > now {
		return nil, pbValidation("生效时间不能晚于当前时间（发布即生效）", "effectiveFrom", "must not be in the future")
	}
	if len(cur.Items) == 0 {
		return nil, pbValidation("价目表内容为空，不能发布", "items", "required")
	}
	archived, err := s.repo.PublishPriceBook(ctx, cur.ID, now)
	if err != nil {
		if errors.Is(err, ErrPriceBookNotDraft) {
			return nil, errs.New(errs.CodePriceBookStateInvalid, http.StatusConflict, "价目表状态已变化，请刷新后重试", nil)
		}
		return nil, err
	}
	s.record(ctx, p, "PRICE_BOOK_PUBLISH", cur.ID, cur.CountyID, map[string]any{
		"countyId": cur.CountyID, "version": cur.Version, "archivedVersion": archived,
	}, meta)
	return s.repo.GetPriceBook(ctx, cur.ID)
}

func (s *PriceBookService) record(ctx context.Context, p httptransport.Principal, action, resourceID, countyID string, detail map[string]any, meta RequestMeta) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, AuditEntry{
		Actor: staffActor(p), Action: action, Resource: "price_book", ResourceID: resourceID,
		CountyID: countyID, RequestID: meta.RequestID, IP: meta.IP, Detail: detail,
	})
}

var ErrPriceBookNotDraft = errors.New("price book is no longer draft")
