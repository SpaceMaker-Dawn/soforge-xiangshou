package application

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

// ownedRow keeps the fake's isolation key next to the row so ListByCaregiver/FindByFile can honour it
// (the production row type has no caregiver_id field: it is the caller's scope, not payload).
type ownedRow struct {
	owner string
	row   CredentialRow
}

type credRepoFake struct {
	rows    []ownedRow
	inserts int
	last    *CredentialRow
}

func (f *credRepoFake) ListByCaregiver(_ context.Context, caregiverID string) ([]CredentialRow, error) {
	out := make([]CredentialRow, 0, len(f.rows))
	for _, r := range f.rows {
		if r.owner == caregiverID {
			out = append(out, r.row)
		}
	}
	return out, nil
}

func (f *credRepoFake) FindByFile(_ context.Context, caregiverID, fileID string) (*CredentialRow, error) {
	for i := range f.rows {
		if f.rows[i].owner == caregiverID && f.rows[i].row.FileID == fileID {
			row := f.rows[i].row
			return &row, nil
		}
	}
	return nil, nil
}

func (f *credRepoFake) Insert(_ context.Context, caregiverID string, row *CredentialRow) error {
	f.inserts++
	f.last = row
	f.rows = append(f.rows, ownedRow{owner: caregiverID, row: *row})
	return nil
}

type fileVerifierFake struct {
	file *CredentialFile
	err  error
}

func (f *fileVerifierFake) VerifyCredentialFile(context.Context, string, string) (*CredentialFile, error) {
	return f.file, f.err
}

func credService(rows []ownedRow, file *CredentialFile, verr error) (*CredentialService, *credRepoFake) {
	repo := &credRepoFake{rows: rows}
	return NewCredentialService(repo, &fileVerifierFake{file: file, err: verr}), repo
}

func cgPrincipal() httptransport.Principal {
	return httptransport.Principal{
		UserID: "01ACC", CaregiverID: "01CG", ActorType: actor.TypeCaregiver, Name: "张守护",
	}
}

func wantCredCode(t *testing.T, err error, code, status int) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	var ae *errs.AppError
	if !errors.As(err, &ae) {
		t.Fatalf("expected *errs.AppError, got %T %v", err, err)
	}
	if ae.Code != code || ae.HTTPStatus != status {
		t.Fatalf("got code=%d status=%d, want code=%d status=%d (%v)", ae.Code, ae.HTTPStatus, code, status, err)
	}
}

// TestCredentialSubmitRefusesSelfReview is the AGENTS.md §2.5 hard gate: the caregiver may submit
// evidence, never grant themselves validity. A body carrying verified / verifiedAt / verifiedBy is
// refused before anything else is checked, and nothing is written.
func TestCredentialSubmitRefusesSelfReview(t *testing.T) {
	svc, repo := credService(nil, &CredentialFile{ID: "01FILE"}, nil)
	in := CredentialSubmitInput{Type: CredHealthCert, FileID: "01FILE", Note: "刚办的健康证"}
	now := int64(1735000000000)
	yes := true

	for name, mut := range map[string]func(*CredentialSubmitInput){
		"verified":     func(i *CredentialSubmitInput) { i.Verified = &yes },
		"verifiedAt":   func(i *CredentialSubmitInput) { i.VerifiedAt = &now },
		"verifiedBy":   func(i *CredentialSubmitInput) { i.VerifiedBy = ptr("01STAFF") },
	} {
		t.Run(name, func(t *testing.T) {
			mut(&in)
			_, err := svc.Submit(context.Background(), cgPrincipal(), in)
			wantCredCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
			if !strings.Contains(err.Error(), "接单端不能自行标记已核验") {
				t.Fatalf("the refusal must name the reviewer-side ownership, got %v", err)
			}
			if repo.inserts != 0 {
				t.Fatalf("a self-review attempt must not write, got %d inserts", repo.inserts)
			}
		})
		in = CredentialSubmitInput{Type: CredHealthCert, FileID: "01FILE", Note: "刚办的健康证"}
	}
}

func ptr(s string) *string { return &s }

