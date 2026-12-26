package application

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	httptransport "guard-care/internal/shared/transport/http"
)

type fileRepoFake struct {
	mu     sync.Mutex
	rows   map[string]*FileRow
	insert int
	// markActiveWins counts the calls where the PENDING guard actually flipped a row. It is the
	// winner==1 assertion used by the concurrency test.
	markActiveWins int
	insertErr      error
}

func newFileRepoFake() *fileRepoFake {
	return &fileRepoFake{rows: map[string]*FileRow{}}
}

func (f *fileRepoFake) Insert(_ context.Context, row *FileRow) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.insertErr != nil {
		return f.insertErr
	}
	cp := *row
	f.rows[cp.ID] = &cp
	f.insert++
	return nil
}

func (f *fileRepoFake) FindByID(_ context.Context, id string) (*FileRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	row, ok := f.rows[id]
	if !ok {
		return nil, nil
	}
	cp := *row
	return &cp, nil
}

// MarkActive mirrors the production UPDATE ... WHERE status = 'PENDING': the predicate is evaluated
// inside the lock (statement-level atomicity, as the database does it), not the whole request.
func (f *fileRepoFake) MarkActive(_ context.Context, fileID string, sizeBytes int64, contentType string, nowMs int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	row, ok := f.rows[fileID]
	if !ok || row.Status != StatusPending {
		return false, nil
	}
	row.Status = StatusActive
	row.Verified = true
	row.SizeBytes = sizeBytes
	row.ContentType = contentType
	row.UpdatedAt = nowMs
	f.markActiveWins++
	return true, nil
}

func (f *fileRepoFake) MarkState(_ context.Context, fileID, status string, nowMs int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	row, ok := f.rows[fileID]
	if !ok || row.Status != StatusPending {
		return false, nil
	}
	row.Status = status
	row.Verified = false
	row.UpdatedAt = nowMs
	return true, nil
}

type storeFake struct {
	size      int64
	ctype     string
	exists    bool
	err       error
	presignEr error
}

func (s *storeFake) PresignPut(context.Context, string, time.Duration) (string, error) {
	if s.presignEr != nil {
		return "", s.presignEr
	}
	return "https://bucket.invalid/object?X-Amz-Signature=dev", nil
}

func (s *storeFake) StatObject(context.Context, string) (int64, string, bool, error) {
	if s.err != nil {
		return 0, "", false, s.err
	}
	if !s.exists {
		return 0, "", false, nil
	}
	return s.size, s.ctype, true, nil
}

func newSvc(repo *fileRepoFake, store ObjectStorage) *FileService {
	return NewFileService(repo, store, Limits{MaxImageBytes: 100, PresignTTL: time.Minute})
}

func cg() httptransport.Principal {
	return httptransport.Principal{UserID: "01ACC", CaregiverID: "01CG", ActorType: actor.TypeCaregiver, Name: "张守护"}
}

