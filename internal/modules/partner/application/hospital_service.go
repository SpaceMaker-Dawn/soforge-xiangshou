// Package application holds the console-side master data of the partner slice. This file is the
// hospital half: the录入面 that closes PRE-16 (the check-in geofence had no way to receive its
// centre, so 43011 could only be cleared by hand-editing SQL).
package application

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"guard-care/internal/modules/partner/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/geo"
	"guard-care/internal/shared/kernel/id"
	httptransport "guard-care/internal/shared/transport/http"
)

// hospitalAuditAction is registered in docs/工程规范与约定.md §7.4 (HOSPITAL_UPSERT, actor STAFF,
// resource hospital, detail hospitalId/countyId/hasLocation — the coordinate values stay out).
const hospitalAuditAction = "HOSPITAL_UPSERT"

// ErrHospitalGone is what the repo returns when the conditional UPDATE matched no live row, i.e. the
// hospital was soft-deleted between the read and the write. The service answers 404, not 500.
var ErrHospitalGone = errors.New("hospital row is no longer live")

// ErrHospitalDuplicate is what the repo returns when the write hits uq_hospitals_county_name_active.
// The sentinel keeps the driver-specific pgconn error inside the infrastructure layer; the service only
// needs to know the live (county, name) pair was taken by another request that won the race.
var ErrHospitalDuplicate = errors.New("hospital county name already exists")

// HospitalRow is one hospitals row (migrations/000008_hospital_service_locations.up.sql).
type HospitalRow struct {
	ID          string  `json:"id"`
	CountyID    string  `json:"countyId"`
	Name        string  `json:"name"`
	Level       string  `json:"level"`
	Address     string  `json:"address"`
	Lat         float64 `json:"locationLat"`
	Lng         float64 `json:"locationLng"`
	AgreementID string  `json:"accessAgreementId"`
	Status      string  `json:"status"`
	CreatedAt   int64   `json:"createdAt"`
	UpdatedAt   int64   `json:"updatedAt"`
	// FenceReady is derived, never stored: the row can actually resolve a check-in geofence only when
	// the fence query matches it (status ACTIVE, deleted_at 0) and its centre is a usable point.
	// It is what the page shows so an operator can see which hospitals still answer 43011.
	FenceReady bool `json:"fenceReady"`
}

type HospitalListResult struct {
	Items      []HospitalRow `json:"items"`
	NextCursor string        `json:"nextCursor"`
	HasMore    bool          `json:"hasMore"`
}

// HospitalInput is POST / PUT bodies. Coordinates are pointers: a create must carry a usable pair,
// while an update may omit them entirely (renaming a hospital must not require re-typing the centre).
type HospitalInput struct {
	CountyID string   `json:"countyId"`
	Name     string   `json:"name"`
	Level    string   `json:"level"`
	Address  string   `json:"address"`
	Lat      *float64 `json:"locationLat"`
	Lng      *float64 `json:"locationLng"`
	Status   string   `json:"status"`
}

// AuditEntry / AuditRecorder are this module's own port (modules never import each other's
// application package; the conversion lives in internal/bootstrap/adapters.go).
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

// HospitalRepo is the persistence port. countyID == "" means "all counties" (platform_admin only);
// cursor is a hospitals.id whose created_at the next page must come after.
type HospitalRepo interface {
	List(ctx context.Context, countyID, status, cursor string, limit int) ([]HospitalRow, string, bool, error)
	Find(ctx context.Context, id string) (*HospitalRow, error)
	Insert(ctx context.Context, row *HospitalRow) error
	Update(ctx context.Context, row *HospitalRow, withLocation bool) error
	CountyExists(ctx context.Context, countyID string) (bool, error)
}

type RequestMeta struct {
	IP        string
	RequestID string
}

type HospitalService struct {
	repo  HospitalRepo
	audit AuditRecorder
	now   func() int64
}

func NewHospitalService(repo HospitalRepo, audit AuditRecorder) *HospitalService {
	return &HospitalService{repo: repo, audit: audit, now: clock.NowMillis}
}

func hospitalValidation(message string, fields ...map[string]string) error {
	body := map[string]any{}
	if len(fields) > 0 {
		body["fields"] = fields
	}
	return errs.New(errs.CodeValidation, http.StatusUnprocessableEntity, message, body)
}

func field(name, reason string) map[string]string {
	return map[string]string{"field": name, "reason": reason}
}

// decorate computes the derived fence flag from the stored row. It repeats the fence query's own
// predicates (order/infrastructure/repo.go:516-527) on purpose: the flag must mean "this row can be
// matched by the check-in path", not "the columns look sane".
func decorate(row *HospitalRow) {
	row.Name = domain.NormalizeName(row.Name)
	ok := row.Status == domain.StatusActive && geo.ValidCoordinates(row.Lat, row.Lng)
	row.FenceReady = ok
}

