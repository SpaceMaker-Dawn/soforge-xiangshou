package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"guard-care/internal/modules/patient/domain"
	"guard-care/internal/shared/kernel/actor"
	appctx "guard-care/internal/shared/kernel/appctx"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
)

type RequestMeta struct {
	IP        string
	RequestID string
}

// AuditRecorder records patient_relations / PATIENT_SENSITIVE_UPDATE audit entries.
type AuditRecorder interface {
	Record(ctx context.Context, e AuditEntry) error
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

// DataAccessRecorder writes data_access_logs rows (one per sensitive reveal / update).
type DataAccessRecorder interface {
	RecordAccess(ctx context.Context, actorType, actorID, actorName, resource, resourceID, purpose string, fields []string) error
}

// SmsCodeSender sends and verifies patient-scene SMS codes (separate Redis namespace from login).
type SmsCodeSender interface {
	SendPatientCode(ctx context.Context, phoneHash, phone string, scene string) (code string, err error)
	VerifyPatientCode(ctx context.Context, phoneHash, scene, code string) bool
	DevEcho() bool
}

// Cipher encrypts the sensitive pack (AES-256-GCM, key domain from GC_PATIENT_ENC_KEY or dev fallback).
type Cipher interface {
	Encrypt(plain string) (string, error)
	Decrypt(enc string) (string, error)
	// PhoneHashFor hashes the caller's bound phone for SMS code namespaces; empty when unbound.
	PhoneHashFor(customerID string) string
}

// HospitalInfo is the directory projection used to validate defaultHospitalId.
type HospitalInfo struct {
	ID       string
	CountyID string
	Name     string
}

// HospitalChecker validates that a default hospital exists in the patient's county.
type HospitalChecker interface {
	HospitalCounty(ctx context.Context, hospitalID string) (countyID string, ok bool, err error)
}

type PatientCard struct {
	ID                string `json:"id"`
	NameMasked        string `json:"nameMasked"`
	RelationCode      string `json:"relationCode"`
	RelationLabel     string `json:"relationLabel"`
	RelationText      string `json:"relationText"`
	Gender            string `json:"gender"`
	Age               int    `json:"age"`
	CountyName        string `json:"countyName"`
	IsDefault         bool   `json:"isDefault"`
	MyRole            string `json:"myRole"`
	OwnerNameMasked   string `json:"ownerNameMasked,omitempty"`
	SharedMemberCount int    `json:"sharedMemberCount"`
	LastUsedAt        int64  `json:"lastUsedAt"`
}

type PatientListResult struct {
	Items []PatientCard `json:"items"`
}

type CreatePatientInput struct {
	Name              string `json:"name"`
	Gender            string `json:"gender"`
	BirthYear         int    `json:"birthYear"`
	RelationCode      string `json:"relationCode"`
	RelationLabel     string `json:"relationLabel"`
	CountyID          string `json:"countyId"`
	DefaultHospitalID string `json:"defaultHospitalId"`
	CareNote          string `json:"careNote"`
}

type UpdatePatientInput struct {
	Name              *string `json:"name"`
	Gender            *string `json:"gender"`
	BirthYear         *int    `json:"birthYear"`
	CountyID          *string `json:"countyId"`
	DefaultHospitalID *string `json:"defaultHospitalId"`
	CareNote          *string `json:"careNote"`
	RelationCode      *string `json:"relationCode"`
	RelationLabel     *string `json:"relationLabel"`
}

type PatientDetail struct {
	ID                string      `json:"id"`
	Name              string      `json:"name"`
	NameMasked        string      `json:"nameMasked"`
	Gender            string      `json:"gender"`
	BirthYear         int         `json:"birthYear"`
	Age               int         `json:"age"`
	CountyID          string      `json:"countyId"`
	CountyName        string      `json:"countyName"`
	DefaultHospitalID string      `json:"defaultHospitalId"`
	CareNote          string      `json:"careNote"`
	IsDefault         bool        `json:"isDefault"`
	MyRole            string      `json:"myRole"`
	Relation          RelationOut `json:"relation"`
	SensitiveMasked   SensitiveMasked `json:"sensitiveMasked"`
	Permissions       domain.Permissions `json:"permissions"`
}

type RelationOut struct {
	RelationCode  string `json:"relationCode"`
	RelationLabel string `json:"relationLabel"`
	RelationText  string `json:"relationText"`
}

type SensitiveMasked struct {
	IDCardMasked             string `json:"idCardMasked"`
	HasMedicalSummary        bool   `json:"hasMedicalSummary"`
	HasAllergyHistory        bool   `json:"hasAllergyHistory"`
	HasInfectiousDisease     bool   `json:"hasInfectiousDisease"`
	HasCognitiveImpairment   bool   `json:"hasCognitiveImpairment"`
	HasFallRisk              bool   `json:"hasFallRisk"`
	HasEmergencyContact      bool   `json:"hasEmergencyContact"`
}

type PatientDetailResult struct {
	Patient         PatientDetail       `json:"patient"`
	Relation        RelationOut         `json:"relation"`
	SensitiveMasked SensitiveMasked     `json:"sensitiveMasked"`
	Permissions     domain.Permissions  `json:"permissions"`
}

type MemberItem struct {
	MemberID      string `json:"memberId"`
	NameMasked    string `json:"nameMasked"`
	RelationCode  string `json:"relationCode"`
	RelationLabel string `json:"relationLabel"`
	RelationText  string `json:"relationText"`
	Role          string `json:"role"`
	JoinedAt      int64  `json:"joinedAt"`
}

type MemberListResult struct {
	Items []MemberItem `json:"items"`
}

type InvitationResult struct {
	Code      string `json:"code"`
	ExpiresAt int64  `json:"expiresAt"`
}

type AcceptInvitationInput struct {
	RelationCode  string `json:"relationCode"`
	RelationLabel string `json:"relationLabel"`
}

type AcceptInvitationResult struct {
	PatientID string `json:"patientId"`
	MyRole    string `json:"myRole"`
}

type SensitiveSmsInput struct {
	Scene string `json:"scene"`
}

type SensitiveSmsResult struct {
	Sent              bool   `json:"sent"`
	RetryAfterSeconds int    `json:"retryAfterSeconds"`
	DevCode           string `json:"devCode,omitempty"`
}

type RevealInput struct {
	Code string `json:"code"`
}

type SensitiveRevealResult struct {
	IDCardNo              string `json:"idCardNo"`
	MedicalSummary        string `json:"medicalSummary"`
	AllergyHistory        string `json:"allergyHistory"`
	InfectiousDisease     string `json:"infectiousDisease"`
	CognitiveImpairment   string `json:"cognitiveImpairment"`
	FallRisk              string `json:"fallRisk"`
	EmergencyContactName  string `json:"emergencyContactName"`
	EmergencyContactPhone string `json:"emergencyContactPhone"`
}

type SensitiveUpdateInput struct {
	Code                  string `json:"code"`
	IDCardNo              string `json:"idCardNo"`
	MedicalSummary        string `json:"medicalSummary"`
	AllergyHistory        string `json:"allergyHistory"`
	InfectiousDisease     string `json:"infectiousDisease"`
	CognitiveImpairment   string `json:"cognitiveImpairment"`
	FallRisk              string `json:"fallRisk"`
	EmergencyContactName  string `json:"emergencyContactName"`
	EmergencyContactPhone string `json:"emergencyContactPhone"`
}

type SensitiveUpdateResult struct {
	Fields []string `json:"fields"`
}



// Service implements the /api/v1/app/patients* use cases (docs/API契约与接口清单.md §2.3.1).
type Service struct {
	repo     domain.Repository
	audit    AuditRecorder
	dataLog  DataAccessRecorder
	sms      SmsCodeSender
	cipher   Cipher
	hospitals HospitalChecker
	now      func() int64
}

func NewService(repo domain.Repository, audit AuditRecorder, dataLog DataAccessRecorder, sms SmsCodeSender, cipher Cipher, hospitals HospitalChecker) *Service {
	return &Service{repo: repo, audit: audit, dataLog: dataLog, sms: sms, cipher: cipher, hospitals: hospitals, now: clock.NowMillis}
}

func validationField(message, field, reason string) error {
	return errs.Validation(message, map[string]any{"fields": []map[string]string{{"field": field, "reason": reason}}})
}

// requireMember resolves the caller's customers row and ACTIVE relation on the patient.
// Non-members and missing patients answer the same 40400 so membership cannot be probed.
func (s *Service) requireMember(ctx context.Context, p appctx.Principal, patientID string) (*domain.CustomerRef, *domain.Patient, *domain.Relation, error) {
	cust, err := s.repo.EnsureCustomer(ctx, p.UserID, s.now())
	if err != nil {
		return nil, nil, nil, err
	}
	patient, err := s.repo.GetPatient(ctx, strings.TrimSpace(patientID))
	if err != nil {
		return nil, nil, nil, err
	}
	if patient == nil {
		return nil, nil, nil, errs.NotFound("被服务人档案不存在")
	}
	rel, err := s.repo.GetRelation(ctx, patient.ID, cust.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	if !rel.IsActive() {
		return nil, nil, nil, errs.NotFound("被服务人档案不存在")
	}
	return cust, patient, rel, nil
}

// requireOwner is requireMember plus the OWNER role check (40300 for other members).
func (s *Service) requireOwner(ctx context.Context, p appctx.Principal, patientID string) (*domain.CustomerRef, *domain.Patient, *domain.Relation, error) {
	cust, patient, rel, err := s.requireMember(ctx, p, patientID)
	if err != nil {
		return nil, nil, nil, err
	}
	if rel.Role != domain.RoleOwner {
		return nil, nil, nil, errs.Forbidden(errs.CodeForbidden, "仅创建者可执行该操作")
	}
	return cust, patient, rel, nil
}

func (s *Service) auditRecord(ctx context.Context, p appctx.Principal, action, resourceID string, countyID string, detail map[string]any, meta RequestMeta) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, AuditEntry{
		Actor: actor.Actor{Type: actor.TypeCustomer, ID: p.UserID, Name: p.Name, RoleCode: "customer", Channel: "app"},
		Action: action, Resource: "patient", ResourceID: resourceID, CountyID: countyID,
		RequestID: meta.RequestID, IP: meta.IP, Detail: detail,
	})
}

