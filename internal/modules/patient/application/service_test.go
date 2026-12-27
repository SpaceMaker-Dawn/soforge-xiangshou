package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"guard-care/internal/modules/patient/domain"
	"guard-care/internal/shared/kernel/actor"
	appctx "guard-care/internal/shared/kernel/appctx"
	"guard-care/internal/shared/kernel/errs"
)

// memRepo is an in-memory domain.Repository for service tests.
type memRepo struct {
	customers   map[string]*domain.CustomerRef // userID -> customer
	patients    map[string]*domain.Patient
	relations   map[string]*domain.Relation // patientID|customerID
	sensitive   map[string][]byte
	invitations map[string]*domain.Invitation
	now         int64
}

func newMemRepo() *memRepo {
	return &memRepo{
		customers: map[string]*domain.CustomerRef{}, patients: map[string]*domain.Patient{},
		relations: map[string]*domain.Relation{}, sensitive: map[string][]byte{}, invitations: map[string]*domain.Invitation{},
		now: 1798279200000,
	}
}

func (m *memRepo) EnsureCustomer(_ context.Context, userID string, _ int64) (*domain.CustomerRef, error) {
	if c, ok := m.customers[userID]; ok {
		return c, nil
	}
	c := &domain.CustomerRef{ID: "cust-" + userID, Name: "家属", CountyID: "county-1"}
	m.customers[userID] = c
	return c, nil
}
func (m *memRepo) CustomerPhone(context.Context, string) (string, string, error) {
	return "enc:13800001111", "hash:13800001111", nil
}
func (m *memRepo) ListVisible(_ context.Context, customerID string, _ int64) ([]domain.PatientCardRow, error) {
	var out []domain.PatientCardRow
	for _, p := range m.patients {
		if r, ok := m.relations[p.ID+"|"+customerID]; ok && r.Status == domain.StatusActive {
			out = append(out, domain.PatientCardRow{ID: p.ID, Name: p.Name, RelationCode: r.RelationCode, RelationLabel: r.RelationLabel, MyRole: r.Role, IsDefault: r.IsDefault, BirthYear: p.BirthYear, Gender: p.Gender, CountyName: "青禾县"})
		}
	}
	return out, nil
}
func (m *memRepo) CountCreated(_ context.Context, customerID string) (int, error) {
	n := 0
	for _, p := range m.patients {
		if p.CustomerID == customerID {
			n++
		}
	}
	return n, nil
}
func (m *memRepo) GetPatient(_ context.Context, id string) (*domain.Patient, error) { return m.patients[id], nil }
func (m *memRepo) CountyName(_ context.Context, id string) (string, error) {
	if id == "county-1" {
		return "青禾县", nil
	}
	return "", nil
}
func (m *memRepo) GetRelation(_ context.Context, patientID, customerID string) (*domain.Relation, error) {
	return m.relations[patientID+"|"+customerID], nil
}
func (m *memRepo) ListActiveMembers(_ context.Context, patientID string) ([]domain.MemberRow, error) {
	var out []domain.MemberRow
	for _, r := range m.relations {
		if r.PatientID == patientID && r.Status == domain.StatusActive {
			out = append(out, domain.MemberRow{MemberID: r.ID, Name: r.CustomerID, RelationCode: r.RelationCode, RelationLabel: r.RelationLabel, Role: r.Role, JoinedAt: r.JoinedAt})
		}
	}
	return out, nil
}
func (m *memRepo) CountActiveMembers(ctx context.Context, patientID string) (int, error) {
	rows, _ := m.ListActiveMembers(ctx, patientID)
	return len(rows), nil
}
func (m *memRepo) CreatePatientWithOwner(_ context.Context, p *domain.Patient, r *domain.Relation) error {
	if _, ok := m.patients[p.ID]; ok {
		return errs.Conflict("duplicate")
	}
	cnt := 0
	for _, q := range m.patients {
		if q.CustomerID == p.CustomerID {
			cnt++
		}
	}
	p.IsDefault = cnt == 0
	r.IsDefault = p.IsDefault
	m.patients[p.ID] = p
	m.relations[p.ID+"|"+r.CustomerID] = r
	return nil
}
func (m *memRepo) UpdatePatient(_ context.Context, p *domain.Patient) error {
	m.patients[p.ID] = p
	return nil
}
func (m *memRepo) UpdateRelation(_ context.Context, r *domain.Relation) error {
	m.relations[r.PatientID+"|"+r.CustomerID] = r
	return nil
}
func (m *memRepo) SetRelationDefault(_ context.Context, patientID, customerID string, _ int64) error {
	for k, r := range m.relations {
		if r.CustomerID == customerID {
			r.IsDefault = k == patientID+"|"+customerID
		}
	}
	return nil
}
func (m *memRepo) HasActiveOrders(context.Context, string) (bool, error) { return false, nil }
func (m *memRepo) SoftDeletePatient(_ context.Context, patientID string, _ int64) error {
	delete(m.patients, patientID)
	return nil
}
func (m *memRepo) GetSensitive(_ context.Context, patientID string) ([]byte, int, bool, error) {
	b, ok := m.sensitive[patientID]
	return b, 1, ok, nil
}
func (m *memRepo) UpsertSensitive(_ context.Context, patientID string, enc []byte, _ int, _ string, _ int64) error {
	m.sensitive[patientID] = enc
	return nil
}
func (m *memRepo) CreateInvitation(_ context.Context, patientID, inviter, codeHash string, now, expiresAt int64) error {
	m.invitations[codeHash] = &domain.Invitation{ID: "inv-" + codeHash[:6], PatientID: patientID, InviterCustomerID: inviter, CodeHash: codeHash, ExpiresAt: expiresAt, Status: "PENDING"}
	return nil
}
func (m *memRepo) FindInvitationByHash(_ context.Context, codeHash string) (*domain.Invitation, error) {
	return m.invitations[codeHash], nil
}
func (m *memRepo) AcceptInvitation(ctx context.Context, patientID, inviter, invitationID, customerID, relationCode, relationLabel string, now int64) (*domain.Relation, error) {
	inv := m.invitations[invitationID]
	if inv == nil {
		for _, v := range m.invitations {
			if v.ID == invitationID {
				inv = v
			}
		}
	}
	if inv == nil || inv.Status != "PENDING" {
		return nil, domain.ErrInvitationInvalid
	}
	n, _ := m.CountActiveMembers(ctx, patientID)
	if n >= domain.MaxActiveMembers {
		return nil, domain.ErrMemberLimitReached
	}
	if r, ok := m.relations[patientID+"|"+customerID]; ok && r.Status == domain.StatusActive {
		return nil, domain.ErrAlreadyMember
	}
	r := &domain.Relation{ID: "rel-" + customerID, PatientID: patientID, CustomerID: customerID, RelationCode: relationCode, RelationLabel: relationLabel, Role: domain.RoleMember, Status: domain.StatusActive, JoinedAt: now}
	m.relations[patientID+"|"+customerID] = r
	inv.Status = "ACCEPTED"
	return r, nil
}
func (m *memRepo) RemoveMember(_ context.Context, patientID, memberID string, _ int64) (int64, error) {
	for _, r := range m.relations {
		if r.PatientID == patientID && r.ID == memberID && r.Status == domain.StatusActive {
			r.Status = domain.StatusRemoved
			return 1, nil
		}
	}
	return 0, nil
}
func (m *memRepo) LeavePatient(_ context.Context, patientID, customerID string, _ int64) (int64, error) {
	if r, ok := m.relations[patientID+"|"+customerID]; ok {
		r.Status = domain.StatusExited
		return 1, nil
	}
	return 0, nil
}
func (m *memRepo) HospitalCounty(_ context.Context, hospitalID string) (string, bool, error) {
	return "county-1", hospitalID == "h-1", nil
}