// List implements GET /api/v1/admin/hospitals.
func (s *HospitalService) List(ctx context.Context, countyID, status, cursor string, limit int) (*HospitalListResult, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	status = strings.ToUpper(strings.TrimSpace(status))
	if status != "" && !domain.ValidStatus(status) {
		return nil, hospitalValidation("状态不合法（可选：ACTIVE / SUSPENDED）", field("status", "unknown status"))
	}
	rows, next, more, err := s.repo.List(ctx, countyID, status, cursor, limit)
	if err != nil {
		return nil, err
	}
	items := make([]HospitalRow, 0, len(rows))
	for i := range rows {
		decorate(&rows[i])
		items = append(items, rows[i])
	}
	return &HospitalListResult{Items: items, NextCursor: next, HasMore: more}, nil
}

// Detail implements GET /api/v1/admin/hospitals/:id. countyID == "" means the caller may read any
// county; otherwise a row of another county answers 404 rather than 403, so the route cannot be used
// to probe which ids other counties hold.
func (s *HospitalService) Detail(ctx context.Context, countyID, hospitalID string) (*HospitalRow, error) {
	row, err := s.repo.Find(ctx, strings.TrimSpace(hospitalID))
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NotFound("医院不存在")
	}
	if countyID != "" && row.CountyID != countyID {
		return nil, errs.NotFound("医院不存在")
	}
	decorate(row)
	return row, nil
}

// validateName is shared by both writes; an empty or over-long name would break the (county, name)
// fence match, so it is the one field that has no "leave it out" path.
func validateName(raw string) (string, error) {
	name := domain.NormalizeName(raw)
	if name == "" {
		return "", hospitalValidation("请填写医院名称", field("name", "required"))
	}
	if len([]rune(name)) > domain.MaxNameLength {
		return "", hospitalValidation("医院名称过长（最多 128 字）", field("name", "too long"))
	}
	return name, nil
}

// parseLocation turns the optional pointer pair into a usable centre.
//
// required=true (POST): the pair must be present and pass geo.ValidCoordinates. A hospital created
// without a centre is exactly the 43011 state this page exists to remove, so it is refused here
// rather than left for the fence to discover.
// required=false (PUT): omitting both keeps the stored centre; a half pair is refused, because
// "lat only" has no meaning and silently writing 0/0 would clear a working fence.
func parseLocation(in *HospitalInput, required bool) (float64, float64, error) {
	if in.Lat == nil && in.Lng == nil {
		if required {
			return 0, 0, hospitalValidation(
				"请填写医院定位坐标（签到围栏以此为中心）", field("locationLat", "required"), field("locationLng", "required"))
		}
		return 0, 0, nil
	}
	if in.Lat == nil || in.Lng == nil {
		return 0, 0, hospitalValidation(
			"经纬度须同时填写", field("locationLat", "pair required"), field("locationLng", "pair required"))
	}
	lat, lng := *in.Lat, *in.Lng
	if !geo.ValidCoordinates(lat, lng) {
		// 0/0 is the schema's "no coordinate" sentinel and lat/lng outside the range cannot be a
		// hospital, so both are refused instead of being stored as an unusable fence centre.
		return 0, 0, hospitalValidation(
			"坐标不在可定位范围内（纬度 -90~90、经度 -180~180，且不能为 0/0）",
			field("locationLat", "out of range"), field("locationLng", "out of range"))
	}
	return lat, lng, nil
}

func (s *HospitalService) resolveCounty(ctx context.Context, p httptransport.Principal, requested string) (string, error) {
	countyID, err := httptransport.ResolveCountyScope(p, requested)
	if err != nil {
		return "", err
	}
	if countyID == "" {
		return "", hospitalValidation("请选择所属县区", field("countyId", "required"))
	}
	exists, err := s.repo.CountyExists(ctx, countyID)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", hospitalValidation("县区不存在", field("countyId", "unknown county"))
	}
	return countyID, nil
}

func parseStatus(raw string) (string, error) {
	status := strings.ToUpper(strings.TrimSpace(raw))
	if status == "" {
		return domain.StatusActive, nil
	}
	if !domain.ValidStatus(status) {
		return "", hospitalValidation("状态不合法（可选：ACTIVE / SUSPENDED）", field("status", "unknown status"))
	}
	return status, nil
}

func validateFreeText(in *HospitalInput, name string) error {
	level := domain.NormalizeText(in.Level)
	address := domain.NormalizeText(in.Address)
	if len([]rune(level)) > domain.MaxLevelLength {
		return hospitalValidation("医院等级过长（最多 32 字）", field("level", "too long"))
	}
	if len([]rune(address)) > domain.MaxAddressLength {
		return hospitalValidation("地址过长（最多 255 字）", field("address", "too long"))
	}
	in.Level, in.Address = level, address
	return nil
}