// TestCredentialSubmitValidation locks the remaining refusals and the stored 待审核 state.
func TestCredentialSubmitValidation(t *testing.T) {
	ctx := context.Background()
	good := &CredentialFile{ID: "01FILE", SizeBytes: 1024, ContentType: "image/jpeg"}

	t.Run("non-caregiver channel", func(t *testing.T) {
		svc, _ := credService(nil, good, nil)
		p := cgPrincipal()
		p.ActorType = actor.TypeStaff
		_, err := svc.Submit(ctx, p, CredentialSubmitInput{Type: CredHealthCert, FileID: "01FILE"})
		wantCredCode(t, err, errs.CodeUnauthorized, http.StatusUnauthorized)
	})
	t.Run("session without caregiver profile", func(t *testing.T) {
		svc, _ := credService(nil, good, nil)
		p := cgPrincipal()
		p.CaregiverID = "   "
		_, err := svc.Submit(ctx, p, CredentialSubmitInput{Type: CredHealthCert, FileID: "01FILE"})
		wantCredCode(t, err, errs.CodeUnauthorized, http.StatusUnauthorized)
	})
	t.Run("unknown type", func(t *testing.T) {
		svc, repo := credService(nil, good, nil)
		_, err := svc.Submit(ctx, cgPrincipal(), CredentialSubmitInput{Type: "NURSE_LICENSE", FileID: "01FILE"})
		wantCredCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if repo.inserts != 0 {
			t.Fatal("an unknown type must not be stored")
		}
	})
	t.Run("missing file", func(t *testing.T) {
		svc, _ := credService(nil, good, nil)
		_, err := svc.Submit(ctx, cgPrincipal(), CredentialSubmitInput{Type: CredHealthCert, FileID: "  "})
		wantCredCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
	})
	t.Run("note too long", func(t *testing.T) {
		svc, repo := credService(nil, good, nil)
		_, err := svc.Submit(ctx, cgPrincipal(), CredentialSubmitInput{
			Type: CredHealthCert, FileID: "01FILE", Note: strings.Repeat("长", maxCredentialNoteRunes+1),
		})
		wantCredCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if repo.inserts != 0 {
			t.Fatal("an over-long note must not be stored")
		}
	})
	t.Run("file not verified by the server", func(t *testing.T) {
		svc, repo := credService(nil, nil, nil)
		_, err := svc.Submit(ctx, cgPrincipal(), CredentialSubmitInput{Type: CredHealthCert, FileID: "01FILE"})
		wantCredCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if repo.inserts != 0 {
			t.Fatal("a presign-only file must not enter the review queue")
		}
	})
	t.Run("verifier failure propagates", func(t *testing.T) {
		svc, repo := credService(nil, nil, errs.NotFound("文件登记不存在或不属于你"))
		_, err := svc.Submit(ctx, cgPrincipal(), CredentialSubmitInput{Type: CredHealthCert, FileID: "01FILE"})
		wantCredCode(t, err, errs.CodeNotFound, http.StatusNotFound)
		if repo.inserts != 0 {
			t.Fatal("a failed verification must not write")
		}
	})
	t.Run("stored as pending review", func(t *testing.T) {
		svc, repo := credService(nil, good, nil)
		res, err := svc.Submit(ctx, cgPrincipal(), CredentialSubmitInput{Type: "health_cert", FileID: " 01FILE ", Note: " 刚办的 "})
		if err != nil {
			t.Fatalf("submit failed: %v", err)
		}
		if !strings.Contains(res.Message, "待") || !strings.Contains(res.Message, "审核") {
			t.Fatalf("the message must tell the caregiver a human review follows, got %q", res.Message)
		}
		row := repo.last
		if row == nil {
			t.Fatal("nothing was inserted")
		}
		if row.Type != CredHealthCert {
			t.Fatalf("type must be normalised to the platform vocabulary, got %q", row.Type)
		}
		if row.FileID != "01FILE" || row.Note != "刚办的" {
			t.Fatalf("fields must be trimmed: %+v", row)
		}
		if len(row.ID) != 26 {
			t.Fatalf("credential id must be a ULID, got %q", row.ID)
		}
		// The point of the endpoint: nothing self-asserted.
		if row.Verified || row.VerifiedAt != 0 || row.ExpiresAt != 0 {
			t.Fatalf("a submission must land as unverified with no validity: %+v", row)
		}
		if row.CreatedAt <= 0 || row.UpdatedAt != row.CreatedAt {
			t.Fatalf("timestamps must come from the clock: %+v", row)
		}
	})
	t.Run("duplicate photo is not queued twice", func(t *testing.T) {
		svc, repo := credService([]ownedRow{
			{owner: "01CG", row: CredentialRow{ID: "01OLD", Type: CredHealthCert, FileID: "01FILE", CreatedAt: 1}},
		}, good, nil)
		res, err := svc.Submit(ctx, cgPrincipal(), CredentialSubmitInput{Type: CredHealthCert, FileID: "01FILE"})
		if err != nil {
			t.Fatalf("a duplicate submission must succeed idempotently: %v", err)
		}
		if !strings.Contains(res.Message, "已提交") {
			t.Fatalf("unexpected message %q", res.Message)
		}
		if repo.inserts != 0 {
			t.Fatalf("a duplicate must not insert, got %d", repo.inserts)
		}
	})
	t.Run("same photo under another type", func(t *testing.T) {
		svc, repo := credService([]ownedRow{
			{owner: "01CG", row: CredentialRow{ID: "01OLD", Type: CredHealthCert, FileID: "01FILE"}},
		}, good, nil)
		_, err := svc.Submit(ctx, cgPrincipal(), CredentialSubmitInput{Type: CredInsurance, FileID: "01FILE"})
		wantCredCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		if repo.inserts != 0 {
			t.Fatal("one photo must bind to exactly one credential type")
		}
	})
}

