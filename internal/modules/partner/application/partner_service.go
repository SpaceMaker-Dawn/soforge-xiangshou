package application

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
	httptransport "guard-care/internal/shared/transport/http"
)

type Cipher interface {
	Encrypt(plain string) (string, error)
	Decrypt(enc string) (string, error)
	MaskPhone(phone string) string
}

type PartnerRow struct {
	ID                  string   `json:"id"`
	CountyID            string   `json:"countyId"`
	Type                string   `json:"type"`
	Name                string   `json:"name"`
	ContactMasked       string   `json:"contactMasked,omitempty"`
	Status              string   `json:"status"`
	LicenseSummary      string   `json:"licenseSummary"`
	KeyLicenseType      string   `json:"keyLicenseType"`
	KeyLicenseExpiresAt int64    `json:"keyLicenseExpiresAt"`
	Warning             bool     `json:"warning"`
	BusinessTags        []string `json:"businessTags"`
	CreatedAt           int64    `json:"createdAt"`
}

type LicenseItem struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	NumberMasked string `json:"numberMasked,omitempty"`
	Issuer       string `json:"issuer"`
	FileID       string `json:"fileId,omitempty"`
	ExpiresAt    int64  `json:"expiresAt"`
	Verified     bool   `json:"verified"`
	VerifiedAt   int64  `json:"verifiedAt"`
	Status       string `json:"status"`
}

type VehicleItem struct {
	ID                 string `json:"id"`
	PlateNo            string `json:"plateNo"`
	VehicleType        string `json:"vehicleType"`
	TransportCertNo    string `json:"transportCertNo"`
	InsuranceExpiresAt int64  `json:"insuranceExpiresAt"`
	Status             string `json:"status"`
}

type DriverItem struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	QualificationNo    string `json:"qualificationNo"`
	QualifiedExpiresAt int64  `json:"qualifiedExpiresAt"`
	Status             string `json:"status"`
}

type PartnerDetail struct {
	PartnerRow
	Licenses []LicenseItem `json:"licenses"`
	Vehicles []VehicleItem `json:"vehicles"`
	Drivers  []DriverItem  `json:"drivers"`
}

type PartnerList struct {
	Items      []PartnerRow `json:"items"`
	NextCursor string       `json:"nextCursor"`
	HasMore    bool         `json:"hasMore"`
}

type PartnerInput struct {
	CountyID     string `json:"countyId"`
	Type         string `json:"type"`
	Name         string `json:"name"`
	ContactName  string `json:"contactName"`
	ContactPhone string `json:"contactPhone"`
	Note         string `json:"note"`
}

type LicenseInput struct {
	Type      string `json:"type"`
	Number    string `json:"number"`
	Issuer    string `json:"issuer"`
	FileID    string `json:"fileId"`
	ExpiresAt int64  `json:"expiresAt"`
}

type LicenseVerifyInput struct {
	Decision  string `json:"decision"`
	ExpiresAt int64  `json:"expiresAt"`
	Reason    string `json:"reason"`
}

type PartnerSuspendInput struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

type VehicleInput struct {
	PlateNo            string `json:"plateNo"`
	VehicleType        string `json:"vehicleType"`
	TransportCertNo    string `json:"transportCertNo"`
	InsuranceExpiresAt int64  `json:"insuranceExpiresAt"`
}

type DriverInput struct {
	Name               string `json:"name"`
	LicenseNo          string `json:"licenseNo"`
	QualificationNo    string `json:"qualificationNo"`
	QualifiedExpiresAt int64  `json:"qualifiedExpiresAt"`
}

