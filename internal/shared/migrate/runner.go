package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"guard-care/internal/shared/kernel/clock"
)

// advisoryLockKey keeps concurrent runner invocations from interleaving. Chosen once,
// never reused by application code (application locks go through order/infrastructure/tx.go).
const advisoryLockKey = 74260001

// Runner applies the scripts found in one directory against one database.
type Runner struct {
	files []Migration
	db    *sql.DB
}

func New(dir string, db *sql.DB) (*Runner, error) {
	files, err := Discover(dir)
	if err != nil {
		return nil, err
	}
	return &Runner{files: files, db: db}, nil
}

func (r *Runner) Files() []Migration { return r.files }

// Report is the status snapshot: scripts, recorded history and what is missing.
type Report struct {
	Files   []Migration
	Rows    []Applied
	Pending []Migration
	Issues  []Issue
	// VersionTableMissing means schema_migrations does not exist yet: the database was
	// never touched by this runner, so no applied step can be proven from it.
	VersionTableMissing bool
	Head                int64
	AppliedHead         int64
	Lag                 int
}

// ReadStatus loads the history without taking the advisory lock (safe during a long run).
func (r *Runner) ReadStatus(ctx context.Context, target int64) (*Report, error) {
	rows, missing, err := r.applied(ctx)
	if err != nil {
		return nil, err
	}
	rep := &Report{
		Files:               r.files,
		Rows:                rows,
		Pending:             PendingUp(r.files, rows, target),
		Issues:              Issues(r.files, rows),
		VersionTableMissing: missing,
		Head:                HeadVersion(r.files),
	}
	done := Index(rows)
	for _, f := range r.files {
		if _, ok := done[f.Version]; ok && f.Version > rep.AppliedHead {
			rep.AppliedHead = f.Version
		}
	}
	rep.Lag = len(PendingUp(r.files, rows, 0))
	return rep, nil
}

func (r *Runner) applied(ctx context.Context) ([]Applied, bool, error) {
	var exists bool
	if err := r.db.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", "public."+Table).Scan(&exists); err != nil {
		return nil, false, err
	}
	if !exists {
		return nil, true, nil
	}
	rows, err := r.queryApplied(ctx, r.db)
	return rows, false, err
}

type execer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func (r *Runner) queryApplied(ctx context.Context, q execer) ([]Applied, error) {
	list, err := q.QueryContext(ctx,
		fmt.Sprintf(`SELECT version, name, applied_at, checksum, mode, dirty FROM %s ORDER BY version`, Table))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", Table, err)
	}
	defer list.Close()
	var out []Applied
	for list.Next() {
		var a Applied
		if err := list.Scan(&a.Version, &a.Name, &a.AppliedAt, &a.Checksum, &a.Mode, &a.Dirty); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, list.Err()
}

// Step is one executed script and its outcome.
type Step struct {
	Migration
	Direction  string // "up" or "down"
	Mode       string // ModeApplied or ModeBaseline
	Statements int
	Elapsed    time.Duration
}

// Up applies pending scripts, ascending, one transaction each. target <= 0 means the newest file.
func (r *Runner) Up(ctx context.Context, target int64) ([]Step, error) {
	return r.run(ctx, func(conn *sql.Conn) ([]Step, error) {
		rows, err := r.queryApplied(ctx, conn)
		if err != nil {
			return nil, err
		}
		if iss := Issues(r.files, rows); len(iss) > 0 {
			return nil, fmt.Errorf("refusing to apply: %w", joinIssues(iss))
		}
		var steps []Step
		for _, f := range PendingUp(r.files, rows, target) {
			started := time.Now()
			n, err := r.applyUp(ctx, conn, f)
			steps = append(steps, Step{Migration: f, Direction: "up", Mode: ModeApplied, Statements: n, Elapsed: time.Since(started)})
			if err != nil {
				return steps, err
			}
		}
		return steps, nil
	})
}

// Down reverts the newest recorded steps, descending.
func (r *Runner) Down(ctx context.Context, count int) ([]Step, error) {
	return r.run(ctx, func(conn *sql.Conn) ([]Step, error) {
		rows, err := r.queryApplied(ctx, conn)
		if err != nil {
			return nil, err
		}
		if iss := Issues(r.files, rows); len(iss) > 0 {
			return nil, fmt.Errorf("refusing to revert: %w", joinIssues(iss))
		}
		plan, err := DownPlan(r.files, rows, count)
		if err != nil {
			return nil, err
		}
		var steps []Step
		for _, f := range plan {
			started := time.Now()
			n, err := r.applyDown(ctx, conn, f)
			steps = append(steps, Step{Migration: f, Direction: "down", Statements: n, Elapsed: time.Since(started)})
			if err != nil {
				return steps, err
			}
		}
		return steps, nil
	})
}

// Baseline records pending scripts as applied without running them, for a database that
// already carries their effect (the hand-applied dev database). mode stays visible in
// status so the provenance is never mistaken for a runner-executed step.
func (r *Runner) Baseline(ctx context.Context, target int64) ([]Step, error) {
	return r.run(ctx, func(conn *sql.Conn) ([]Step, error) {
		rows, err := r.queryApplied(ctx, conn)
		if err != nil {
			return nil, err
		}
		if dirty := DirtyRows(rows); len(dirty) > 0 {
			return nil, fmt.Errorf("refusing to claim a baseline: %06d_%s is dirty, run resolve %d first",
				dirty[0].Version, dirty[0].Name, dirty[0].Version)
		}
		plan, err := BaselinePlan(r.files, rows, target)
		if err != nil {
			return nil, err
		}
		started := clock.NowMillis()
		var steps []Step
		for _, f := range plan {
			_, err := conn.ExecContext(ctx, fmt.Sprintf(
				`INSERT INTO %s (version, name, applied_at, checksum, mode, dirty)
				 VALUES ($1, $2, $3, $4, $5, FALSE)`, Table),
				f.Version, f.Name, started, f.UpHash, ModeBaseline)
			if err != nil {
				return steps, fmt.Errorf("claim %06d_%s: %w", f.Version, f.Name, err)
			}
			steps = append(steps, Step{Migration: f, Direction: "up", Mode: ModeBaseline, Statements: 0})
		}
		return steps, nil
	})
}