func (s *Service) List(ctx context.Context, p appctx.Principal) (*PatientListResult, error) {
	cust, err := s.repo.EnsureCustomer(ctx, p.UserID, s.now())
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListVisible(ctx, cust.ID, s.now())
	if err != nil {
		return nil, err
	}
	now := s.now()
	items := make([]PatientCard, 0, len(rows))
	for _, r := range rows {
		card := PatientCard{
			ID: r.ID, NameMasked: domain.MaskName(r.Name), RelationCode: r.RelationCode,
			RelationLabel: r.RelationLabel, RelationText: domain.RelationText(r.RelationCode, r.RelationLabel),
			Gender: r.Gender, Age: domain.Age(r.BirthYear, now), CountyName: r.CountyName,
			IsDefault: r.IsDefault, MyRole: r.MyRole, SharedMemberCount: r.SharedMemberCount, LastUsedAt: r.LastUsedAt,
		}
		if r.MyRole != domain.RoleOwner {
			card.OwnerNameMasked = domain.MaskName(r.OwnerName)
		}
		items = append(items, card)
	}
	return &PatientListResult{Items: items}, nil
}

func (s *Service) Create(ctx context.Context, p appctx.Principal, in CreatePatientInput, meta RequestMeta) (*PatientDetailResult, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return nil, validationField("请填写被服务人姓名（最多 64 字）", "name", "required or too long")
	}
	gender, ok := normalizeGender(in.Gender)
	if !ok {
		return nil, validationField("性别不合法", "gender", "invalid")
	}
	/*
		birthYear range check
	*/
	if in.BirthYear <= 0 || in.BirthYear > time.UnixMilli(s.now()).In(time.FixedZone("CST", 8*3600)).Year() {
		return nil, validationField("请填写正确的出生年份", "birthYear", "invalid")
	}
	relCode, ok := domain.ParseRelationCode(in.RelationCode)
	if !ok {
		return nil, validationField("与委托人的关系不合法", "relationCode", "invalid")
	}
	relLabel := strings.TrimSpace(in.RelationLabel)
	if utf8.RuneCountInString(relLabel) > 32 {
		return nil, validationField("关系称谓过长（最多 32 字）", "relationLabel", "too long")
	}
	countyID := strings.TrimSpace(in.CountyID)
	if countyID == "" {
		return nil, validationField("请选择所在县区", "countyId", "required")
	}
	countyName, err := s.repo.CountyName(ctx, countyID)
	if err != nil {
		return nil, err
	}
	if countyName == "" {
		return nil, validationField("县区不存在", "countyId", "unknown county")
	}
	careNote := strings.TrimSpace(in.CareNote)
	if utf8.RuneCountInString(careNote) > 255 {
		return nil, validationField("备注过长（最多 255 字）", "careNote", "too long")
	}
	defaultHospitalID := strings.TrimSpace(in.DefaultHospitalID)
	if defaultHospitalID != "" {
		if err := s.checkHospital(ctx, defaultHospitalID, countyID); err != nil {
			return nil, err
		}
	}
	cust, err := s.repo.EnsureCustomer(ctx, p.UserID, s.now())
	if err != nil {
		return nil, err
	}
	now := s.now()
	patient := &domain.Patient{
		ID: id.New(), CustomerID: cust.ID, Name: name, Gender: gender, BirthYear: in.BirthYear,
		CountyID: countyID, DefaultHospitalID: defaultHospitalID, RiskLevel: "NORMAL", CareNote: careNote,
		CreatedAt: now, UpdatedAt: now,
	}
	rel := &domain.Relation{
		ID: id.New(), PatientID: patient.ID, CustomerID: cust.ID, RelationCode: string(relCode),
		RelationLabel: relLabel, Role: domain.RoleOwner, Status: domain.StatusActive,
		InvitedBy: cust.ID, JoinedAt: now, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.CreatePatientWithOwner(ctx, patient, rel); err != nil {
		if err == domain.ErrPatientLimitReached {
			return nil, errs.New(errs.CodePatientLimitReached, http.StatusUnprocessableEntity, "最多创建 10 位被服务人档案", nil)
		}
		return nil, err
	}
	s.auditRecord(ctx, p, "PATIENT_CREATE", patient.ID, countyID, map[string]any{"countyId": countyID}, meta)
	return s.detailAfterWrite(ctx, patient, rel, domain.PermissionsFor(rel.Role))
}