type fakeSMS struct {
	code map[string]string
}

func (f *fakeSMS) SendPatientCode(_ context.Context, phoneHash, _ , scene string) (string, error) {
	f.code[scene+":"+phoneHash] = "123456"
	return "123456", nil
}
func (f *fakeSMS) VerifyPatientCode(_ context.Context, phoneHash, scene, code string) bool {
	return f.code[scene+":"+phoneHash] == code
}
func (f *fakeSMS) DevEcho() bool { return true }

type fakeCipher struct{}

func (fakeCipher) Encrypt(p string) (string, error) { return "enc:" + p, nil }
func (fakeCipher) Decrypt(e string) (string, error) { return strings.TrimPrefix(e, "enc:"), nil }
func (fakeCipher) PhoneHashFor(string) string       { return "" }

func newPatientSvc() (*Service, *memRepo, *fakeSMS) {
	repo := newMemRepo()
	sms := &fakeSMS{code: map[string]string{}}
	svc := NewService(repo, nil, nil, sms, fakeCipher{}, nil)
	return svc, repo, sms
}

func customerPrincipal(userID string) appctx.Principal {
	return appctx.Principal{UserID: userID, ActorType: actor.TypeCustomer, RoleCode: "customer", Channel: "app"}
}

func wantCode(t *testing.T, err error, code int) {
	t.Helper()
	var ae *errs.AppError
	if !errors.As(err, &ae) || ae.Code != code {
		t.Fatalf("want code %d, got %v", code, err)
	}
}