type PartnerRepo interface {
	List(ctx context.Context, countyID, ptype, status string, warning bool, cursor string, limit int, now int64) ([]PartnerRow, string, bool, error)
	Get(ctx context.Context, id string, now int64) (*PartnerDetail, error)
	CountyExists(ctx context.Context, countyID string) (bool, error)
	DuplicateName(ctx context.Context, countyID, ptype, name, excludeID string) (bool, error)
	Insert(ctx context.Context, row *PartnerRow, contactEnc string) error
	UpdateBasic(ctx context.Context, id, name, contactEnc string, now int64) (bool, error)
	RegisterLicense(ctx context.Context, partnerID string, row *LicenseItem, numberEnc string, now int64) error
	FindLicense(ctx context.Context, partnerID, licenseID string) (*LicenseItem, error)
	VerifyLicense(ctx context.Context, partnerID, licenseID, verifiedBy string, approved bool, expiresAt, now int64) (bool, error)
	RequiredLicensesValid(ctx context.Context, partnerID, ptype string, now int64) (bool, error)
	SetStatus(ctx context.Context, id, status string, now int64) (bool, error)
	CurrentStatus(ctx context.Context, id string) (string, string, string, error)
	UpsertVehicle(ctx context.Context, partnerID string, in VehicleInput, now int64) error
	UpsertDriver(ctx context.Context, partnerID string, in DriverInput, licenseEnc string, now int64) error
}

func newAppID() string { return id.New() }

type PartnerService struct {
	repo   PartnerRepo
	audit  AuditRecorder
	cipher Cipher
	now    func() int64
}

func NewPartnerService(repo PartnerRepo, audit AuditRecorder, cipher Cipher) *PartnerService {
	return &PartnerService{repo: repo, audit: audit, cipher: cipher, now: clock.NowMillis}
}

var partnerTypes = map[string]bool{"HOSPITAL": true, "TRANSPORT": true, "FOOD": true, "CARE_COMPANY": true}

var licenseTypes = map[string]bool{
	"HOSPITAL_ACCESS": true, "ROAD_TRANSPORT_PERMIT": true, "VEHICLE_TRANSPORT_CERT": true,
	"DRIVER_QUALIFICATION": true, "INSURANCE": true, "FOOD_BUSINESS_LICENSE": true, "BUSINESS_LICENSE": true,
}

var requiredLicenseByType = map[string]string{
	"HOSPITAL": "HOSPITAL_ACCESS", "TRANSPORT": "ROAD_TRANSPORT_PERMIT",
	"FOOD": "FOOD_BUSINESS_LICENSE", "CARE_COMPANY": "BUSINESS_LICENSE",
}

func partnerValidation(message, field, reason string) error {
	return errs.New(errs.CodeValidation, http.StatusUnprocessableEntity, message, map[string]any{
		"fields": []map[string]string{{"field": field, "reason": reason}},
	})
}

func (s *PartnerService) record(ctx context.Context, p httptransport.Principal, action, resourceID, countyID string, detail map[string]any, meta RequestMeta) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, AuditEntry{
		Actor: actor.Actor{Type: actor.TypeStaff, ID: p.UserID, Name: p.Name, RoleCode: p.RoleCode, CountyID: p.CountyID, Channel: "admin"},
		Action: action, Resource: "partner", ResourceID: resourceID, CountyID: countyID,
		RequestID: meta.RequestID, IP: meta.IP, Detail: detail,
	})
}

func (s *PartnerService) List(ctx context.Context, p httptransport.Principal, countyID, ptype, status string, warning bool, cursor string, limit int) (*PartnerList, error) {
	scope, err := httptransport.ResolveCountyScope(p, countyID)
	if err != nil {
		return nil, err
	}
	ptype = strings.ToUpper(strings.TrimSpace(ptype))
	if ptype != "" && !partnerTypes[ptype] {
		return nil, partnerValidation("合作方类型不合法", "type", "invalid")
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	rows, next, more, err := s.repo.List(ctx, scope, ptype, strings.ToUpper(strings.TrimSpace(status)), warning, cursor, limit, s.now())
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []PartnerRow{}
	}
	return &PartnerList{Items: rows, NextCursor: next, HasMore: more}, nil
}

