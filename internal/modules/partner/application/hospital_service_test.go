package application

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// hospRecord is a stored hospitals row plus the soft-delete marker the service never sees: the real
// table hides deleted rows behind WHERE deleted_at = 0, and the double must hide them the same way.
type hospRecord struct {
	row       HospitalRow
	deletedAt int64
}

// hospFake is the HospitalRepo double. It replicates the two SQL semantics the hospital rules lean on
// instead of stubbing them away:
//   - list ordering: ORDER BY created_at DESC, id DESC with a LIMIT limit+1 probe (repo List),
//   - conditional writes: uq_hospitals_county_name_active and WHERE id = ? AND deleted_at = 0, so a
//     row deleted after the read loses the race instead of being resurrected by a blind UPDATE.
//
// Find deliberately returns a copy, which is what makes the read→write window in Update observable.
type hospFake struct {
	mu       sync.Mutex
	rows     map[string]*hospRecord
	counties map[string]bool

	listCounty, listStatus, listCursor string
	listLimit                          int
	inserts, updates, deletes          int

	// insertErr / updateErr inject non-duplicate failures (the 50000 path).
	insertErr, updateErr error

	// afterFind blocks every Find until the test releases the barrier, so a soft delete can be
	// scheduled inside the window a real database would expose.
	afterFind  chan struct{}
	findArrive chan struct{}
	barrier    chan struct{}

	audits []AuditEntry
}

func newHospFake(counties ...string) *hospFake {
	f := &hospFake{rows: map[string]*hospRecord{}, counties: map[string]bool{}}
	for _, c := range counties {
		f.counties[c] = true
	}
	return f
}

func (f *hospFake) List(_ context.Context, countyID, status, cursor string, limit int) ([]HospitalRow, string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCounty, f.listStatus, f.listCursor, f.listLimit = countyID, status, cursor, limit

	all := make([]HospitalRow, 0, len(f.rows))
	for _, rec := range f.rows {
		if rec.deletedAt != 0 {
			continue
		}
		if countyID != "" && rec.row.CountyID != countyID {
			continue
		}
		if status != "" && rec.row.Status != status {
			continue
		}
		all = append(all, rec.row)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].CreatedAt != all[j].CreatedAt {
			return all[i].CreatedAt > all[j].CreatedAt
		}
		return all[i].ID > all[j].ID
	})
	if cursor != "" {
		cur, ok := f.rows[cursor]
		if ok && cur.deletedAt == 0 {
			kept := make([]HospitalRow, 0, len(all))
			for _, r := range all {
				if r.CreatedAt < cur.row.CreatedAt ||
					(r.CreatedAt == cur.row.CreatedAt && r.ID < cur.row.ID) {
					kept = append(kept, r)
				}
			}
			all = kept
		}
	}
	hasMore := len(all) > limit
	if hasMore {
		all = all[:limit]
	}
	next := ""
	if hasMore && len(all) > 0 {
		next = all[len(all)-1].ID
	}
	return all, next, hasMore, nil
}

func (f *hospFake) Find(_ context.Context, id string) (*HospitalRow, error) {
	f.mu.Lock()
	rec, ok := f.rows[id]
	if !ok || rec.deletedAt != 0 {
		f.mu.Unlock()
		return nil, nil
	}
	cp := rec.row
	f.mu.Unlock()

	if f.afterFind != nil {
		// Signal that this writer is inside the read→write window, then park before
		// returning the snapshot: the caller must write from a stale read.
		select {
		case f.findArrive <- struct{}{}:
		default:
		}
		<-f.barrier
	}
	return &cp, nil
}

func (f *hospFake) Insert(_ context.Context, row *HospitalRow) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inserts++
	if f.insertErr != nil {
		return f.insertErr
	}
	if !f.counties[row.CountyID] {
		return fmt.Errorf("foreign key violation on county %s", row.CountyID)
	}
	for _, rec := range f.rows {
		if rec.deletedAt == 0 && rec.row.CountyID == row.CountyID && rec.row.Name == row.Name {
			return ErrHospitalDuplicate
		}
	}
	stored := *row
	f.rows[row.ID] = &hospRecord{row: stored}
	return nil
}