func TestCreatePatientRulesAndList(t *testing.T) {
	svc, _, _ := newPatientSvc()
	ctx := context.Background()
	p := customerPrincipal("u1")
	in := CreatePatientInput{Name: "李桂兰", Gender: "女", BirthYear: 1958, RelationCode: "CHILD", RelationLabel: "女儿", CountyID: "county-1"}
	res, err := svc.Create(ctx, p, in, RequestMeta{})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if res.Patient.Name != "李桂兰" || res.Patient.MyRole != "OWNER" || !res.Patient.IsDefault || res.Patient.Age != 68 {
		t.Fatalf("unexpected detail: %+v", res.Patient)
	}
	list, err := svc.List(ctx, p)
	if err != nil || len(list.Items) != 1 || list.Items[0].NameMasked != "李**" || list.Items[0].RelationText != "女儿" {
		t.Fatalf("list: %+v %v", list, err)
	}
	// invalid relation
	if _, err := svc.Create(ctx, p, CreatePatientInput{Name: "a", Gender: "男", BirthYear: 1960, RelationCode: "NOPE", CountyID: "county-1"}, RequestMeta{}); err == nil {
		t.Fatalf("invalid relation must be rejected")
	}
	// unknown county
	_, err = svc.Create(ctx, p, CreatePatientInput{Name: "a", Gender: "男", BirthYear: 1960, RelationCode: "FATHER", CountyID: "nope"}, RequestMeta{})
	wantCode(t, err, errs.CodeValidation)
}