func wantCode(t *testing.T, err error, code, status int) {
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

// successfulPresign is the shared setup: it returns the fileId the tests then drive through complete.
func successfulPresign(t *testing.T, svc *FileService, repo *fileRepoFake) *FileRow {
	t.Helper()
	res, err := svc.Presign(context.Background(), cg(), PresignInput{
		Purpose: "CAREGIVER_CREDENTIAL", ContentType: "image/jpeg", SizeBytes: 50,
	})
	if err != nil {
		t.Fatalf("presign failed: %v", err)
	}
	row, err := repo.FindByID(context.Background(), res.FileID)
	if err != nil || row == nil {
		t.Fatalf("presign must register a row: %v %+v", err, row)
	}
	return row
}

func TestFilePresign(t *testing.T) {
	ctx := context.Background()

	t.Run("rejects non-caregiver channel", func(t *testing.T) {
		repo := newFileRepoFake()
		svc := newSvc(repo, &storeFake{})
		p := cg()
		p.ActorType = actor.TypeCustomer
		_, err := svc.Presign(ctx, p, PresignInput{Purpose: PurposeCaregiverCredential, ContentType: "image/jpeg", SizeBytes: 10})
		wantCode(t, err, errs.CodeUnauthorized, http.StatusUnauthorized)
		if repo.insert != 0 {
			t.Fatal("a refused presign must not register a row")
		}
	})

	t.Run("rejects unknown purpose", func(t *testing.T) {
		svc := newSvc(newFileRepoFake(), &storeFake{})
		_, err := svc.Presign(ctx, cg(), PresignInput{Purpose: "ORDER_PHOTO", ContentType: "image/jpeg", SizeBytes: 10})
		wantCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
	})

	t.Run("rejects non-image and oversize claims", func(t *testing.T) {
		for _, tc := range []struct{ name, ctype string; size int64 }{
			{"video", "video/mp4", 10},
			{"empty type", "", 10},
			{"zero size", "image/jpeg", 0},
			{"negative size", "image/jpeg", -5},
			{"over limit", "image/jpeg", 101},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := newFileRepoFake()
				svc := newSvc(repo, &storeFake{})
				_, err := svc.Presign(ctx, cg(), PresignInput{Purpose: PurposeCaregiverCredential, ContentType: tc.ctype, SizeBytes: tc.size})
				wantCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
				if repo.insert != 0 {
					t.Fatal("an invalid claim must not register a row")
				}
			})
		}
	})

	t.Run("registers a pending claim", func(t *testing.T) {
		repo := newFileRepoFake()
		svc := newSvc(repo, &storeFake{})
		res, err := svc.Presign(ctx, cg(), PresignInput{Purpose: "caregiver_credential", ContentType: "IMAGE/JPEG", SizeBytes: 50})
		if err != nil {
			t.Fatalf("presign failed: %v", err)
		}
		if res.Method != http.MethodPut || !strings.HasPrefix(res.UploadURL, "https://") {
			t.Fatalf("the client needs a PUT URL: %+v", res)
		}
		if res.RequiredContentType != "image/jpeg" {
			t.Fatalf("the required type must be the normalised claim, got %q", res.RequiredContentType)
		}
		if res.ExpiresAt <= clock.NowMillis() || res.ExpiresAt > clock.NowMillis()+time.Minute.Milliseconds() {
			t.Fatalf("expiry must be ~now+ttl, got %d", res.ExpiresAt)
		}
		row, _ := repo.FindByID(ctx, res.FileID)
		if row.Status != StatusPending || row.Verified {
			t.Fatalf("a fresh registration is an unverified claim: %+v", row)
		}
		if row.OwnerActorType != string(actor.TypeCaregiver) || row.OwnerID != "01ACC" {
			t.Fatalf("ownership must be the认证主体账号 ID: %+v", row)
		}
		// The key namespace is per purpose and per owner, so a leaked URL cannot reach another area.
		if !strings.HasPrefix(row.ObjectKey, "caregiver-credential/01ACC/"+row.ID+".jpg") {
			t.Fatalf("unexpected object key %q", row.ObjectKey)
		}
		if row.SizeBytes != 50 {
			t.Fatalf("the declared size is stored as a claim, got %d", row.SizeBytes)
		}
	})

	t.Run("bucket failure keeps the row pending and answers 50000", func(t *testing.T) {
		repo := newFileRepoFake()
		svc := newSvc(repo, &storeFake{presignEr: errors.New("dial tcp: connection refused")})
		_, err := svc.Presign(ctx, cg(), PresignInput{Purpose: PurposeCaregiverCredential, ContentType: "image/jpeg", SizeBytes: 50})
		wantCode(t, err, errs.CodeInternal, http.StatusInternalServerError)
		if repo.insert != 1 {
			t.Fatalf("the attempt must stay on record as PENDING, inserts=%d", repo.insert)
		}
		for _, row := range repo.rows {
			if row.Status != StatusPending {
				t.Fatalf("a failed presign must not mark anything: %+v", row)
			}
		}
	})
}