func (f *hospFake) Update(_ context.Context, row *HospitalRow, withLocation bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates++
	if f.updateErr != nil {
		return f.updateErr
	}
	rec, ok := f.rows[row.ID]
	if !ok || rec.deletedAt != 0 {
		return ErrHospitalGone
	}
	for id, other := range f.rows {
		if id == row.ID || other.deletedAt != 0 {
			continue
		}
		if other.row.CountyID == rec.row.CountyID && other.row.Name == row.Name {
			return ErrHospitalDuplicate
		}
	}
	rec.row.Name, rec.row.Level, rec.row.Address = row.Name, row.Level, row.Address
	rec.row.Status, rec.row.UpdatedAt = row.Status, row.UpdatedAt
	if withLocation {
		rec.row.Lat, rec.row.Lng = row.Lat, row.Lng
	}
	return nil
}

func (f *hospFake) CountyExists(_ context.Context, countyID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counties[countyID], nil
}

// softDelete mirrors what a future admin delete will do to the row; there is no delete route yet, so
// tests reach for it directly.
func (f *hospFake) softDelete(id string, at int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletes++
	if rec, ok := f.rows[id]; ok {
		rec.deletedAt = at
	}
}

func (f *hospFake) live(id string) (HospitalRow, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec, ok := f.rows[id]
	if !ok || rec.deletedAt != 0 {
		return HospitalRow{}, false
	}
	return rec.row, true
}

func (f *hospFake) countLive() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, rec := range f.rows {
		if rec.deletedAt == 0 {
			n++
		}
	}
	return n
}

type auditFake struct {
	mu     sync.Mutex
	entries []AuditEntry
	err    error
}

func (a *auditFake) Record(_ context.Context, e AuditEntry) error {
	if a.err != nil {
		return a.err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, e)
	return nil
}

func (a *auditFake) snapshot() []AuditEntry {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]AuditEntry(nil), a.entries...)
}

func staffPrincipal(role, countyID string) httptransport.Principal {
	return httptransport.Principal{
		UserID: "staff-1", ActorType: actor.TypeStaff, Name: "张运营",
		RoleCode: role, CountyID: countyID, Channel: "admin",
	}
}

// newHospitalFixture wires the service at a fixed clock so created/updated stamps are assertable.
func newHospitalFixture(t *testing.T) (*HospitalService, *hospFake, *auditFake) {
	t.Helper()
	f := newHospFake("cnt-1", "cnt-2")
	af := &auditFake{}
	svc := NewHospitalService(f, af)
	svc.now = func() int64 { return 1798000000000 }
	return svc, f, af
}

func f64(v float64) *float64 { return &v }

func codeOf(t *testing.T, err error) int {
	t.Helper()
	appErr, ok := errs.As(err)
	if !ok {
		t.Fatalf("expected AppError, got %v", err)
	}
	return appErr.Code
}

// seedHospital inserts a row straight through the port so a test can start from a known state.
func seedHospital(t *testing.T, f *hospFake, row HospitalRow) {
	t.Helper()
	if err := f.Insert(context.Background(), &row); err != nil {
		t.Fatalf("seed insert %s: %v", row.ID, err)
	}
}

func TestHospitalCreateRejectsUnusableCentre(t *testing.T) {
	cases := []struct {
		name string
		lat  *float64
		lng  *float64
	}{
		{"both omitted", nil, nil},
		{"0/0 sentinel", f64(0), f64(0)},
		{"lat only", f64(30.2), nil},
		{"lng only", nil, f64(120.1)},
		{"lat out of range", f64(91), f64(120.1)},
		{"lng out of range", f64(30.2), f64(181)},
		{"NaN", f64(math.NaN()), f64(120.1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, f, af := newHospitalFixture(t)
			_, err := svc.Create(context.Background(), staffPrincipal("county_manager", "cnt-1"),
				HospitalInput{CountyID: "cnt-1", Name: "县人民医院", Lat: tc.lat, Lng: tc.lng}, RequestMeta{})
			if codeOf(t, err) != errs.CodeValidation {
				t.Fatalf("want 42200 for %s, got %v", tc.name, err)
			}
			if f.countLive() != 0 || f.inserts != 0 {
				t.Fatalf("a rejected create must not write: live=%d inserts=%d", f.countLive(), f.inserts)
			}
			if len(af.snapshot()) != 0 {
				t.Fatalf("a rejected create must not stamp an audit: %+v", af.snapshot())
			}
		})
	}
}