func (s *PartnerService) visible(ctx context.Context, p httptransport.Principal, id string) (*PartnerDetail, error) {
	scope, err := httptransport.ResolveCountyScope(p, "")
	if err != nil {
		return nil, err
	}
	row, err := s.repo.Get(ctx, strings.TrimSpace(id), s.now())
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("合作方不存在")
	}
	if scope != "" && row.CountyID != scope {
		return nil, errs.Forbidden(errs.CodeForbidden, "无权访问其他县区的数据")
	}
	return row, nil
}

func (s *PartnerService) Detail(ctx context.Context, p httptransport.Principal, id string) (*PartnerDetail, error) {
	return s.visible(ctx, p, id)
}

func (s *PartnerService) Create(ctx context.Context, p httptransport.Principal, in PartnerInput, meta RequestMeta) (*PartnerDetail, error) {
	scope, err := httptransport.ResolveCountyScope(p, in.CountyID)
	if err != nil {
		return nil, err
	}
	if scope == "" {
		return nil, partnerValidation("请选择所属县区", "countyId", "required")
	}
	exists, err := s.repo.CountyExists(ctx, scope)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, partnerValidation("县区不存在", "countyId", "unknown county")
	}
	ptype := strings.ToUpper(strings.TrimSpace(in.Type))
	if !partnerTypes[ptype] {
		return nil, partnerValidation("合作方类型不合法（HOSPITAL / TRANSPORT / FOOD / CARE_COMPANY）", "type", "invalid")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 128 {
		return nil, partnerValidation("请填写合作方名称（最多 128 字）", "name", "required or too long")
	}
	dup, err := s.repo.DuplicateName(ctx, scope, ptype, name, "")
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, errs.Conflict("该县区已存在同名同类型合作方")
	}
	contactEnc := ""
	contact := strings.TrimSpace(in.ContactName + "|" + in.ContactPhone)
	if contact != "|" && s.cipher != nil {
		if enc, err := s.cipher.Encrypt(contact); err == nil {
			contactEnc = enc
		}
	}
	now := s.now()
	row := &PartnerRow{ID: id.New(), CountyID: scope, Type: ptype, Name: name, Status: "ONBOARDING", CreatedAt: now}
	if err := s.repo.Insert(ctx, row, contactEnc); err != nil {
		if errs.IsUniqueViolation(err) {
			return nil, errs.Conflict("该县区已存在同名同类型合作方")
		}
		return nil, err
	}
	s.record(ctx, p, "PARTNER_CREATE", row.ID, scope, map[string]any{"countyId": scope, "type": ptype, "name": name}, meta)
	return s.repo.Get(ctx, row.ID, now)
}

func (s *PartnerService) Update(ctx context.Context, p httptransport.Principal, id string, in PartnerInput, meta RequestMeta) (*PartnerDetail, error) {
	cur, err := s.visible(ctx, p, id)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 128 {
		return nil, partnerValidation("请填写合作方名称（最多 128 字）", "name", "required or too long")
	}
	dup, err := s.repo.DuplicateName(ctx, cur.CountyID, cur.Type, name, cur.ID)
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, errs.Conflict("该县区已存在同名同类型合作方")
	}
	contactEnc := ""
	if strings.TrimSpace(in.ContactName+in.ContactPhone) != "" && s.cipher != nil {
		if enc, err := s.cipher.Encrypt(strings.TrimSpace(in.ContactName + "|" + in.ContactPhone)); err == nil {
			contactEnc = enc
		}
	}
	if _, err := s.repo.UpdateBasic(ctx, cur.ID, name, contactEnc, s.now()); err != nil {
		return nil, err
	}
	s.record(ctx, p, "PARTNER_UPDATE", cur.ID, cur.CountyID, map[string]any{"partnerId": cur.ID, "changedFields": []string{"name", "contact"}}, meta)
	return s.repo.Get(ctx, cur.ID, s.now())
}