// TestCredentialListStates locks what the caregiver sees per row state, including that a pending row
// never reads as valid (the eligibility gate downstream keys off verified, not off this view).
func TestCredentialListStates(t *testing.T) {
	ctx := context.Background()
	const onCST = int64(1893456000000) // 2030-01-01 CST, safely in the future
	svc, _ := credService([]ownedRow{
		{owner: "01CG", row: CredentialRow{ID: "R1", Type: CredHealthCert, Verified: false, CreatedAt: 10, FileID: "F1", Note: "补办中"}},
		{owner: "01CG", row: CredentialRow{ID: "R2", Type: CredTrainingPass, Verified: true, ExpiresAt: onCST, CreatedAt: 11}},
		{owner: "01CG", row: CredentialRow{ID: "R3", Type: CredInsurance, Verified: true, ExpiresAt: 1000, CreatedAt: 12}},
		{owner: "01CG", row: CredentialRow{ID: "R4", Type: "UNKNOWN_TYPE", Verified: true, ExpiresAt: 0, CreatedAt: 13}},
		{owner: "01OTHER", row: CredentialRow{ID: "R5", Type: CredCareAideLevel, Verified: true, ExpiresAt: onCST, CreatedAt: 14}},
	}, nil, nil)

	list, err := svc.List(ctx, cgPrincipal())
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if len(list) != 4 {
		t.Fatalf("the list must be scoped to the caller's caregiver id, got %+v", list)
	}
	byID := map[string]CredentialListItem{}
	for _, item := range list {
		byID[item.ID] = item
	}
	pending := byID["R1"]
	if pending.Valid || pending.StatusLabel != "待审核" || pending.Status != credStatusPending {
		t.Fatalf("an unverified row must read as pending: %+v", pending)
	}
	if !strings.Contains(pending.Detail, "补办中") {
		t.Fatalf("the submission note must be visible to the reviewer-facing card: %+v", pending)
	}
	ok := byID["R2"]
	if !ok.Valid || ok.Status != credStatusVerified || ok.ExpiresOn == "" {
		t.Fatalf("a verified future row must read as valid: %+v", ok)
	}
	expired := byID["R3"]
	if expired.Valid || expired.Status != credStatusExpired {
		t.Fatalf("a past expiry must not read as valid: %+v", expired)
	}
	unknown := byID["R4"]
	if unknown.Title != "UNKNOWN_TYPE" {
		t.Fatalf("an unrecognised type still needs a visible title, got %+v", unknown)
	}
	if !utf8.ValidString(unknown.Title) {
		t.Fatal("titles must stay printable")
	}
}
