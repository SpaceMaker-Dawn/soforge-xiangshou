package application

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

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

type TemplateItem struct {
	ID            string `json:"id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Version       string `json:"version"`
	Scene         string `json:"scene"`
	Content       string `json:"content"`
	FileID        string `json:"fileId,omitempty"`
	Status        string `json:"status"`
	EffectiveFrom int64  `json:"effectiveFrom"`
	PublishedAt   int64  `json:"publishedAt"`
	PublishedBy   string `json:"publishedByName"`
	SignedCount   int64  `json:"signedCount"`
	CreatedAt     int64  `json:"createdAt"`
	UpdatedAt     int64  `json:"updatedAt"`
}

type TemplateList struct {
	Items []TemplateItem `json:"items"`
}

type TemplateInput struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Scene   string `json:"scene"`
	Content string `json:"content"`
}

type Repo interface {
	List(ctx context.Context, code, status string) ([]TemplateItem, error)
	Get(ctx context.Context, id string) (*TemplateItem, error)
	VersionExists(ctx context.Context, code, version, excludeID string) (bool, error)
	Insert(ctx context.Context, row *TemplateItem) error
	UpdateDraft(ctx context.Context, row *TemplateItem) (bool, error)
	Publish(ctx context.Context, id, publishedBy string, now int64) (archivedVersion string, ok bool, err error)
}

type Service struct {
	repo  Repo
	audit AuditRecorder
	now   func() int64
}

func NewService(repo Repo, audit AuditRecorder) *Service {
	return &Service{repo: repo, audit: audit, now: clock.NowMillis}
}

var templateCodes = map[string]bool{
	"SERVICE_CONTRACT": true, "RISK_NOTICE": true, "PRIVACY_SENSITIVE_CONSENT": true, "AUTHORIZATION": true,
}

var versionRe = regexp.MustCompile(`^v\d{4}-\d{2}$`)

var bannedWords = []string{"治疗", "疗效", "包好", "包挂号", "专家号保底", "替代医生"}

func checkBanned(content string) string {
	for _, w := range bannedWords {
		if strings.Contains(content, w) {
			return w
		}
	}
	return ""
}

func tplValidation(code int, status int, message, field, reason string) error {
	return errs.New(code, status, message, map[string]any{
		"fields": []map[string]string{{"field": field, "reason": reason}},
	})
}

func (s *Service) List(ctx context.Context, p httptransport.Principal, code, status string) (*TemplateList, error) {
	if _, err := httptransport.ResolveCountyScope(p, ""); err != nil {
		return nil, err
	}
	rows, err := s.repo.List(ctx, strings.ToUpper(strings.TrimSpace(code)), strings.ToUpper(strings.TrimSpace(status)))
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []TemplateItem{}
	}
	return &TemplateList{Items: rows}, nil
}

func (s *Service) Detail(ctx context.Context, p httptransport.Principal, id string) (*TemplateItem, error) {
	if _, err := httptransport.ResolveCountyScope(p, ""); err != nil {
		return nil, err
	}
	row, err := s.repo.Get(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("模板不存在")
	}
	return row, nil
}

func (s *Service) Create(ctx context.Context, p httptransport.Principal, in TemplateInput, meta RequestMeta) (*TemplateItem, error) {
	if _, err := httptransport.ResolveCountyScope(p, ""); err != nil {
		return nil, err
	}
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	if !templateCodes[code] {
		return nil, tplValidation(errs.CodeValidation, http.StatusUnprocessableEntity, "模板编码不合法", "code", "invalid")
	}
	version := strings.TrimSpace(in.Version)
	if !versionRe.MatchString(version) {
		return nil, tplValidation(errs.CodeValidation, http.StatusUnprocessableEntity, "版本号格式应为 vYYYY-MM（如 v2026-12）", "version", "invalid format")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 128 {
		return nil, tplValidation(errs.CodeValidation, http.StatusUnprocessableEntity, "请填写模板名称（最多 128 字）", "name", "required")
	}
	if w := checkBanned(in.Content); w != "" {
		return nil, tplValidation(errs.CodeContractTemplateContent, http.StatusUnprocessableEntity, "模板正文含禁用词「"+w+"」，请修改后再提交", "content", "banned word")
	}
	dup, err := s.repo.VersionExists(ctx, code, version, "")
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, errs.Conflict("该模板已存在同版本号")
	}
	now := s.now()
	row := &TemplateItem{
		ID: id.New(), Code: code, Name: name, Version: version, Scene: strings.TrimSpace(in.Scene),
		Content: in.Content, Status: "DRAFT", CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.Insert(ctx, row); err != nil {
		if errs.IsUniqueViolation(err) {
			return nil, errs.Conflict("该模板已存在同版本号")
		}
		return nil, err
	}
	s.record(ctx, p, "CONTRACT_TEMPLATE_CREATE", row.ID, map[string]any{"code": code, "version": version}, meta)
	return s.repo.Get(ctx, row.ID)
}

func (s *Service) Update(ctx context.Context, p httptransport.Principal, id string, in TemplateInput, meta RequestMeta) (*TemplateItem, error) {
	if _, err := httptransport.ResolveCountyScope(p, ""); err != nil {
		return nil, err
	}
	cur, err := s.repo.Get(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, errs.NotFound("模板不存在")
	}
	if cur.Status != "DRAFT" {
		return nil, errs.New(errs.CodeContractTemplateState, http.StatusConflict, "仅草稿状态的模板可编辑", nil)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 128 {
		return nil, tplValidation(errs.CodeValidation, http.StatusUnprocessableEntity, "请填写模板名称（最多 128 字）", "name", "required")
	}
	if w := checkBanned(in.Content); w != "" {
		return nil, tplValidation(errs.CodeContractTemplateContent, http.StatusUnprocessableEntity, "模板正文含禁用词「"+w+"」，请修改后再提交", "content", "banned word")
	}
	cur.Name = name
	cur.Scene = strings.TrimSpace(in.Scene)
	cur.Content = in.Content
	cur.UpdatedAt = s.now()
	ok, err := s.repo.UpdateDraft(ctx, cur)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errs.New(errs.CodeContractTemplateState, http.StatusConflict, "模板状态已变化，请刷新后重试", nil)
	}
	s.record(ctx, p, "CONTRACT_TEMPLATE_UPDATE", cur.ID, map[string]any{"code": cur.Code, "version": cur.Version, "changedFields": []string{"name", "scene", "content"}}, meta)
	return s.repo.Get(ctx, cur.ID)
}

func (s *Service) Publish(ctx context.Context, p httptransport.Principal, id string, meta RequestMeta) (*TemplateItem, error) {
	if _, err := httptransport.ResolveCountyScope(p, ""); err != nil {
		return nil, err
	}
	cur, err := s.repo.Get(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, errs.NotFound("模板不存在")
	}
	if cur.Status != "DRAFT" {
		return nil, errs.New(errs.CodeContractTemplateState, http.StatusConflict, "仅草稿状态的模板可发布", nil)
	}
	if strings.TrimSpace(cur.Content) == "" {
		return nil, tplValidation(errs.CodeContractTemplateContent, http.StatusUnprocessableEntity, "模板正文不能为空", "content", "required")
	}
	if w := checkBanned(cur.Content); w != "" {
		return nil, tplValidation(errs.CodeContractTemplateContent, http.StatusUnprocessableEntity, "模板正文含禁用词「"+w+"」，不能发布", "content", "banned word")
	}
	archived, ok, err := s.repo.Publish(ctx, cur.ID, strings.TrimSpace(p.UserID), s.now())
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errs.New(errs.CodeContractTemplateState, http.StatusConflict, "模板状态已变化，请刷新后重试", nil)
	}
	s.record(ctx, p, "CONTRACT_TEMPLATE_PUBLISH", cur.ID, map[string]any{"code": cur.Code, "version": cur.Version, "archivedVersion": archived}, meta)
	return s.repo.Get(ctx, cur.ID)
}

func (s *Service) record(ctx context.Context, p httptransport.Principal, action, resourceID string, detail map[string]any, meta RequestMeta) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, AuditEntry{
		Actor: actor.Actor{Type: actor.TypeStaff, ID: p.UserID, Name: p.Name, RoleCode: p.RoleCode, CountyID: p.CountyID, Channel: "admin"},
		Action: action, Resource: "contract_template", ResourceID: resourceID,
		CountyID: p.CountyID, RequestID: meta.RequestID, IP: meta.IP, Detail: detail,
	})
}