func (s *PartnerService) RegisterLicense(ctx context.Context, p httptransport.Principal, id string, in LicenseInput, meta RequestMeta) (*LicenseItem, error) {
	cur, err := s.visible(ctx, p, id)
	if err != nil {
		return nil, err
	}
	typ := strings.ToUpper(strings.TrimSpace(in.Type))
	if !licenseTypes[typ] {
		return nil, partnerValidation("证照类型不合法", "type", "invalid")
	}
	if in.ExpiresAt <= 0 {
		return nil, partnerValidation("请填写证照有效期", "expiresAt", "required")
	}
	numberEnc := ""
	if strings.TrimSpace(in.Number) != "" && s.cipher != nil {
		if enc, err := s.cipher.Encrypt(strings.TrimSpace(in.Number)); err == nil {
			numberEnc = enc
		}
	}
	now := s.now()
	row := &LicenseItem{ID: newAppID(), Type: typ, Issuer: strings.TrimSpace(in.Issuer), FileID: strings.TrimSpace(in.FileID), ExpiresAt: in.ExpiresAt, Verified: false}
	if err := s.repo.RegisterLicense(ctx, cur.ID, row, numberEnc, now); err != nil {
		return nil, err
	}
	s.record(ctx, p, "PARTNER_LICENSE_REGISTER", cur.ID, cur.CountyID, map[string]any{"partnerId": cur.ID, "type": typ, "expiresAt": in.ExpiresAt}, meta)
	return row, nil
}

func (s *PartnerService) VerifyLicense(ctx context.Context, p httptransport.Principal, id, licenseID string, in LicenseVerifyInput, meta RequestMeta) (*LicenseItem, error) {
	cur, err := s.visible(ctx, p, id)
	if err != nil {
		return nil, err
	}
	row, err := s.repo.FindLicense(ctx, cur.ID, strings.TrimSpace(licenseID))
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("证照记录不存在")
	}
	if row.Verified {
		return nil, errs.Conflict("该证照已核验通过，无需重复审核")
	}
	decision := strings.ToUpper(strings.TrimSpace(in.Decision))
	if decision != "APPROVE" && decision != "REJECT" {
		return nil, partnerValidation("请选择审核结论（APPROVE / REJECT）", "decision", "invalid")
	}
	now := s.now()
	expiresAt := row.ExpiresAt
	if decision == "APPROVE" {
		if in.ExpiresAt > 0 {
			expiresAt = in.ExpiresAt
		}
		if expiresAt <= now {
			return nil, partnerValidation("通过时必须填写晚于当前时间的有效期", "expiresAt", "must be in the future")
		}
	}
	if decision == "REJECT" && strings.TrimSpace(in.Reason) == "" {
		return nil, partnerValidation("驳回时必须填写原因", "reason", "required")
	}
	ok, err := s.repo.VerifyLicense(ctx, cur.ID, row.ID, strings.TrimSpace(p.UserID), decision == "APPROVE", expiresAt, now)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errs.Conflict("该证照已被审核，请刷新后查看")
	}
	row.Verified = decision == "APPROVE"
	row.ExpiresAt = expiresAt
	row.VerifiedAt = now
	// Auto-activate / auto-resume when all required licenses become valid.
	if decision == "APPROVE" {
		if cur.Status == "ONBOARDING" || cur.Status == "SUSPENDED" {
			if valid, err := s.repo.RequiredLicensesValid(ctx, cur.ID, cur.Type, now); err == nil && valid {
				_, _ = s.repo.SetStatus(ctx, cur.ID, "ACTIVE", now)
			}
		}
	}
	s.record(ctx, p, "PARTNER_LICENSE_VERIFY", cur.ID, cur.CountyID, map[string]any{
		"partnerId": cur.ID, "type": row.Type, "decision": decision, "expiresAt": expiresAt,
	}, meta)
	return row, nil
}