func (s *Service) checkHospital(ctx context.Context, hospitalID, countyID string) error {
	if s.hospitals == nil {
		return nil
	}
	hCounty, ok, err := s.hospitals.HospitalCounty(ctx, hospitalID)
	if err != nil {
		return err
	}
	if !ok || hCounty != countyID {
		return validationField("默认医院不存在或不属于所选县区", "defaultHospitalId", "invalid")
	}
	return nil
}

func normalizeGender(raw string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "MALE", "M", "男":
		return "MALE", true
	case "FEMALE", "F", "女":
		return "FEMALE", true
	case "UNKNOWN", "U", "未知", "":
		return "UNKNOWN", true
	}
	return "", false
}

func (s *Service) detailAfterWrite(ctx context.Context, patient *domain.Patient, rel *domain.Relation, perms domain.Permissions) (*PatientDetailResult, error) {
	countyName, err := s.repo.CountyName(ctx, patient.CountyID)
	if err != nil {
		return nil, err
	}
	detail := PatientDetail{
		ID: patient.ID, Name: patient.Name, NameMasked: domain.MaskName(patient.Name),
		Gender: patient.Gender, BirthYear: patient.BirthYear, Age: domain.Age(patient.BirthYear, s.now()),
		CountyID: patient.CountyID, CountyName: countyName, DefaultHospitalID: patient.DefaultHospitalID,
		CareNote: patient.CareNote, IsDefault: rel.IsDefault || patient.IsDefault, MyRole: rel.Role,
		Relation: RelationOut{RelationCode: rel.RelationCode, RelationLabel: rel.RelationLabel,
			RelationText: domain.RelationText(rel.RelationCode, rel.RelationLabel)},
		Permissions: perms,
	}
	if rel.Role != domain.RoleOwner {
		detail.Name = domain.MaskName(patient.Name)
		detail.CareNote = ""
	}
	return &PatientDetailResult{Patient: detail, Relation: detail.Relation, Permissions: perms}, nil
}