func TestHospitalCreateStoresUsableRowAndAuditsOnce(t *testing.T) {
	svc, f, af := newHospitalFixture(t)
	p := staffPrincipal("county_manager", "cnt-1")
	row, err := svc.Create(context.Background(), p, HospitalInput{
		CountyID: "cnt-1", Name: "  县  人民医院 ", Level: " 二级 ", Address: "建设路 1 号",
		Lat: f64(30.25), Lng: f64(120.15),
	}, RequestMeta{IP: "10.0.0.5", RequestID: "req-1"})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if len([]rune(row.ID)) != 26 {
		t.Fatalf("id must be a 26-char ULID, got %q", row.ID)
	}
	// Whitespace inside the name would break the fence's (county, name) equality match.
	if row.Name != "县 人民医院" {
		t.Fatalf("name must be normalized, got %q", row.Name)
	}
	if row.Status != "ACTIVE" || !row.FenceReady {
		t.Fatalf("a fresh hospital must be ACTIVE and fence-ready: %+v", row)
	}
	if row.CreatedAt != 1798000000000 || row.UpdatedAt != 1798000000000 {
		t.Fatalf("stamps must come from the service clock: %+v", row)
	}
	stored, ok := f.live(row.ID)
	if !ok || stored.Lat != 30.25 || stored.Lng != 120.15 {
		t.Fatalf("centre must be persisted verbatim: %+v ok=%v", stored, ok)
	}

	entries := af.snapshot()
	if len(entries) != 1 {
		t.Fatalf("one create must stamp exactly one audit, got %d", len(entries))
	}
	e := entries[0]
	if e.Action != hospitalAuditAction || e.Resource != "hospital" || e.ResourceID != row.ID {
		t.Fatalf("audit identity mismatch: %+v", e)
	}
	if e.Actor.Type != actor.TypeStaff || e.Actor.ID != p.UserID || e.Actor.Name != p.Name ||
		e.Actor.RoleCode != "county_manager" || e.Actor.Channel != "admin" {
		t.Fatalf("audit actor snapshot must be the staff principal: %+v", e.Actor)
	}
	if e.CountyID != "cnt-1" || e.RequestID != "req-1" || e.IP != "10.0.0.5" {
		t.Fatalf("audit request context mismatch: %+v", e)
	}
	keys := make([]string, 0, len(e.Detail))
	for k := range e.Detail {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if strings.Join(keys, ",") != "countyId,hasLocation,hospitalId,mode" {
		t.Fatalf("detail keys must be the registered set, got %v", keys)
	}
	if e.Detail["hasLocation"] != true || e.Detail["mode"] != "create" {
		t.Fatalf("detail flags mismatch: %+v", e.Detail)
	}
	// §7.4 registers hasLocation, not the coordinates: the values must not reach the audit row.
	raw, err := json.Marshal(e.Detail)
	if err != nil {
		t.Fatalf("marshal detail: %v", err)
	}
	if strings.Contains(string(raw), "30.25") || strings.Contains(string(raw), "120.15") {
		t.Fatalf("coordinates must stay out of the audit detail: %s", raw)
	}
}

func TestHospitalCreateDuplicateCountyNameAnswersConflict(t *testing.T) {
	svc, f, af := newHospitalFixture(t)
	seedHospital(t, f, HospitalRow{ID: "h-existing", CountyID: "cnt-1", Name: "县人民医院",
		Lat: 30.25, Lng: 120.15, Status: "ACTIVE", CreatedAt: 1, UpdatedAt: 1})
	_, err := svc.Create(context.Background(), staffPrincipal("county_manager", "cnt-1"),
		HospitalInput{CountyID: "cnt-1", Name: "县人民医院", Lat: f64(31.1), Lng: f64(121.1)}, RequestMeta{})
	if codeOf(t, err) != errs.CodeConflict {
		t.Fatalf("want 40900, got %v", err)
	}
	if f.countLive() != 1 || len(af.snapshot()) != 0 {
		t.Fatalf("a conflicting create must write nothing: live=%d audits=%d", f.countLive(), len(af.snapshot()))
	}
	// A same-named hospital in another county is legitimate: the fence keys on (county, name).
	other, err := svc.Create(context.Background(), staffPrincipal("platform_admin", ""),
		HospitalInput{CountyID: "cnt-2", Name: "县人民医院", Lat: f64(31.1), Lng: f64(121.1)}, RequestMeta{})
	if err != nil {
		t.Fatalf("cross-county same name must be allowed: %v", err)
	}
	if other.CountyID != "cnt-2" {
		t.Fatalf("platform_admin must honour the requested county: %+v", other)
	}
}

func TestHospitalCreateCountyScopeAndExistence(t *testing.T) {
	ctx := context.Background()
	// platform_admin with no county chosen cannot create (it would key the fence on an empty county).
	svc, f, _ := newHospitalFixture(t)
	_, err := svc.Create(ctx, staffPrincipal("platform_admin", ""),
		HospitalInput{Name: "县医院", Lat: f64(30.2), Lng: f64(120.1)}, RequestMeta{})
	if codeOf(t, err) != errs.CodeValidation {
		t.Fatalf("platform_admin must pick a county, got %v", err)
	}
	// A county_manager may not create into another county even though the body carries countyId.
	_, err = svc.Create(ctx, staffPrincipal("county_manager", "cnt-1"),
		HospitalInput{CountyID: "cnt-2", Name: "县医院", Lat: f64(30.2), Lng: f64(120.1)}, RequestMeta{})
	if codeOf(t, err) != errs.CodeForbidden {
		t.Fatalf("want 40300, got %v", err)
	}
	// An unknown county is refused before the insert, so the FK failure never reaches the caller.
	_, err = svc.Create(ctx, staffPrincipal("platform_admin", ""),
		HospitalInput{CountyID: "cnt-9", Name: "县医院", Lat: f64(30.2), Lng: f64(120.1)}, RequestMeta{})
	if codeOf(t, err) != errs.CodeValidation {
		t.Fatalf("unknown county must be 42200, got %v", err)
	}
	if f.inserts != 0 {
		t.Fatalf("no scope rejection may insert, got %d", f.inserts)
	}
}

func TestHospitalListOrderingCursorAndDerivedFlags(t *testing.T) {
	svc, f, _ := newHospitalFixture(t)
	// Two rows share created_at on purpose: only the id DESC tie-break makes the cursor stable, and a
	// double that returned insertion order would pass a weaker fake.
	seedHospital(t, f, HospitalRow{ID: "01HZ", CountyID: "cnt-1", Name: "甲医院", Status: "ACTIVE",
		Lat: 30.1, Lng: 120.1, CreatedAt: 500, UpdatedAt: 500})
	seedHospital(t, f, HospitalRow{ID: "02HZ", CountyID: "cnt-1", Name: "乙医院", Status: "ACTIVE",
		Lat: 30.2, Lng: 120.2, CreatedAt: 500, UpdatedAt: 500})
	seedHospital(t, f, HospitalRow{ID: "03HZ", CountyID: "cnt-1", Name: "丙医院", Status: "SUSPENDED",
		Lat: 30.3, Lng: 120.3, CreatedAt: 700, UpdatedAt: 700})
	seedHospital(t, f, HospitalRow{ID: "04HZ", CountyID: "cnt-2", Name: "丁医院", Status: "ACTIVE",
		Lat: 0, Lng: 0, CreatedAt: 600, UpdatedAt: 600})
	f.softDelete("04HZ", 900)

	res, err := svc.List(context.Background(), "cnt-1", "", "", 2)
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if len(res.Items) != 2 || res.Items[0].ID != "03HZ" || res.Items[1].ID != "02HZ" {
		t.Fatalf("want created_at DESC then id DESC, got %v", strings.Join(ids(res.Items), ","))
	}
	if res.NextCursor != "02HZ" || !res.HasMore {
		t.Fatalf("cursor must be the last row of the page: %+v", res)
	}
	// SUSPENDED rows stay readable but must say the fence cannot resolve them.
	if res.Items[0].FenceReady {
		t.Fatalf("a suspended hospital must not claim fence readiness: %+v", res.Items[0])
	}

	page2, err := svc.List(context.Background(), "cnt-1", "", res.NextCursor, 2)
	if err != nil {
		t.Fatalf("page 2 failed: %v", err)
	}
	if strings.Join(ids(page2.Items), ",") != "01HZ" || page2.HasMore {
		t.Fatalf("page 2 must finish the county: %v hasMore=%v", ids(page2.Items), page2.HasMore)
	}
	if page2.NextCursor != "" {
		t.Fatalf("the last page must return an empty cursor, got %q", page2.NextCursor)
	}

	// Deleted rows are invisible to the all-county listing too.
	all, err := svc.List(context.Background(), "", "", "", 50)
	if err != nil {
		t.Fatalf("all list failed: %v", err)
	}
	for _, r := range all.Items {
		if r.ID == "04HZ" {
			t.Fatalf("soft-deleted row leaked into the list")
		}
	}

	// status filter is passed through and validated; limit is clamped to the repo convention.
	if _, err := svc.List(context.Background(), "", "BOGUS", "", 10); codeOf(t, err) != errs.CodeValidation {
		t.Fatalf("unknown status must be 42200, got %v", err)
	}
	if _, err := svc.List(context.Background(), "", "active", "", 10); err != nil {
		t.Fatalf("status must be case-insensitive: %v", err)
	}
	if f.listStatus != "ACTIVE" {
		t.Fatalf("status must be upper-cased for the SQL predicate, got %q", f.listStatus)
	}
	if _, err := svc.List(context.Background(), "", "", "", 0); err != nil || f.listLimit != 50 {
		t.Fatalf("default limit must be 50, got %d (err=%v)", f.listLimit, err)
	}
	if _, err := svc.List(context.Background(), "", "", "", 5000); err != nil || f.listLimit != 100 {
		t.Fatalf("limit must cap at 100, got %d (err=%v)", f.listLimit, err)
	}
}

func TestHospitalDetailScope(t *testing.T) {
	svc, f, _ := newHospitalFixture(t)
	seedHospital(t, f, HospitalRow{ID: "h1", CountyID: "cnt-2", Name: "邻县医院", Status: "ACTIVE",
		Lat: 30.1, Lng: 120.1, CreatedAt: 1, UpdatedAt: 1})
	// Another county's id answers 404, not 403: the route must not confirm which ids exist.
	if _, err := svc.Detail(context.Background(), "cnt-1", "h1"); codeOf(t, err) != errs.CodeNotFound {
		t.Fatalf("cross-county detail must be 40400, got %v", err)
	}
	row, err := svc.Detail(context.Background(), "", "h1")
	if err != nil {
		t.Fatalf("platform_admin detail failed: %v", err)
	}
	if !row.FenceReady || row.AgreementID != "" {
		t.Fatalf("detail must carry the derived flag and an empty agreement: %+v", row)
	}
	if _, err := svc.Detail(context.Background(), "", "nope"); codeOf(t, err) != errs.CodeNotFound {
		t.Fatalf("missing id must be 40400, got %v", err)
	}
}

func TestHospitalUpdateRules(t *testing.T) {
	ctx := context.Background()
	p := staffPrincipal("county_manager", "cnt-1")

	svc, f, af := newHospitalFixture(t)
	seedHospital(t, f, HospitalRow{ID: "h1", CountyID: "cnt-1", Name: "县人民医院", Level: "二级",
		Address: "建设路 1 号", Status: "ACTIVE", Lat: 30.25, Lng: 120.15, CreatedAt: 1, UpdatedAt: 1})

	// A rename that omits the coordinate pair must keep the stored centre (withLocation=false).
	row, err := svc.Update(ctx, p, "h1", HospitalInput{Name: "县人民医院（东院）", Level: "三级"}, RequestMeta{})
	if err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	if row.Lat != 30.25 || row.Lng != 120.15 {
		t.Fatalf("an omitted pair must not clear the fence centre: %+v", row)
	}
	if row.Level != "三级" || row.Address != "" || row.Status != "ACTIVE" {
		t.Fatalf("PUT is a full replace of the editable fields: %+v", row)
	}
	if f.updates != 1 {
		t.Fatalf("want one conditional update, got %d", f.updates)
	}

	// Half a pair is refused rather than silently writing a 0/0 fence.
	_, err = svc.Update(ctx, p, "h1", HospitalInput{Name: "县人民医院（东院）", Lat: f64(31.0)}, RequestMeta{})
	if codeOf(t, err) != errs.CodeValidation {
		t.Fatalf("half pair must be 42200, got %v", err)
	}
	// The body cannot move a hospital to another county; that would re-key the fence match.
	_, err = svc.Update(ctx, p, "h1", HospitalInput{CountyID: "cnt-2", Name: "X"}, RequestMeta{})
	if codeOf(t, err) != errs.CodeValidation {
		t.Fatalf("county change must be 42200, got %v", err)
	}
	// A PUT against an id that is not live answers 404 without reaching the repo.
	_, err = svc.Update(ctx, p, "h-other", HospitalInput{Name: "X"}, RequestMeta{})
	if codeOf(t, err) != errs.CodeNotFound {
		t.Fatalf("missing row must be 40400, got %v", err)
	}
	if f.updates != 1 {
		t.Fatalf("a missing row must not reach the update statement, got %d", f.updates)
	}
	entries := af.snapshot()
	if len(entries) != 1 || entries[0].Detail["mode"] != "update" {
		t.Fatalf("only the accepted write stamps an audit: %+v", entries)
	}

	// Cross-county on an existing row is 403 (the caller proved the id exists through Casbin already).
	svc2, f2, _ := newHospitalFixture(t)
	seedHospital(t, f2, HospitalRow{ID: "h2", CountyID: "cnt-2", Name: "邻县医院", Status: "ACTIVE",
		Lat: 30.1, Lng: 120.1, CreatedAt: 1, UpdatedAt: 1})
	if _, err := svc2.Update(ctx, p, "h2", HospitalInput{Name: "X"}, RequestMeta{}); codeOf(t, err) != errs.CodeForbidden {
		t.Fatalf("cross-county update must be 40300, got %v", err)
	}
	if f2.updates != 0 {
		t.Fatalf("a scoped-out update must not reach the repo, got %d", f2.updates)
	}

	// Renaming onto a live neighbour's name collides with the partial unique index.
	svc3, f3, af3 := newHospitalFixture(t)
	seedHospital(t, f3, HospitalRow{ID: "a", CountyID: "cnt-1", Name: "甲医院", Status: "ACTIVE",
		Lat: 30.1, Lng: 120.1, CreatedAt: 1, UpdatedAt: 1})
	seedHospital(t, f3, HospitalRow{ID: "b", CountyID: "cnt-1", Name: "乙医院", Status: "ACTIVE",
		Lat: 30.2, Lng: 120.2, CreatedAt: 2, UpdatedAt: 2})
	if _, err := svc3.Update(ctx, p, "b", HospitalInput{Name: "甲医院"}, RequestMeta{}); codeOf(t, err) != errs.CodeConflict {
		t.Fatalf("duplicate rename must be 40900, got %v", err)
	}
	if len(af3.snapshot()) != 0 {
		t.Fatalf("a rejected rename must not stamp an audit")
	}

	// An unclassifiable repo failure surfaces as-is (never as a fabricated 200).
	svc4, f4, af4 := newHospitalFixture(t)
	seedHospital(t, f4, HospitalRow{ID: "c", CountyID: "cnt-1", Name: "丙医院", Status: "ACTIVE",
		Lat: 30.3, Lng: 120.3, CreatedAt: 3, UpdatedAt: 3})
	f4.updateErr = fmt.Errorf("connection reset")
	if _, err := svc4.Update(ctx, p, "c", HospitalInput{Name: "丙医院"}, RequestMeta{}); err == nil {
		t.Fatalf("repo failure must surface")
	} else if _, ok := errs.As(err); ok {
		t.Fatalf("an unmapped repo error must not be dressed as an AppError: %v", err)
	}
	if len(af4.snapshot()) != 0 {
		t.Fatalf("a failed write must not stamp an audit")
	}
}

// TestHospitalUpdateCannotResurrectSoftDeletedRow parks a soft delete inside the read→write window of
// eight concurrent PUTs. The fake applies the guard at statement time, so this is a single-winner test
// of the conditional UPDATE, not a data-race test — go test -race is unavailable on this machine.
func TestHospitalUpdateCannotResurrectSoftDeletedRow(t *testing.T) {
	svc, f, af := newHospitalFixture(t)
	seedHospital(t, f, HospitalRow{ID: "h1", CountyID: "cnt-1", Name: "县人民医院", Status: "ACTIVE",
		Lat: 30.25, Lng: 120.15, CreatedAt: 1, UpdatedAt: 1})

	const n = 8
	f.afterFind = make(chan struct{})
	f.findArrive = make(chan struct{}, n)
	f.barrier = make(chan struct{})

	var wg sync.WaitGroup
	codes := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := svc.Update(context.Background(), staffPrincipal("county_manager", "cnt-1"), "h1",
				HospitalInput{Name: fmt.Sprintf("县人民医院 %d", i)}, RequestMeta{})
			if appErr, ok := errs.As(err); ok {
				codes[i] = appErr.Code
				return
			}
			codes[i] = 0
		}(i)
	}
	for i := 0; i < n; i++ { // park every writer inside its read window, or fail instead of hanging
		select {
		case <-f.findArrive:
		case <-time.After(5 * time.Second):
			close(f.barrier)
			t.Fatalf("only %d of %d writers reached the read window", i, n)
		}
	}
	f.softDelete("h1", 2000) // the delete wins the window
	close(f.barrier)         // release all eight writes against a now-dead row
	wg.Wait()

	f.mu.Lock()
	updates := f.updates
	deletes := f.deletes
	f.mu.Unlock()
	if updates != n || deletes != 1 {
		t.Fatalf("all %d writes must reach the guard, got updates=%d deletes=%d", n, updates, deletes)
	}
	for i, c := range codes {
		if c != errs.CodeNotFound {
			t.Fatalf("writer %d lost the race but answered code %d", i, c)
		}
	}
	if _, alive := f.live("h1"); alive {
		t.Fatalf("a lost update must not resurrect a soft-deleted row")
	}
	if len(af.snapshot()) != 0 {
		t.Fatalf("no losing write may stamp HOSPITAL_UPSERT: %+v", af.snapshot())
	}
	// Control arm: without the delete the same eight PUTs all succeed and the row keeps the guard.
	svc2, f2, af2 := newHospitalFixture(t)
	seedHospital(t, f2, HospitalRow{ID: "h2", CountyID: "cnt-1", Name: "县人民医院", Status: "ACTIVE",
		Lat: 30.25, Lng: 120.15, CreatedAt: 1, UpdatedAt: 1})
	var wg2 sync.WaitGroup
	for i := 0; i < n; i++ {
		wg2.Add(1)
		go func(i int) {
			defer wg2.Done()
			if _, err := svc2.Update(context.Background(), staffPrincipal("county_manager", "cnt-1"), "h2",
				HospitalInput{Name: fmt.Sprintf("县人民医院 %d", i)}, RequestMeta{}); err != nil {
				t.Errorf("control writer %d failed: %v", i, err)
			}
		}(i)
	}
	wg2.Wait()
	if got := len(af2.snapshot()); got != n {
		t.Fatalf("control arm: %d accepted writes must stamp %d audits, got %d", n, n, got)
	}
	if _, alive := f2.live("h2"); !alive {
		t.Fatalf("control arm: the row must stay live")
	}
}

func ids(items []HospitalRow) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}