func TestSensitiveRevealRequiresSmsAndMemberLimit(t *testing.T) {
	svc, repo, sms := newPatientSvc()
	ctx := context.Background()
	owner := customerPrincipal("u1")
	res, err := svc.Create(ctx, owner, CreatePatientInput{Name: "李桂兰", Gender: "女", BirthYear: 1958, RelationCode: "CHILD", CountyID: "county-1"}, RequestMeta{})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	pid := res.Patient.ID
	if _, err := svc.UpdateSensitive(ctx, customerPrincipal("u2"), pid, SensitiveUpdateInput{}, RequestMeta{}); err == nil {
		t.Fatalf("non-member update must fail")
	}
	// owner sends UPDATE sms
	if _, err := svc.SendSensitiveSms(ctx, owner, pid, SensitiveSmsInput{Scene: "UPDATE"}); err != nil {
		t.Fatalf("sms: %v", err)
	}
	code := sms.code["UPDATE:hash:13800001111"]
	upd := SensitiveUpdateInput{Code: code, IDCardNo: "330825199001012418", MedicalSummary: "高血压"}
	out, err := svc.UpdateSensitive(ctx, owner, pid, upd, RequestMeta{})
	if err != nil || len(out.Fields) != 2 {
		t.Fatalf("update sensitive: %+v %v", out, err)
	}
	// reveal with wrong code fails 20008
	_, err = svc.RevealSensitive(ctx, owner, pid, RevealInput{Code: "000000"})
	wantCode(t, err, errs.CodeSMSCodeInvalid)
	if _, err := svc.SendSensitiveSms(ctx, owner, pid, SensitiveSmsInput{Scene: "REVEAL"}); err != nil {
		t.Fatalf("sms reveal: %v", err)
	}
	rev, err := svc.RevealSensitive(ctx, owner, pid, RevealInput{Code: sms.code["REVEAL:hash:13800001111"]})
	if err != nil || rev.IDCardNo != "330825199001012418" {
		t.Fatalf("reveal: %+v %v", rev, err)
	}
	// detail masks sensitive fields for everyone
	det, err := svc.Detail(ctx, owner, pid)
	if err != nil || det.Patient.Name != "李桂兰" || det.SensitiveMasked.IDCardMasked != "330825********2418" {
		t.Fatalf("detail: %+v %v", det.Patient, err)
	}
	// invitation flow: owner creates code; member accepts
	inv, err := svc.CreateInvitation(ctx, owner, pid, RequestMeta{})
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	member := customerPrincipal("u2")
	acc, err := svc.AcceptInvitation(ctx, member, inv.Code, AcceptInvitationInput{RelationCode: "SPOUSE"}, RequestMeta{})
	if err != nil || acc.MyRole != "MEMBER" || acc.PatientID != pid {
		t.Fatalf("accept: %+v %v", acc, err)
	}
	// member sees masked name; owner sees real name
	md, _ := svc.Detail(ctx, member, pid)
	if md.Patient.Name != "李**" || !md.Permissions.CanRevealSensitive || md.Permissions.CanEdit {
		t.Fatalf("member detail: %+v", md.Patient)
	}
	// reuse code -> 48003
	_, err = svc.AcceptInvitation(ctx, customerPrincipal("u3"), inv.Code, AcceptInvitationInput{RelationCode: "FATHER"}, RequestMeta{})
	wantCode(t, err, errs.CodePatientInvitationInvalid)
	// owner cannot leave
	err = svc.Leave(ctx, owner, pid, RequestMeta{})
	wantCode(t, err, errs.CodeValidation)
	// repeat accept -> 40900 when a fresh code is generated
	inv2, _ := svc.CreateInvitation(ctx, owner, pid, RequestMeta{})
	_, err = svc.AcceptInvitation(ctx, member, inv2.Code, AcceptInvitationInput{RelationCode: "SPOUSE"}, RequestMeta{})
	wantCode(t, err, errs.CodeConflict)
	// member count: fill to 6 then invite -> 48002
	for i := 0; i < 4; i++ {
		uid := "u" + string(rune('4'+i))
		inv, _ := svc.CreateInvitation(ctx, owner, pid, RequestMeta{})
		if _, err := svc.AcceptInvitation(ctx, customerPrincipal(uid), inv.Code, AcceptInvitationInput{RelationCode: "FATHER"}, RequestMeta{}); err != nil {
			t.Fatalf("accept %s: %v", uid, err)
		}
	}
	if n, _ := repo.CountActiveMembers(ctx, pid); n != 6 {
		t.Fatalf("active members = %d, want 6", n)
	}
	_, err = svc.CreateInvitation(ctx, owner, pid, RequestMeta{})
	wantCode(t, err, errs.CodePatientMemberLimitReached)
	// remove a member then leave
	members, _ := svc.Members(ctx, owner, pid)
	memberID := ""
	for _, m := range members.Items {
		if m.Role == "MEMBER" {
			memberID = m.MemberID
		}
	}
	if err := svc.RemoveMember(ctx, owner, pid, memberID, RequestMeta{}); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	if err := svc.RemoveMember(ctx, owner, pid, members.Items[0].MemberID, RequestMeta{}); err == nil {
		// members.Items ordering follows map iteration; ensure owner row is rejected when targeted
		for _, m := range members.Items {
			if m.Role == "OWNER" {
				err = svc.RemoveMember(ctx, owner, pid, m.MemberID, RequestMeta{})
				wantCode(t, err, errs.CodeValidation)
			}
		}
	}
}