func (s *Service) Detail(ctx context.Context, p appctx.Principal, patientID string) (*PatientDetailResult, error) {
	_, patient, rel, err := s.requireMember(ctx, p, patientID)
	if err != nil {
		return nil, err
	}
	countyName, err := s.repo.CountyName(ctx, patient.CountyID)
	if err != nil {
		return nil, err
	}
	pack, err := s.loadSensitive(ctx, patient.ID)
	if err != nil {
		return nil, err
	}
	masked := SensitiveMasked{}
	if pack != nil {
		masked.IDCardMasked = domain.MaskIDCard(pack.IDCardNo)
		masked.HasMedicalSummary = strings.TrimSpace(pack.MedicalSummary) != ""
		masked.HasAllergyHistory = strings.TrimSpace(pack.AllergyHistory) != ""
		masked.HasInfectiousDisease = strings.TrimSpace(pack.InfectiousDisease) != ""
		masked.HasCognitiveImpairment = strings.TrimSpace(pack.CognitiveImpairment) != ""
		masked.HasFallRisk = strings.TrimSpace(pack.FallRisk) != ""
		masked.HasEmergencyContact = strings.TrimSpace(pack.EmergencyContactName) != "" || strings.TrimSpace(pack.EmergencyContactPhone) != ""
	}
	perms := domain.PermissionsFor(rel.Role)
	relOut := RelationOut{RelationCode: rel.RelationCode, RelationLabel: rel.RelationLabel,
		RelationText: domain.RelationText(rel.RelationCode, rel.RelationLabel)}
	detail := PatientDetail{
		ID: patient.ID, Name: patient.Name, NameMasked: domain.MaskName(patient.Name),
		Gender: patient.Gender, BirthYear: patient.BirthYear, Age: domain.Age(patient.BirthYear, s.now()),
		CountyID: patient.CountyID, CountyName: countyName, DefaultHospitalID: patient.DefaultHospitalID,
		CareNote: patient.CareNote, IsDefault: rel.IsDefault || patient.IsDefault, MyRole: rel.Role,
		Relation: relOut, SensitiveMasked: masked, Permissions: perms,
	}
	if rel.Role != domain.RoleOwner {
		detail.Name = detail.NameMasked
		detail.CareNote = ""
	}
	return &PatientDetailResult{Patient: detail, Relation: relOut, SensitiveMasked: masked, Permissions: perms}, nil
}