func TestFileComplete(t *testing.T) {
	ctx := context.Background()

	t.Run("foreign or missing file answers the same 404", func(t *testing.T) {
		repo := newFileRepoFake()
		svc := newSvc(repo, &storeFake{exists: true, size: 50, ctype: "image/jpeg"})
		row := successfulPresign(t, svc, repo)
		_, err := svc.Complete(ctx, cg(), CompleteInput{FileID: "01NOPE"})
		wantCode(t, err, errs.CodeNotFound, http.StatusNotFound)
		other := cg()
		other.UserID = "01OTHER"
		_, err = svc.Complete(ctx, other, CompleteInput{FileID: row.ID})
		wantCode(t, err, errs.CodeNotFound, http.StatusNotFound)
	})

	t.Run("object not uploaded yet keeps the row retryable", func(t *testing.T) {
		repo := newFileRepoFake()
		svc := newSvc(repo, &storeFake{exists: false})
		row := successfulPresign(t, svc, repo)
		_, err := svc.Complete(ctx, cg(), CompleteInput{FileID: row.ID})
		wantCode(t, err, errs.CodeConflict, http.StatusConflict)
		fresh, _ := repo.FindByID(ctx, row.ID)
		if fresh.Status != StatusPending {
			t.Fatalf("an in-flight PUT must stay PENDING, got %s", fresh.Status)
		}
	})

	t.Run("bucket outage is not the client's fault", func(t *testing.T) {
		repo := newFileRepoFake()
		svc := newSvc(repo, &storeFake{err: errors.New("i/o timeout")})
		row := successfulPresign(t, svc, repo)
		_, err := svc.Complete(ctx, cg(), CompleteInput{FileID: row.ID})
		wantCode(t, err, errs.CodeInternal, http.StatusInternalServerError)
		fresh, _ := repo.FindByID(ctx, row.ID)
		if fresh.Status != StatusPending {
			t.Fatalf("a storage failure must leave the row retryable, got %s", fresh.Status)
		}
	})

	t.Run("expired presign is terminal", func(t *testing.T) {
		repo := newFileRepoFake()
		svc := newSvc(repo, &storeFake{exists: true, size: 50, ctype: "image/jpeg"})
		row := successfulPresign(t, svc, repo)
		// Backdate the deadline instead of sleeping: the row is the thing under test.
		repo.mu.Lock()
		repo.rows[row.ID].ExpiresAt = 1
		repo.mu.Unlock()
		_, err := svc.Complete(ctx, cg(), CompleteInput{FileID: row.ID})
		wantCode(t, err, errs.CodeConflict, http.StatusConflict)
		fresh, _ := repo.FindByID(ctx, row.ID)
		if fresh.Status != StatusExpired || fresh.Verified {
			t.Fatalf("a late complete must close the row as EXPIRED, got %+v", fresh)
		}
	})

	t.Run("declared size must agree with the bucket", func(t *testing.T) {
		repo := newFileRepoFake()
		svc := newSvc(repo, &storeFake{exists: true, size: 60, ctype: "image/jpeg"})
		row := successfulPresign(t, svc, repo)
		_, err := svc.Complete(ctx, cg(), CompleteInput{FileID: row.ID, SizeBytes: 50})
		wantCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		fresh, _ := repo.FindByID(ctx, row.ID)
		if fresh.Status != StatusPending {
			t.Fatalf("a size disagreement is retriable, the row must stay PENDING, got %s", fresh.Status)
		}
	})

	t.Run("stored bytes are re-checked against the allow list", func(t *testing.T) {
		for _, tc := range []struct {
			name, ctype string
			size        int64
			wantStatus  string
		}{
			{"empty object", "image/jpeg", 0, StatusRejected},
			{"oversize object", "image/jpeg", 101, StatusRejected},
			{"stored type is not an image", "application/x-msdownload", 50, StatusRejected},
			{"stored type differs from claim", "image/png", 50, StatusRejected},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := newFileRepoFake()
				svc := newSvc(repo, &storeFake{exists: true, size: tc.size, ctype: tc.ctype})
				row := successfulPresign(t, svc, repo)
				_, err := svc.Complete(ctx, cg(), CompleteInput{FileID: row.ID})
				wantCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
				fresh, _ := repo.FindByID(ctx, row.ID)
				if fresh.Status != tc.wantStatus || fresh.Verified {
					t.Fatalf("%s: row must be %s and unverified, got %+v", tc.name, tc.wantStatus, fresh)
				}
			})
		}
	})

	t.Run("success verifies and replays", func(t *testing.T) {
		repo := newFileRepoFake()
		svc := newSvc(repo, &storeFake{exists: true, size: 60, ctype: "image/jpeg; charset=binary"})
		row := successfulPresign(t, svc, repo)
		dto, err := svc.Complete(ctx, cg(), CompleteInput{FileID: row.ID, SizeBytes: 60})
		if err != nil {
			t.Fatalf("complete failed: %v", err)
		}
		if dto.Status != StatusActive || !dto.Verified || dto.SizeBytes != 60 {
			t.Fatalf("the bucket's own measurement must win: %+v", dto)
		}
		if dto.ContentType != "image/jpeg" {
			t.Fatalf("the stored type must be normalised, got %q", dto.ContentType)
		}
		again, err := svc.Complete(ctx, cg(), CompleteInput{FileID: row.ID})
		if err != nil || again.Status != StatusActive || again.FileID != row.ID {
			t.Fatalf("replaying complete must be idempotent: %+v %v", again, err)
		}
	})

	t.Run("terminal row cannot be reused", func(t *testing.T) {
		repo := newFileRepoFake()
		svc := newSvc(repo, &storeFake{exists: true, size: 0, ctype: "image/jpeg"})
		row := successfulPresign(t, svc, repo)
		_, err := svc.Complete(ctx, cg(), CompleteInput{FileID: row.ID})
		wantCode(t, err, errs.CodeValidation, http.StatusUnprocessableEntity)
		_, err = svc.Complete(ctx, cg(), CompleteInput{FileID: row.ID})
		wantCode(t, err, errs.CodeConflict, http.StatusConflict)
	})
}

