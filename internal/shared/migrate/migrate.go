// Package migrate implements the in-repo SQL migration runner used by cmd/migrate.
//
// It reads numbered scripts from migrations/ (NNNNNN_name.up.sql / .down.sql), keeps the
// applied history in the schema_migrations table, and applies/reverts one file per
// transaction. Nothing here knows about business tables; the version table is created on
// demand by the runner itself (see TableDDL) so it is deliberately not a migration file.
package migrate

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
)

// Version-table provenance. mode=applied means this runner executed the script;
// mode=baseline means an existing database was asked to adopt an already-applied file
// without running it (adoption of hand-applied migrations).
const (
	ModeApplied  = "applied"
	ModeBaseline = "baseline"

	// Table is the version table name; it is part of the runner contract, not a migration.
	Table = "schema_migrations"
)

// TableDDL is executed before every command. Kept idempotent so a fresh database and an
// adopted one converge on the same shape.
const TableDDL = `CREATE TABLE IF NOT EXISTS ` + Table + ` (
	version    BIGINT PRIMARY KEY,
	name       VARCHAR(120) NOT NULL,
	applied_at BIGINT NOT NULL,
	checksum   CHAR(64) NOT NULL,
	mode       VARCHAR(16) NOT NULL DEFAULT 'applied',
	dirty      BOOLEAN NOT NULL DEFAULT FALSE,
	CONSTRAINT chk_` + Table + `_mode CHECK (mode IN ('applied', 'baseline'))
)`

var filePattern = regexp.MustCompile(`^(\d+)_(.+)\.(up|down)\.sql$`)

// Migration is one numbered step with both directions discovered on disk.
type Migration struct {
	Version  int64
	Name     string
	UpPath   string
	DownPath string
	UpSQL    string
	DownSQL  string
	UpHash   string
	DownHash string
}

// Applied is one schema_migrations row.
type Applied struct {
	Version   int64
	Name      string
	AppliedAt int64
	Checksum  string
	Mode      string
	Dirty     bool
}

// IssueKind classifies the reasons a database is not in a runnable state.
type IssueKind string

const (
	// IssueDirty: a previous run failed mid-file and left a dirty row.
	IssueDirty IssueKind = "dirty"
	// IssueDrift: the file on disk no longer matches the recorded checksum.
	IssueDrift IssueKind = "drift"
	// IssueNameDrift: the recorded name differs from the file name for that version.
	IssueNameDrift IssueKind = "name-drift"
)

// Issue is a blocking finding that Up/Down refuse to run over.
type Issue struct {
	Kind    IssueKind
	Version int64
	Detail  string
}

func (i Issue) Error() string {
	return fmt.Sprintf("%s %06d: %s", i.Kind, i.Version, i.Detail)
}

// Discover reads dir and returns every numbered migration sorted by version.
// A missing counterpart (up without down, or a down nobody can reach) is an error:
// a step that cannot be reverted must not be applied by this runner.
func Discover(dir string) ([]Migration, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations dir %s: %w", dir, err)
	}
	byVersion := map[int64]*Migration{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := filePattern.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		version, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: bad version prefix: %w", e.Name(), err)
		}
		path := filepath.Join(dir, e.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		step, ok := byVersion[version]
		if !ok {
			step = &Migration{Version: version, Name: m[2]}
			byVersion[version] = step
		} else if step.Name != m[2] {
			return nil, fmt.Errorf("%s: version %06d has two names (%q, %q)", e.Name(), version, step.Name, m[2])
		}
		hash := hashBytes(raw)
		if m[3] == "up" {
			step.UpPath, step.UpSQL, step.UpHash = path, string(raw), hash
		} else {
			step.DownPath, step.DownSQL, step.DownHash = path, string(raw), hash
		}
	}
	out := make([]Migration, 0, len(byVersion))
	for _, step := range byVersion {
		if step.UpPath == "" {
			return nil, fmt.Errorf("%06d_%s: has %s but no up script", step.Version, step.Name, filepath.Base(step.DownPath))
		}
		if step.DownPath == "" {
			return nil, fmt.Errorf("%06d_%s: has no down script (%s)", step.Version, step.Name, step.UpPath)
		}
		out = append(out, *step)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	if len(out) == 0 {
		return nil, fmt.Errorf("no migration scripts found in %s", dir)
	}
	return out, nil
}

func hashBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// HeadVersion is the newest script available on disk.
func HeadVersion(files []Migration) int64 {
	if len(files) == 0 {
		return 0
	}
	return files[len(files)-1].Version
}

// Index returns version -> row for clean rows only; dirty rows are reported by Issues.
func Index(rows []Applied) map[int64]Applied {
	out := make(map[int64]Applied, len(rows))
	for _, r := range rows {
		if r.Dirty {
			continue
		}
		out[r.Version] = r
	}
	return out
}

// DirtyRows lists versions whose last run failed halfway.
func DirtyRows(rows []Applied) []Applied {
	var out []Applied
	for _, r := range rows {
		if r.Dirty {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out
}

// Issues reports every blocking finding between the scripts on disk and the recorded history.
func Issues(files []Migration, rows []Applied) []Issue {
	var out []Issue
	for _, r := range DirtyRows(rows) {
		out = append(out, Issue{
			Kind: IssueDirty, Version: r.Version,
			Detail: fmt.Sprintf("last run of %s failed; repair the database then run: resolve %d", r.Name, r.Version),
		})
	}
	byVersion := Index(rows)
	for _, f := range files {
		row, ok := byVersion[f.Version]
		if !ok {
			continue
		}
		if row.Name != f.Name {
			out = append(out, Issue{
				Kind: IssueNameDrift, Version: f.Version,
				Detail: fmt.Sprintf("recorded as %q but the script on disk is %q", row.Name, f.Name),
			})
		}
		if row.Checksum != f.UpHash {
			out = append(out, Issue{
				Kind: IssueDrift, Version: f.Version,
				Detail: fmt.Sprintf("%s changed after it was recorded (%s != %s)",
					f.Name, short(row.Checksum), short(f.UpHash)),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out
}

func short(h string) string {
	if len(h) <= 12 {
		return h
	}
	return h[:12]
}

// PendingUp lists the scripts that still have to run, ascending, capped at target
// (target <= 0 means "up to the newest file").
func PendingUp(files []Migration, rows []Applied, target int64) []Migration {
	done := Index(rows)
	var out []Migration
	for _, f := range files {
		if _, ok := done[f.Version]; ok {
			continue
		}
		if target > 0 && f.Version > target {
			break
		}
		out = append(out, f)
	}
	return out
}

// DownPlan picks the newest recorded steps to revert, descending. Baseline rows are not
// reversible: this runner never executed them, so it will not drop what it cannot prove.
func DownPlan(files []Migration, rows []Applied, steps int) ([]Migration, error) {
	if steps <= 0 {
		return nil, fmt.Errorf("down needs a step count of 1 or more")
	}
	byVersion := map[int64]Migration{}
	for _, f := range files {
		byVersion[f.Version] = f
	}
	clean := make([]Applied, 0, len(rows))
	for _, r := range rows {
		if !r.Dirty {
			clean = append(clean, r)
		}
	}
	sort.Slice(clean, func(i, j int) bool { return clean[i].Version > clean[j].Version })
	var out []Migration
	for _, r := range clean {
		if len(out) == steps {
			break
		}
		if r.Mode == ModeBaseline {
			return nil, fmt.Errorf("%06d_%s was adopted as a baseline (never executed here); refusing to revert it",
				r.Version, r.Name)
		}
		f, ok := byVersion[r.Version]
		if !ok {
			return nil, fmt.Errorf("%06d_%s is recorded but its script is gone from migrations/", r.Version, r.Name)
		}
		out = append(out, f)
	}
	if len(out) < steps {
		return nil, fmt.Errorf("only %d applied step(s) can be reverted, asked for %d", len(out), steps)
	}
	return out, nil
}

// BaselinePlan lists the pending scripts an existing database claims to have already run,
// ascending, up to and including target.
func BaselinePlan(files []Migration, rows []Applied, target int64) ([]Migration, error) {
	if target <= 0 {
		return nil, fmt.Errorf("baseline needs an explicit target version (highest script the database already has)")
	}
	candidates := PendingUp(files, rows, target)
	if len(candidates) == 0 {
		return nil, fmt.Errorf("nothing to claim: version %06d and below are already recorded", target)
	}
	last := candidates[len(candidates)-1]
	if last.Version != target {
		return nil, fmt.Errorf("baseline target %06d is not a script on disk (highest pending below it is %06d_%s)",
			target, last.Version, last.Name)
	}
	return candidates, nil
}