func (s *Service) Update(ctx context.Context, p appctx.Principal, patientID string, in UpdatePatientInput, meta RequestMeta) (*PatientDetailResult, error) {
	_, patient, rel, err := s.requireMember(ctx, p, patientID)
	if err != nil {
		return nil, err
	}
	if rel.Role != domain.RoleOwner {
		return nil, errs.Forbidden(errs.CodeForbidden, "仅创建者可修改档案")
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || utf8.RuneCountInString(name) > 64 {
			return nil, validationField("请填写被服务人姓名（最多 64 字）", "name", "required or too long")
		}
		patient.Name = name
	}
	if in.Gender != nil {
		gender, ok := normalizeGender(*in.Gender)
		if !ok {
			return nil, validationField("性别不合法", "gender", "invalid")
		}
		patient.Gender = gender
	}
	if in.BirthYear != nil {
		if *in.BirthYear <= 0 || *in.BirthYear > time.UnixMilli(s.now()).In(time.FixedZone("CST", 8*3600)).Year() {
			return nil, validationField("请填写正确的出生年份", "birthYear", "invalid")
		}
		patient.BirthYear = *in.BirthYear
	}
	countyChanged := false
	if in.CountyID != nil {
		countyID := strings.TrimSpace(*in.CountyID)
		countyName, err := s.repo.CountyName(ctx, countyID)
		if err != nil {
			return nil, err
		}
		if countyName == "" {
			return nil, validationField("县区不存在", "countyId", "unknown county")
		}
		if countyID != patient.CountyID {
			countyChanged = true
		}
		patient.CountyID = countyID
	}
	if in.DefaultHospitalID != nil {
		hospitalID := strings.TrimSpace(*in.DefaultHospitalID)
		if hospitalID != "" {
			if err := s.checkHospital(ctx, hospitalID, patient.CountyID); err != nil {
				return nil, err
			}
		}
		patient.DefaultHospitalID = hospitalID
	} else if countyChanged {
		// county changed without a new hospital: clear the stale default hospital
		patient.DefaultHospitalID = ""
	}
	if in.CareNote != nil {
		careNote := strings.TrimSpace(*in.CareNote)
		if utf8.RuneCountInString(careNote) > 255 {
			return nil, validationField("备注过长（最多 255 字）", "careNote", "too long")
		}
		patient.CareNote = careNote
	}
	now := s.now()
	patient.UpdatedAt = now
	if err := s.repo.UpdatePatient(ctx, patient); err != nil {
		return nil, err
	}
	if in.RelationCode != nil || in.RelationLabel != nil {
		if in.RelationCode != nil {
			code, ok := domain.ParseRelationCode(*in.RelationCode)
			if !ok {
				return nil, validationField("与委托人的关系不合法", "relationCode", "invalid")
			}
			rel.RelationCode = string(code)
		}
		if in.RelationLabel != nil {
			label := strings.TrimSpace(*in.RelationLabel)
			if utf8.RuneCountInString(label) > 32 {
				return nil, validationField("关系称谓过长（最多 32 字）", "relationLabel", "too long")
			}
			rel.RelationLabel = label
		}
		rel.UpdatedAt = now
		if err := s.repo.UpdateRelation(ctx, rel); err != nil {
			return nil, err
		}
	}
	s.auditRecord(ctx, p, "PATIENT_UPDATE", patient.ID, patient.CountyID, map[string]any{"countyId": patient.CountyID}, meta)
	return s.Detail(ctx, p, patient.ID)
}

func (s *Service) Delete(ctx context.Context, p appctx.Principal, patientID string, meta RequestMeta) error {
	_, patient, rel, err := s.requireMember(ctx, p, patientID)
	if err != nil {
		return err
	}
	if rel.Role != domain.RoleOwner {
		return errs.Forbidden(errs.CodeForbidden, "仅创建者可删除档案")
	}
	has, err := s.repo.HasActiveOrders(ctx, patient.ID)
	if err != nil {
		return err
	}
	if has {
		return errs.New(errs.CodePatientHasActiveOrder, http.StatusConflict, "该被服务人名下有进行中订单，暂不能删除档案", nil)
	}
	if err := s.repo.SoftDeletePatient(ctx, patient.ID, s.now()); err != nil {
		return err
	}
	s.auditRecord(ctx, p, "PATIENT_DELETE", patient.ID, patient.CountyID, map[string]any{}, meta)
	return nil
}