// TestFileCompleteConcurrentSingleWinner is one of the three C 段 concurrency arms (adjudication ④):
// two goroutines complete the same row and exactly one may flip PENDING -> ACTIVE. The fake serializes
// only the statement, not the request, so a service that forgot the guard would take both paths.
// This is a goroutine-level check, NOT a race-detector run (go test -race is unavailable on this box).
func TestFileCompleteConcurrentSingleWinner(t *testing.T) {
	ctx := context.Background()
	repo := newFileRepoFake()
	svc := newSvc(repo, &storeFake{exists: true, size: 60, ctype: "image/jpeg"})
	row := successfulPresign(t, svc, repo)

	var wg sync.WaitGroup
	errsSeen := make([]error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := svc.Complete(ctx, cg(), CompleteInput{FileID: row.ID, SizeBytes: 60})
			errsSeen[i] = err
		}(i)
	}
	wg.Wait()
	for i, err := range errsSeen {
		if err != nil {
			t.Fatalf("goroutine %d failed: %v", i, err)
		}
	}
	if repo.markActiveWins != 1 {
		t.Fatalf("exactly one complete may win the PENDING guard, got %d", repo.markActiveWins)
	}
	fresh, _ := repo.FindByID(ctx, row.ID)
	if fresh.Status != StatusActive || !fresh.Verified {
		t.Fatalf("the winner's verdict must be stored, got %+v", fresh)
	}
}

// TestVerifiedCredentialFileGate locks the boundary other slices rely on: only a row the server itself
// verified, for this owner, for this purpose, may be attached to a credential submission.
func TestVerifiedCredentialFileGate(t *testing.T) {
	ctx := context.Background()
	repo := newFileRepoFake()
	svc := newSvc(repo, &storeFake{exists: true, size: 60, ctype: "image/jpeg"})
	row := successfulPresign(t, svc, repo)

	if _, err := svc.VerifiedCredentialFile(ctx, row.ID, "01ACC"); err == nil {
		t.Fatal("a PENDING row must never pass the verification gate")
	}
	if _, err := svc.Complete(ctx, cg(), CompleteInput{FileID: row.ID}); err != nil {
		t.Fatalf("complete failed: %v", err)
	}
	if _, err := svc.VerifiedCredentialFile(ctx, row.ID, "01OTHER"); err == nil {
		t.Fatal("another owner's file must not pass")
	}
	got, err := svc.VerifiedCredentialFile(ctx, row.ID, "01ACC")
	if err != nil || got == nil || !got.Verified {
		t.Fatalf("the owner's verified file must pass, got %+v %v", got, err)
	}
	if f, err := svc.VerifiedCredentialFile(ctx, "", "01ACC"); f != nil || err != nil {
		t.Fatalf("an absent fileId is \"nothing supplied\", not an error: %+v %v", f, err)
	}
}
