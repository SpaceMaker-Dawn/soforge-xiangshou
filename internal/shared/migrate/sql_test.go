package migrate

import "testing"

func TestSplitStatements(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  []string
	}{
		{"single", "CREATE TABLE t (id INT);", []string{"CREATE TABLE t (id INT)"}},
		{"multi", "CREATE TABLE t (id INT);\nCREATE INDEX i ON t(id);\n", []string{
			"CREATE TABLE t (id INT)", "CREATE INDEX i ON t(id)",
		}},
		{"no trailing semicolon", "DROP TABLE a;\nDROP TABLE b", []string{"DROP TABLE a", "DROP TABLE b"}},
		{"semicolon in literal", "INSERT INTO t (s) VALUES ('a;b');", []string{"INSERT INTO t (s) VALUES ('a;b')"}},
		{"escaped quote", "INSERT INTO t (s) VALUES ('it''s; fine');", []string{"INSERT INTO t (s) VALUES ('it''s; fine')"}},
		{"semicolon in line comment", "SELECT 1; -- drop; never\nSELECT 2;", []string{"SELECT 1", "-- drop; never\nSELECT 2"}},
		{"block comment", "/* a; b */\nSELECT 1;", []string{"/* a; b */\nSELECT 1"}},
		{"dollar quoted body", "CREATE FUNCTION f() RETURNS int AS $$ BEGIN; RETURN 1; END; $$ LANGUAGE plpgsql;",
			[]string{"CREATE FUNCTION f() RETURNS int AS $$ BEGIN; RETURN 1; END; $$ LANGUAGE plpgsql"}},
		{"tagged dollar quote", "SELECT 1; DO $tag$ BEGIN PERFORM ';'; END $tag$;",
			[]string{"SELECT 1", "DO $tag$ BEGIN PERFORM ';'; END $tag$"}},
		{"semicolon in identifier", `SELECT "weird;name" FROM t;`, []string{`SELECT "weird;name" FROM t`}},
		{"semicolon in parens", "SELECT ('a;b');", []string{"SELECT ('a;b')"}},
		{"comment only stays one no-op statement", "-- nothing here\n", []string{"-- nothing here"}},
		{"blank", "  \n\t\n", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SplitStatements(tc.input)
			if len(got) != len(tc.want) {
				t.Fatalf("statement count = %d %q, want %d %q", len(got), got, len(tc.want), tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("statement %d = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}
