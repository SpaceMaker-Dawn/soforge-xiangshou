package migrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeScripts(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("SELECT 1;\n"), 0o600); err != nil {
			t.Fatalf("write %s: %v", n, err)
		}
	}
	return dir
}

func TestDiscoverOrdersAndPairs(t *testing.T) {
	dir := writeScripts(t,
		"000002_b.up.sql", "000002_b.down.sql",
		"000010_c.up.sql", "000010_c.down.sql",
		"000001_a.up.sql", "000001_a.down.sql",
		"000099_readme.sql", // not a migration script
	)
	files, err := Discover(dir)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if len(files) != 3 {
		t.Fatalf("files = %d (%v), want 3", len(files), files)
	}
	for i, want := range []int64{1, 2, 10} {
		if files[i].Version != want {
			t.Fatalf("files[%d].Version = %d, want %d (numeric order, not lexical)", i, files[i].Version, want)
		}
	}
	if files[0].Name != "a" || files[0].UpHash == "" || files[0].DownHash == "" {
		t.Fatalf("first step = %+v", files[0])
	}
	if HeadVersion(files) != 10 {
		t.Fatalf("head = %d, want 10", HeadVersion(files))
	}
}

func TestDiscoverRejectsUnusableSets(t *testing.T) {
	cases := []struct {
		name   string
		files  []string
		wantIn string
	}{
		{"missing down", []string{"000001_a.up.sql"}, "no down script"},
		{"missing up", []string{"000001_a.down.sql"}, "no up script"},
		{"two names for one version", []string{"000001_a.up.sql", "000001_a.down.sql", "000001_b.up.sql", "000001_b.down.sql"}, "two names"},
		{"same version other name", []string{"000001_a.up.sql", "000001_a2.up.sql", "000001_a.down.sql"}, "two names"},
		{"empty dir", nil, "no migration scripts"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeScripts(t, tc.files...)
			_, err := Discover(dir)
			if err == nil {
				t.Fatalf("discover accepted %v", tc.files)
			}
			if !contains(err.Error(), tc.wantIn) {
				t.Fatalf("error = %q, want it to mention %q", err, tc.wantIn)
			}
		})
	}
}

func TestPendingUpSkipsRecordedAndCapsAtTarget(t *testing.T) {
	files := []Migration{
		{Version: 1, Name: "a", UpHash: "h1"},
		{Version: 2, Name: "b", UpHash: "h2"},
		{Version: 7, Name: "c", UpHash: "h3"},
		{Version: 8, Name: "d", UpHash: "h4"},
	}
	rows := []Applied{
		{Version: 1, Name: "a", Checksum: "h1", Mode: ModeApplied},
		{Version: 2, Name: "b", Checksum: "h2", Mode: ModeBaseline},
		{Version: 7, Name: "c", Checksum: "h3", Mode: ModeApplied, Dirty: true},
	}
	got := PendingUp(files, rows, 0)
	if len(got) != 2 || got[0].Version != 7 || got[1].Version != 8 {
		t.Fatalf("pending = %v, want [7 8]: a dirty row is not applied, Up blocks it via Issues' job)", versions(got))
	}
	if once := PendingUp(files, rows, 2); len(once) != 0 {
		t.Fatalf("pending up to 2 = %v, want none", versions(once))
	}
	if upto := PendingUp(files, rows, 8); len(upto) != 2 {
		t.Fatalf("pending up to 8 = %v, want 2", versions(upto))
	}
}