// Create implements POST /api/v1/admin/hospitals (county_manager, or platform_admin through it).
func (s *HospitalService) Create(
	ctx context.Context, p httptransport.Principal, in HospitalInput, meta RequestMeta,
) (*HospitalRow, error) {
	countyID, err := s.resolveCounty(ctx, p, in.CountyID)
	if err != nil {
		return nil, err
	}
	name, err := validateName(in.Name)
	if err != nil {
		return nil, err
	}
	if err := validateFreeText(&in, name); err != nil {
		return nil, err
	}
	lat, lng, err := parseLocation(&in, true)
	if err != nil {
		return nil, err
	}
	status, err := parseStatus(in.Status)
	if err != nil {
		return nil, err
	}
	now := s.now()
	row := &HospitalRow{
		ID: id.New(), CountyID: countyID, Name: name, Level: in.Level, Address: in.Address,
		Lat: lat, Lng: lng, Status: status, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.Insert(ctx, row); err != nil {
		// The repo maps 23505 to ErrHospitalDuplicate; IsUniqueViolation stays as a direct passthrough
		// guard for callers that hand the raw driver error back.
		if errors.Is(err, ErrHospitalDuplicate) || errs.IsUniqueViolation(err) {
			// uq_hospitals_county_name_active: the fence would be ambiguous with two live rows of the
			// same (county, name), so the conflict is the answer, not a retry.
			return nil, errs.Conflict("该县区已存在同名医院")
		}
		return nil, err
	}
	decorate(row)
	s.auditUpsert(ctx, p, row, "create", meta)
	return row, nil
}

// Update implements PUT /api/v1/admin/hospitals/:id. It is a full replace of the editable fields
// (name/level/address/status) plus an optional coordinate pair, which is what the console form sends.
func (s *HospitalService) Update(
	ctx context.Context, p httptransport.Principal, hospitalID string, in HospitalInput, meta RequestMeta,
) (*HospitalRow, error) {
	countyScope, err := httptransport.ResolveCountyScope(p, "")
	if err != nil {
		return nil, err
	}
	current, err := s.repo.Find(ctx, strings.TrimSpace(hospitalID))
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, errs.NotFound("医院不存在")
	}
	if countyScope != "" && current.CountyID != countyScope {
		return nil, errs.Forbidden(errs.CodeForbidden, "无权访问其他县区的数据")
	}
	// The body may omit countyId (it is not editable); when present it must equal the stored one,
	// otherwise a PUT would silently move a hospital to another county and re-key the fence match.
	if requested := strings.TrimSpace(in.CountyID); requested != "" && requested != current.CountyID {
		return nil, hospitalValidation("医院所属县区不可改动，请新建", field("countyId", "immutable"))
	}
	name, err := validateName(in.Name)
	if err != nil {
		return nil, err
	}
	if err := validateFreeText(&in, name); err != nil {
		return nil, err
	}
	lat, lng, err := parseLocation(&in, false)
	if err != nil {
		return nil, err
	}
	status, err := parseStatus(in.Status)
	if err != nil {
		return nil, err
	}
	withLocation := in.Lat != nil && in.Lng != nil
	if withLocation {
		current.Lat, current.Lng = lat, lng
	}
	current.Name, current.Level, current.Address, current.Status = name, in.Level, in.Address, status
	current.UpdatedAt = s.now()
	if err := s.repo.Update(ctx, current, withLocation); err != nil {
		if errors.Is(err, ErrHospitalGone) {
			return nil, errs.NotFound("医院不存在")
		}
		// The repo maps 23505 to ErrHospitalDuplicate; IsUniqueViolation stays as a direct passthrough
		// guard for callers that hand the raw driver error back.
		if errors.Is(err, ErrHospitalDuplicate) || errs.IsUniqueViolation(err) {
			return nil, errs.Conflict("该县区已存在同名医院")
		}
		return nil, err
	}
	decorate(current)
	s.auditUpsert(ctx, p, current, "update", meta)
	return current, nil
}

func (s *HospitalService) auditUpsert(
	ctx context.Context, p httptransport.Principal, row *HospitalRow, mode string, meta RequestMeta,
) {
	if s.audit == nil {
		return
	}
	err := s.audit.Record(ctx, AuditEntry{
		Actor: actor.Actor{
			Type: actor.TypeStaff, ID: p.UserID, Name: p.Name, RoleCode: p.RoleCode,
			CountyID: p.CountyID, Channel: "admin",
		},
		Action: hospitalAuditAction, Resource: "hospital", ResourceID: row.ID,
		CountyID: row.CountyID, RequestID: meta.RequestID, IP: meta.IP,
		Detail: map[string]any{
			"hospitalId": row.ID,
			"countyId":   row.CountyID,
			// hasLocation only reports whether a usable centre exists; the values themselves are not
			// copied into the audit row (they are personal-adjacent location data of a facility).
			"hasLocation": geo.ValidCoordinates(row.Lat, row.Lng),
			"mode":        mode,
		},
	})
	if err != nil {
		log.Printf("[audit] record %s failed: %v", hospitalAuditAction, err)
	}
}