// Resolve repairs a dirty row: state "applied" keeps the row and clears the flag (the script
// did land), state "absent" deletes the row so the next up re-runs it from scratch.
func (r *Runner) Resolve(ctx context.Context, version int64, state string) error {
	if version <= 0 {
		return errors.New("resolve needs a version")
	}
	if state != "applied" && state != "absent" {
		return fmt.Errorf("resolve state must be applied or absent, got %q", state)
	}
	return r.withLock(ctx, func(conn *sql.Conn) error {
		res, err := conn.ExecContext(ctx,
			fmt.Sprintf(`UPDATE %s SET dirty = FALSE WHERE version = $1 AND dirty = TRUE`, Table), version)
		if err != nil {
			return err
		}
		if state == "applied" {
			if n, _ := res.RowsAffected(); n == 0 {
				return fmt.Errorf("version %06d has no dirty row to clear", version)
			}
			return nil
		}
		del, err := conn.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE version = $1`, Table), version)
		if err != nil {
			return err
		}
		if n, _ := del.RowsAffected(); n == 0 {
			return fmt.Errorf("version %06d has no row to delete", version)
		}
		return nil
	})
}

// withLock serialises runner invocations on one database (pg advisory lock on the session)
// and makes sure the version table exists before any command touches it.
func (r *Runner) withLock(ctx context.Context, fn func(conn *sql.Conn) error) error {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", advisoryLockKey); err != nil {
		return fmt.Errorf("take migration lock: %w", err)
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", advisoryLockKey)
	}()
	if _, err := conn.ExecContext(ctx, TableDDL); err != nil {
		return fmt.Errorf("create %s: %w", Table, err)
	}
	return fn(conn)
}

func (r *Runner) run(ctx context.Context, fn func(conn *sql.Conn) ([]Step, error)) ([]Step, error) {
	var steps []Step
	err := r.withLock(ctx, func(conn *sql.Conn) error {
		var err error
		steps, err = fn(conn)
		return err
	})
	return steps, err
}

func (r *Runner) applyUp(ctx context.Context, conn *sql.Conn, f Migration) (int, error) {
	return r.execScript(ctx, conn, f, "up", f.UpSQL, f.UpHash)
}

func (r *Runner) applyDown(ctx context.Context, conn *sql.Conn, f Migration) (int, error) {
	return r.execScript(ctx, conn, f, "down", f.DownSQL, f.DownHash)
}

// execScript runs one script inside a single transaction together with its history write,
// so a partially applied file can never be recorded as applied. On failure the transaction
// rolls back and the version row is left (or created) with dirty = true.
func (r *Runner) execScript(ctx context.Context, conn *sql.Conn, f Migration, direction, script, hash string) (int, error) {
	stmts := SplitStatements(script)
	if len(stmts) == 0 {
		return 0, fmt.Errorf("%06d_%s.%s.sql has no statements", f.Version, f.Name, direction)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	rollback := func() { _ = tx.Rollback() }
	for _, stmt := range stmts {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			rollback()
			if dirErr := r.markDirty(ctx, conn, f, direction, hash); dirErr != nil {
				return 0, fmt.Errorf("%06d_%s %s failed: %w (and marking it dirty failed: %v)", f.Version, f.Name, direction, err, dirErr)
			}
			return 0, fmt.Errorf("%06d_%s %s failed: %w", f.Version, f.Name, direction, err)
		}
	}
	switch direction {
	case "up":
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(
			`INSERT INTO %s (version, name, applied_at, checksum, mode, dirty)
			 VALUES ($1, $2, $3, $4, $5, FALSE)
			 ON CONFLICT (version) DO UPDATE SET name = EXCLUDED.name, applied_at = EXCLUDED.applied_at,
			      checksum = EXCLUDED.checksum, mode = EXCLUDED.mode, dirty = FALSE`, Table),
			f.Version, f.Name, clock.NowMillis(), hash, ModeApplied); err != nil {
			rollback()
			return 0, err
		}
	case "down":
		if _, err := tx.ExecContext(ctx,
			fmt.Sprintf(`DELETE FROM %s WHERE version = $1`, Table), f.Version); err != nil {
			rollback()
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit %06d_%s %s: %w", f.Version, f.Name, direction, err)
	}
	return len(stmts), nil
}

func (r *Runner) markDirty(ctx context.Context, conn *sql.Conn, f Migration, direction, hash string) error {
	if direction != "up" {
		// A failed revert leaves the row in place: the database is still at that version
		// (everything was rolled back), so no history change is needed.
		return nil
	}
	_, err := conn.ExecContext(ctx, fmt.Sprintf(
		`INSERT INTO %s (version, name, applied_at, checksum, mode, dirty)
		 VALUES ($1, $2, $3, $4, $5, TRUE)
		 ON CONFLICT (version) DO UPDATE SET dirty = TRUE, name = EXCLUDED.name`, Table),
		f.Version, f.Name, clock.NowMillis(), hash, ModeApplied)
	return err
}

func joinIssues(iss []Issue) error {
	msgs := make([]string, 0, len(iss))
	for _, i := range iss {
		msgs = append(msgs, i.Error())
	}
	return errors.New(strings.Join(msgs, "; "))
}