func TestIssuesFlagsDirtyDriftAndNameDrift(t *testing.T) {
	files := []Migration{
		{Version: 1, Name: "a", UpHash: "same"},
		{Version: 2, Name: "b", UpHash: "old"},
		{Version: 3, Name: "renamed", UpHash: "r"},
	}
	rows := []Applied{
		{Version: 1, Name: "a", Checksum: "same"},
		{Version: 2, Name: "b", Checksum: "changed"},
		{Version: 3, Name: "original", Checksum: "r"},
		{Version: 9, Name: "gone", Checksum: "x", Dirty: true},
	}
	iss := Issues(files, rows)
	kinds := map[IssueKind]int64{}
	for _, i := range iss {
		if _, ok := kinds[i.Kind]; ok {
			t.Fatalf("kind %s reported twice: %v", i.Kind, iss)
		}
		kinds[i.Kind] = i.Version
	}
	for _, want := range []IssueKind{IssueDirty, IssueDrift, IssueNameDrift} {
		if _, ok := kinds[want]; !ok {
			t.Fatalf("issues = %v, want %s", iss, want)
		}
	}
	if kinds[IssueDrift] != 2 || kinds[IssueNameDrift] != 3 || kinds[IssueDirty] != 9 {
		t.Fatalf("issue versions = %v, want drift=2 name-drift=3 dirty=9", kinds)
	}
	// A pending (unrecorded) script is not an issue.
	if len(Issues(files, []Applied{{Version: 1, Name: "a", Checksum: "same"}})) != 0 {
		t.Fatalf("clean history reported issues")
	}
}

func TestDownPlanRevertsNewestFirst(t *testing.T) {
	files := []Migration{
		{Version: 6, Name: "a", UpHash: "h6"},
		{Version: 7, Name: "b", UpHash: "h7"},
		{Version: 8, Name: "c", UpHash: "h8"},
	}
	rows := []Applied{
		{Version: 6, Name: "a", Checksum: "h6", Mode: ModeBaseline},
		{Version: 7, Name: "b", Checksum: "h7", Mode: ModeApplied},
		{Version: 8, Name: "c", Checksum: "h8", Mode: ModeApplied},
	}
	plan, err := DownPlan(files, rows, 2)
	if err != nil {
		t.Fatalf("down plan: %v", err)
	}
	if len(plan) != 2 || plan[0].Version != 8 || plan[1].Version != 7 {
		t.Fatalf("plan = %v, want [8 7]", versions(plan))
	}
	if _, err := DownPlan(files, rows, 3); err == nil || !contains(err.Error(), "baseline") {
		t.Fatalf("down over a baseline row = %v, want refusal", err)
	}
	if _, err := DownPlan(files, rows, 4); err == nil {
		t.Fatalf("down 4 accepted with 3 recorded rows")
	}
	orphan := []Migration{{Version: 7, Name: "b", UpHash: "h7"}, {Version: 8, Name: "c", UpHash: "h8"}}
	if _, err := DownPlan(orphan, rows, 1); err != nil {
		t.Fatalf("down newest: %v", err)
	}
	missing := []Migration{{Version: 7, Name: "b", UpHash: "h7"}}
	if _, err := DownPlan(missing, rows, 1); err == nil || !contains(err.Error(), "script is gone") {
		t.Fatalf("down with no script for the recorded head = %v, want refusal", err)
	}
}

func TestBaselinePlanClaimsUpToTarget(t *testing.T) {
	files := []Migration{
		{Version: 1, Name: "a", UpHash: "h1"},
		{Version: 2, Name: "b", UpHash: "h2"},
		{Version: 3, Name: "c", UpHash: "h3"},
	}
	plan, err := BaselinePlan(files, nil, 2)
	if err != nil {
		t.Fatalf("baseline: %v", err)
	}
	if len(plan) != 2 || plan[0].Version != 1 || plan[1].Version != 2 {
		t.Fatalf("plan = %v, want [1 2]", versions(plan))
	}
	if _, err := BaselinePlan(files, nil, 0); err == nil {
		t.Fatalf("baseline without a target accepted")
	}
	if _, err := BaselinePlan(files, nil, 4); err == nil || !contains(err.Error(), "not a script on disk") {
		t.Fatalf("baseline target 4 = %v, want refusal", err)
	}
	if _, err := BaselinePlan(files, []Applied{{Version: 1, Name: "a", Checksum: "h1"},
		{Version: 2, Name: "b", Checksum: "h2"}}, 2); err == nil {
		t.Fatalf("baseline of an already current database accepted")
	}
}

func versions(ms []Migration) []int64 {
	out := make([]int64, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Version)
	}
	return out
}

func contains(haystack, needle string) bool { return strings.Contains(haystack, needle) }