func (s *Service) SetDefault(ctx context.Context, p appctx.Principal, patientID string) (map[string]any, error) {
	cust, patient, _, err := s.requireMember(ctx, p, patientID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.SetRelationDefault(ctx, patient.ID, cust.ID, s.now()); err != nil {
		return nil, err
	}
	return map[string]any{"patientId": patient.ID, "isDefault": true}, nil
}

func (s *Service) Members(ctx context.Context, p appctx.Principal, patientID string) (*MemberListResult, error) {
	_, patient, _, err := s.requireMember(ctx, p, patientID)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListActiveMembers(ctx, patient.ID)
	if err != nil {
		return nil, err
	}
	items := make([]MemberItem, 0, len(rows))
	for _, m := range rows {
		items = append(items, MemberItem{
			MemberID: m.MemberID, NameMasked: domain.MaskName(m.Name), RelationCode: m.RelationCode,
			RelationLabel: m.RelationLabel, RelationText: domain.RelationText(m.RelationCode, m.RelationLabel),
			Role: m.Role, JoinedAt: m.JoinedAt,
		})
	}
	return &MemberListResult{Items: items}, nil
}

func (s *Service) RemoveMember(ctx context.Context, p appctx.Principal, patientID, memberID string, meta RequestMeta) error {
	_, patient, rel, err := s.requireMember(ctx, p, patientID)
	if err != nil {
		return err
	}
	if rel.Role != domain.RoleOwner {
		return errs.Forbidden(errs.CodeForbidden, "仅创建者可管理共享成员")
	}
	rows, err := s.repo.ListActiveMembers(ctx, patient.ID)
	if err != nil {
		return err
	}
	ownerRow := ""
	for _, m := range rows {
		if m.Role == domain.RoleOwner {
			ownerRow = m.MemberID
		}
	}
	if strings.TrimSpace(memberID) == ownerRow {
		return validationField("不能移除创建者", "memberId", "owner")
	}
	n, err := s.repo.RemoveMember(ctx, patient.ID, strings.TrimSpace(memberID), s.now())
	if err != nil {
		return err
	}
	if n == 0 {
		return errs.NotFound("共享成员不存在")
	}
	s.auditRecord(ctx, p, "PATIENT_MEMBER_REMOVE", patient.ID, patient.CountyID, map[string]any{"memberId": memberID}, meta)
	return nil
}

func (s *Service) Leave(ctx context.Context, p appctx.Principal, patientID string, meta RequestMeta) error {
	cust, patient, rel, err := s.requireMember(ctx, p, patientID)
	if err != nil {
		return err
	}
	if rel.Role == domain.RoleOwner {
		return validationField("创建者不能退出共享，请删除档案", "role", "owner")
	}
	n, err := s.repo.LeavePatient(ctx, patient.ID, cust.ID, s.now())
	if err != nil {
		return err
	}
	if n == 0 {
		return errs.NotFound("共享成员不存在")
	}
	s.auditRecord(ctx, p, "PATIENT_LEAVE", patient.ID, patient.CountyID, map[string]any{}, meta)
	return nil
}

func (s *Service) CreateInvitation(ctx context.Context, p appctx.Principal, patientID string, meta RequestMeta) (*InvitationResult, error) {
	_, patient, rel, err := s.requireMember(ctx, p, patientID)
	if err != nil {
		return nil, err
	}
	if rel.Role != domain.RoleOwner {
		return nil, errs.Forbidden(errs.CodeForbidden, "仅创建者可生成共享邀请")
	}
	active, err := s.repo.CountActiveMembers(ctx, patient.ID)
	if err != nil {
		return nil, err
	}
	if active >= domain.MaxActiveMembers {
		return nil, errs.New(errs.CodePatientMemberLimitReached, http.StatusUnprocessableEntity, "共享成员已达上限（含创建者最多 6 位）", nil)
	}
	now := s.now()
	rawCode := invitationCode()
	codeHash := sha256Hex(rawCode)
	if err := s.repo.CreateInvitation(ctx, patient.ID, rel.CustomerID, codeHash, now, now+domain.InvitationTTLMs); err != nil {
		return nil, err
	}
	return &InvitationResult{Code: rawCode, ExpiresAt: now + domain.InvitationTTLMs}, nil
}

func (s *Service) AcceptInvitation(ctx context.Context, p appctx.Principal, code string, in AcceptInvitationInput, meta RequestMeta) (*AcceptInvitationResult, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, errs.New(errs.CodePatientInvitationInvalid, http.StatusNotFound, "邀请码无效、已过期或已使用", nil)
	}
	relCode, ok := domain.ParseRelationCode(in.RelationCode)
	if !ok {
		return nil, validationField("与委托人的关系不合法", "relationCode", "invalid")
	}
	relLabel := strings.TrimSpace(in.RelationLabel)
	if utf8.RuneCountInString(relLabel) > 32 {
		return nil, validationField("关系称谓过长（最多 32 字）", "relationLabel", "too long")
	}
	inv, err := s.repo.FindInvitationByHash(ctx, sha256Hex(code))
	if err != nil {
		return nil, err
	}
	if inv == nil || inv.Status != "PENDING" || inv.ExpiresAt <= s.now() {
		return nil, errs.New(errs.CodePatientInvitationInvalid, http.StatusNotFound, "邀请码无效、已过期或已使用", nil)
	}
	cust, err := s.repo.EnsureCustomer(ctx, p.UserID, s.now())
	if err != nil {
		return nil, err
	}
	rel, err := s.repo.AcceptInvitation(ctx, inv.PatientID, inv.InviterCustomerID, inv.ID, cust.ID, string(relCode), relLabel, s.now())
	if err != nil {
		switch err {
		case domain.ErrInvitationInvalid:
			return nil, errs.New(errs.CodePatientInvitationInvalid, http.StatusNotFound, "邀请码无效、已过期或已使用", nil)
		case domain.ErrMemberLimitReached:
			return nil, errs.New(errs.CodePatientMemberLimitReached, http.StatusUnprocessableEntity, "共享成员已达上限（含创建者最多 6 位）", nil)
		case domain.ErrAlreadyMember:
			return nil, errs.Conflict("你已是该档案的生效成员")
		}
		return nil, err
	}
	s.auditRecord(ctx, p, "PATIENT_INVITATION_ACCEPT", inv.PatientID, "", map[string]any{"relCode": rel.RelationCode}, meta)
	return &AcceptInvitationResult{PatientID: inv.PatientID, MyRole: rel.Role}, nil
}