func (s *PartnerService) Suspend(ctx context.Context, p httptransport.Principal, id string, in PartnerSuspendInput, meta RequestMeta) (*PartnerDetail, error) {
	cur, err := s.visible(ctx, p, id)
	if err != nil {
		return nil, err
	}
	action := strings.ToUpper(strings.TrimSpace(in.Action))
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, partnerValidation("请填写操作原因", "reason", "required")
	}
	now := s.now()
	switch action {
	case "SUSPEND":
		if cur.Status != "ACTIVE" {
			return nil, errs.Conflict("仅合作中（ACTIVE）的合作方可以暂停")
		}
		_, err = s.repo.SetStatus(ctx, cur.ID, "SUSPENDED", now)
	case "DISABLE":
		_, err = s.repo.SetStatus(ctx, cur.ID, "DISABLED", now)
	case "RESUME":
		if cur.Status != "SUSPENDED" && cur.Status != "ONBOARDING" {
			return nil, errs.Conflict("当前状态不可恢复")
		}
		valid, verr := s.repo.RequiredLicensesValid(ctx, cur.ID, cur.Type, now)
		if verr != nil {
			return nil, verr
		}
		if !valid {
			return nil, errs.New(errs.CodePartnerLicenseIncomplete, http.StatusUnprocessableEntity, "必填证照未登记、未核验或已过期，不能启用", nil)
		}
		_, err = s.repo.SetStatus(ctx, cur.ID, "ACTIVE", now)
	default:
		return nil, partnerValidation("操作不合法（SUSPEND / RESUME / DISABLE）", "action", "invalid")
	}
	if err != nil {
		return nil, err
	}
	s.record(ctx, p, "PARTNER_SUSPEND", cur.ID, cur.CountyID, map[string]any{"action": action, "reason": reason}, meta)
	return s.repo.Get(ctx, cur.ID, now)
}

func (s *PartnerService) UpsertVehicle(ctx context.Context, p httptransport.Principal, id string, in VehicleInput, meta RequestMeta) (*VehicleItem, error) {
	cur, err := s.visible(ctx, p, id)
	if err != nil {
		return nil, err
	}
	in.PlateNo = strings.ToUpper(strings.TrimSpace(in.PlateNo))
	if in.PlateNo == "" {
		return nil, partnerValidation("请填写车牌号", "plateNo", "required")
	}
	if in.InsuranceExpiresAt <= 0 {
		return nil, partnerValidation("请填写车辆保险有效期", "insuranceExpiresAt", "required")
	}
	now := s.now()
	if err := s.repo.UpsertVehicle(ctx, cur.ID, in, now); err != nil {
		return nil, err
	}
	s.record(ctx, p, "PARTNER_VEHICLE_UPSERT", cur.ID, cur.CountyID, map[string]any{"partnerId": cur.ID, "plateNo": in.PlateNo, "expiresAt": in.InsuranceExpiresAt}, meta)
	return &VehicleItem{PlateNo: in.PlateNo, VehicleType: in.VehicleType, TransportCertNo: in.TransportCertNo, InsuranceExpiresAt: in.InsuranceExpiresAt, Status: "ACTIVE"}, nil
}

func (s *PartnerService) UpsertDriver(ctx context.Context, p httptransport.Principal, id string, in DriverInput, meta RequestMeta) (*DriverItem, error) {
	cur, err := s.visible(ctx, p, id)
	if err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, partnerValidation("请填写驾驶员姓名", "name", "required")
	}
	if in.QualifiedExpiresAt <= 0 {
		return nil, partnerValidation("请填写驾驶员资格有效期", "qualifiedExpiresAt", "required")
	}
	licenseEnc := ""
	if strings.TrimSpace(in.LicenseNo) != "" && s.cipher != nil {
		if enc, err := s.cipher.Encrypt(strings.TrimSpace(in.LicenseNo)); err == nil {
			licenseEnc = enc
		}
	}
	now := s.now()
	if err := s.repo.UpsertDriver(ctx, cur.ID, in, licenseEnc, now); err != nil {
		return nil, err
	}
	s.record(ctx, p, "PARTNER_DRIVER_UPSERT", cur.ID, cur.CountyID, map[string]any{"partnerId": cur.ID, "name": in.Name, "expiresAt": in.QualifiedExpiresAt}, meta)
	return &DriverItem{Name: in.Name, QualificationNo: in.QualificationNo, QualifiedExpiresAt: in.QualifiedExpiresAt, Status: "ACTIVE"}, nil
}