func (s *Service) SendSensitiveSms(ctx context.Context, p appctx.Principal, patientID string, in SensitiveSmsInput) (*SensitiveSmsResult, error) {
	_, patient, rel, err := s.requireMember(ctx, p, patientID)
	if err != nil {
		return nil, err
	}
	scene := strings.ToUpper(strings.TrimSpace(in.Scene))
	if scene != "REVEAL" && scene != "UPDATE" {
		return nil, validationField("scene 仅支持 REVEAL / UPDATE", "scene", "invalid")
	}
	if scene == "UPDATE" && rel.Role != domain.RoleOwner {
		return nil, errs.Forbidden(errs.CodeForbidden, "仅创建者可修改敏感信息")
	}
	if s.sms == nil {
		return nil, errs.Internal("短信服务未接入")
	}
	phoneEnc, phoneHash, err := s.repo.CustomerPhone(ctx, rel.CustomerID)
	if err != nil {
		return nil, err
	}
	if phoneEnc == "" || phoneHash == "" {
		return nil, validationField("当前账号未绑定手机号", "phone", "unbound")
	}
	_ = patient
	code, err := s.sms.SendPatientCode(ctx, phoneHash, phoneEnc, scene)
	if err != nil {
		return nil, err
	}
	res := &SensitiveSmsResult{Sent: true, RetryAfterSeconds: 60}
	if s.sms.DevEcho() {
		res.DevCode = code
	}
	return res, nil
}

func (s *Service) RevealSensitive(ctx context.Context, p appctx.Principal, patientID string, in RevealInput) (*SensitiveRevealResult, error) {
	_, patient, rel, err := s.requireMember(ctx, p, patientID)
	if err != nil {
		return nil, err
	}
	if err := s.verifySceneCode(ctx, rel.CustomerID, "REVEAL", in.Code); err != nil {
		return nil, err
	}
	pack, err := s.loadSensitive(ctx, patient.ID)
	if err != nil {
		return nil, err
	}
	if pack == nil {
		return nil, errs.NotFound("该档案尚未登记敏感信息")
	}
	fields := pack.FieldNames()
	if s.dataLog != nil {
		_ = s.dataLog.RecordAccess(ctx, string(actor.TypeCustomer), p.UserID, p.Name, "patient_sensitive", patient.ID, "REVEAL", fields)
	}
	return &SensitiveRevealResult{
		IDCardNo: pack.IDCardNo, MedicalSummary: pack.MedicalSummary, AllergyHistory: pack.AllergyHistory,
		InfectiousDisease: pack.InfectiousDisease, CognitiveImpairment: pack.CognitiveImpairment,
		FallRisk: pack.FallRisk, EmergencyContactName: pack.EmergencyContactName, EmergencyContactPhone: pack.EmergencyContactPhone,
	}, nil
}

func (s *Service) UpdateSensitive(ctx context.Context, p appctx.Principal, patientID string, in SensitiveUpdateInput, meta RequestMeta) (*SensitiveUpdateResult, error) {
	_, patient, rel, err := s.requireMember(ctx, p, patientID)
	if err != nil {
		return nil, err
	}
	if rel.Role != domain.RoleOwner {
		return nil, errs.Forbidden(errs.CodeForbidden, "仅创建者可修改敏感信息")
	}
	if err := s.verifySceneCode(ctx, rel.CustomerID, "UPDATE", in.Code); err != nil {
		return nil, err
	}
	if len(in.IDCardNo) > 64 || utf8.RuneCountInString(in.MedicalSummary) > 2000 || utf8.RuneCountInString(in.AllergyHistory) > 1000 ||
		utf8.RuneCountInString(in.InfectiousDisease) > 500 || utf8.RuneCountInString(in.CognitiveImpairment) > 500 ||
		utf8.RuneCountInString(in.FallRisk) > 500 || utf8.RuneCountInString(in.EmergencyContactName) > 64 ||
		len(in.EmergencyContactPhone) > 32 {
		return nil, validationField("敏感信息字段过长", "sensitive", "too long")
	}
	pack := domain.SensitivePack{
		IDCardNo: strings.TrimSpace(in.IDCardNo), MedicalSummary: strings.TrimSpace(in.MedicalSummary),
		AllergyHistory: strings.TrimSpace(in.AllergyHistory), InfectiousDisease: strings.TrimSpace(in.InfectiousDisease),
		CognitiveImpairment: strings.TrimSpace(in.CognitiveImpairment), FallRisk: strings.TrimSpace(in.FallRisk),
		EmergencyContactName: strings.TrimSpace(in.EmergencyContactName), EmergencyContactPhone: strings.TrimSpace(in.EmergencyContactPhone),
	}
	plain, err := json.Marshal(pack)
	if err != nil {
		return nil, err
	}
	if s.cipher == nil {
		return nil, errs.Internal("敏感信息加密未配置")
	}
	enc, err := s.cipher.Encrypt(string(plain))
	if err != nil {
		return nil, errs.Internal("敏感信息加密失败")
	}
	if err := s.repo.UpsertSensitive(ctx, patient.ID, []byte(enc), 1, p.UserID, s.now()); err != nil {
		return nil, err
	}
	fields := pack.FieldNames()
	s.auditRecord(ctx, p, "PATIENT_SENSITIVE_UPDATE", patient.ID, patient.CountyID, map[string]any{"fields": fields}, meta)
	if s.dataLog != nil {
		_ = s.dataLog.RecordAccess(ctx, string(actor.TypeCustomer), p.UserID, p.Name, "patient_sensitive", patient.ID, "UPDATE", fields)
	}
	return &SensitiveUpdateResult{Fields: fields}, nil
}

func (s *Service) verifySceneCode(ctx context.Context, customerID, scene, code string) error {
	if s.sms == nil {
		return errs.Internal("短信服务未接入")
	}
	phoneEnc, phoneHash, err := s.repo.CustomerPhone(ctx, customerID)
	if err != nil {
		return err
	}
	if phoneEnc == "" || phoneHash == "" {
		return validationField("当前账号未绑定手机号", "phone", "unbound")
	}
	if !s.sms.VerifyPatientCode(ctx, phoneHash, scene, code) {
		return errs.New(errs.CodeSMSCodeInvalid, http.StatusBadRequest, "短信验证码错误或已失效", nil)
	}
	return nil
}

func (s *Service) loadSensitive(ctx context.Context, patientID string) (*domain.SensitivePack, error) {
	enc, _, found, err := s.repo.GetSensitive(ctx, patientID)
	if err != nil || !found {
		return nil, err
	}
	if s.cipher == nil {
		return nil, nil
	}
	plain, err := s.cipher.Decrypt(string(enc))
	if err != nil {
		return nil, err
	}
	pack := &domain.SensitivePack{}
	if err := json.Unmarshal([]byte(plain), pack); err != nil {
		return nil, err
	}
	return pack, nil
}

func sha256Hex(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

// invitationCode returns a URL-safe 32-char code (16 random bytes, base64url raw).
func invitationCode() string {
	buf := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		// crypto/rand failure is unrecoverable; fall back to a timestamp-seeded ULID-shaped value
		return strings.ToUpper(id.New()) + "ABCDEF"
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

