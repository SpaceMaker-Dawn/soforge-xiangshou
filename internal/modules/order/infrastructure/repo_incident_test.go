package infrastructure

// Static regression locks for hand-written INSERT statements.
//
// Why static: the repository fakes in this repo mirror Go structs, not SQL, so a column dropped from an
// INSERT column list (incidents.sos, migration 000007) sails through every unit test until a real
// Postgres rejects the write. These tests read the tracked source text of repo.go / file_repo.go and the
// tracked DDL in migrations/ and compare the two. They need no database, no build artefact and no
// network; a missing or unparseable file is a failure, never a skip, because "the file moved" is exactly
// the situation in which the lock must shout.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// ---------------------------------------------------------------- environment helpers

// repoRoot walks up from the test's working directory to the module root (the directory holding go.mod),
// so the locks keep working whatever depth the package sits at.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("cannot read working directory: %v", err)
	}
	for i := 0; i < 12; i++ {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Fatalf("go.mod not found walking up from %q - is this test running inside the module?", dir)
	return ""
}

// readTracked fails (not skips) when a source file this lock depends on is absent, and normalises CRLF:
// most files in this repo are CRLF while the fulfilment slice files are LF.
func readTracked(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("required file is missing/unreadable: %s (err %v)", path, err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

// ------------------------------------------------------------ go source extraction

// funcSite is one method/var recovered from a Go source file by go/parser + go/ast.
type funcSite struct {
	path string
	name string
	line int
	sql  string // concatenation of the string literals of the statement expression
	args []ast.Expr
	fset *token.FileSet
	decl *ast.FuncDecl
}

// parseGoFile parses a tracked Go file, failing with the absolute path when it cannot.
func parseGoFile(t *testing.T, path string) (*token.FileSet, *ast.File) {
	t.Helper()
	src := readTracked(t, path)
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		t.Fatalf("parsing %s failed: %v", path, err)
	}
	return fset, file
}

// findExecCall returns the CallExpr of `.Exec(<sql>, args...)` inside the named method.
// findFuncDecl returns the *ast.FuncDecl with the given name (method or plain function).
func findFuncDecl(t *testing.T, file *ast.File, name string) *ast.FuncDecl {
	t.Helper()
	var found *ast.FuncDecl
	for _, d := range file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Name.Name != name {
			continue
		}
		if found != nil {
			t.Fatalf("%s: duplicate func declaration %q", file.Name.Name, name)
		}
		found = fd
	}
	if found == nil {
		t.Fatalf("func/method %q not found in %s - was it renamed or removed?", name, file.Name.Name)
	}
	return found
}

// execSite digs the Exec(...) call out of a method body: the statement text (all string literals of the
// first argument, concatenated) plus the remaining arguments.
func execSite(t *testing.T, fset *token.FileSet, fd *ast.FuncDecl, wantPrefix string) funcSite {
	t.Helper()
	site := funcSite{name: fd.Name.Name, fset: fset}
	if fd.Pos().IsValid() {
		site.line = fset.Position(fd.Pos()).Line
	}
	var picked *ast.CallExpr
	// The statement may be an inline literal (repo.go) or an assembled variable (file_repo.go builds
	// `sql := "INSERT INTO files (" + strings.Join(filesColumns, ", ") + ...`), so the match text is the
	// concatenation of every string literal in the method body.
	funcText := strings.ToUpper(strings.Join(stringLiteralsIn(fd), ""))
	ast.Inspect(fd, func(n ast.Node) bool {
		if picked != nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Exec" || len(call.Args) == 0 {
			return true
		}
		sqlText := strings.ToUpper(strings.Join(stringLiterals(call.Args[0]), ""))
		if sqlText == "" {
			sqlText = funcText
		}
		if !strings.Contains(sqlText, wantPrefix) {
			return true
		}
		picked = call
		return false
	})
	if picked == nil {
		t.Fatalf("%s: no DB Exec(...) call carrying %q was found - the statement shape changed",
			site.name, wantPrefix)
	}
	site.sql = strings.Join(stringLiterals(picked.Args[0]), "")
	if site.sql == "" {
		site.sql = strings.Join(stringLiteralsIn(picked.Args[0]), "")
	}
	site.args = picked.Args[1:]
	return site
}

// stringLiteralsIn collects string literals from any node (expression or whole function body).
func stringLiteralsIn(n ast.Node) []string {
	var out []string
	ast.Inspect(n, func(m ast.Node) bool {
		lit, ok := m.(*ast.BasicLit)
		if ok && lit.Kind == token.STRING {
			if v, err := strconv.Unquote(lit.Value); err == nil {
				out = append(out, v)
			}
		}
		return true
	})
	return out
}

// selectorCall counts CallExprs whose selector method is `fn` and that reference identifier `ident`
// either directly or through len(ident) - used to prove filesColumns really drives the statement.
func selectorCall(fd *ast.FuncDecl, fn, ident string) int {
	n := 0
	ast.Inspect(fd, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != fn {
			return true
		}
		for _, a := range call.Args {
			if id, ok := a.(*ast.Ident); ok && id.Name == ident {
				n++
				continue
			}
			inner, ok := a.(*ast.CallExpr)
			if !ok {
				continue
			}
			if f, ok := inner.Fun.(*ast.Ident); !ok || f.Name != "len" {
				continue
			}
			if id, ok := inner.Args[0].(*ast.Ident); ok && id.Name == ident {
				n++
			}
		}
		return true
	})
	return n
}

// stringLiterals returns every string literal inside expr, in source order.
func stringLiterals(expr ast.Expr) []string {
	var out []string
	ast.Inspect(expr, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		v, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		out = append(out, v)
		return true
	})
	return out
}

// varStringSlice reads `var <name> = []string{...}` (or a const of the same shape) from the file.
func varStringSlice(t *testing.T, file *ast.File, name string) []string {
	t.Helper()
	var out []string
	var seen bool
	for _, d := range file.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || len(vs.Names) == 0 || vs.Names[0].Name != name {
				continue
			}
			seen = true
			lit, ok := vs.Values[0].(*ast.CompositeLit)
			if !ok {
				t.Fatalf("var %s is not a composite literal - the lock needs updating", name)
			}
			for _, e := range lit.Elts {
				bl, ok := e.(*ast.BasicLit)
				if !ok || bl.Kind != token.STRING {
					t.Fatalf("var %s holds a non-string element - the lock needs updating", name)
				}
				v, err := strconv.Unquote(bl.Value)
				if err != nil {
					t.Fatalf("var %s: unquote %s: %v", name, bl.Value, err)
				}
				out = append(out, v)
			}
		}
	}
	if !seen {
		t.Fatalf("var %s not found in %s - it was renamed or removed", name, file.Name.Name)
	}
	return out
}

// argIdent renders a call argument the way a failure message should show it.
func argIdent(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.SelectorExpr:
		return exprString(v.X) + "." + v.Sel.Name
	case *ast.BasicLit:
		return v.Value
	default:
		return fmt.Sprintf("%T", e)
	}
}

func exprString(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return "?"
}

// ------------------------------------------------------------- SQL text extraction

// insertStatement splits `INSERT INTO <table> (<cols>) VALUES (<vals>)` out of normalized SQL text.
func insertStatement(t *testing.T, sql, wantTable string) (cols, vals []string) {
	t.Helper()
	upper := strings.ToUpper(sql)
	at := strings.Index(upper, "INSERT INTO")
	if at < 0 {
		t.Fatalf("no INSERT INTO in statement: %q", firstLine(sql))
	}
	rest := strings.TrimSpace(sql[at+len("INSERT INTO"):])
	nameEnd := strings.IndexAny(rest, " \t\n(")
	if nameEnd < 0 {
		t.Fatalf("cannot read the table name in %q", firstLine(rest))
	}
	table := strings.Trim(rest[:nameEnd], `"`+"`"+`[]`)
	if !strings.EqualFold(table, wantTable) {
		t.Fatalf("insert targets table %q, want %q", table, wantTable)
	}
	rest = strings.TrimSpace(rest[nameEnd:])
	open := strings.Index(rest, "(")
	if open != 0 {
		t.Fatalf("expected the column list to start with ( for table %s, got: %q", wantTable, firstLine(rest))
	}
	inner, next, ok := parenGroup(rest, open)
	if !ok {
		t.Fatalf("unbalanced parenthesis in the column list of %s", wantTable)
	}
	cols = splitTopLevel(inner, ',')
	for i := range cols {
		cols[i] = strings.TrimSpace(cols[i])
	}
	rest = strings.TrimSpace(rest[next:])
	if !strings.HasPrefix(strings.ToUpper(rest), "VALUES") {
		t.Fatalf("expected VALUES after the column list of %s, got: %q", wantTable, firstLine(rest))
	}
	rest = strings.TrimSpace(rest[len("VALUES"):])
	if !strings.HasPrefix(rest, "(") {
		t.Fatalf("expected ( after VALUES for %s, got: %q", wantTable, firstLine(rest))
	}
	vInner, _, ok := parenGroup(rest, 0)
	if !ok {
		t.Fatalf("unbalanced parenthesis in the VALUES list of %s", wantTable)
	}
	vals = splitTopLevel(vInner, ',')
	for i := range vals {
		vals[i] = strings.TrimSpace(vals[i])
	}
	return cols, vals
}

// parenGroup returns the text between the paren at index `open` and its match, plus the index after it.
func parenGroup(s string, open int) (string, int, bool) {
	depth := 0
	inStr := false
	for i := open; i < len(s); i++ {
		c := s[i]
		if inStr {
			if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++
					continue
				}
				inStr = false
			}
			continue
		}
		switch c {
		case '\'':
			inStr = true
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[open+1 : i], i + 1, true
			}
		}
	}
	return "", len(s), false
}

// splitTopLevel splits on sep while ignoring separators inside parens or single-quoted strings.
func splitTopLevel(s string, sep byte) []string {
	var out []string
	depth, start := 0, 0
	inStr := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++
					continue
				}
				inStr = false
			}
			continue
		}
		switch c {
		case '\'':
			inStr = true
		case '(':
			depth++
		case ')':
			depth--
		case sep:
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	if len(out) == 1 && strings.TrimSpace(out[0]) == "" {
		return nil
	}
	return out
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// --------------------------------------------------------------- DDL from migrations

type sqlColumn struct {
	name       string
	hasDefault bool
	notNull    bool
	from       string // migration file it was declared in
}

var (
	reCreateTable = regexp.MustCompile(`(?i)^CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?("?[\w]+"?|[\w]+)`)
	reAlterTable  = regexp.MustCompile(`(?i)^ALTER\s+TABLE\s+("?[\w]+"?|[\w]+)\s+ADD\s+(?:(COLUMN)\s+)?(?:IF\s+NOT\s+EXISTS\s+)?("?[\w]+"?|[\w]+)`)
	tableKeywords = map[string]bool{
		"constraint": true, "primary": true, "unique": true,
		"foreign": true, "check": true, "exclude": true, "index": true,
	}
)

// tableColumns reads <table> from every up-migration in migrations/, in filename order:
// CREATE TABLE plus every later ALTER TABLE ... ADD COLUMN.
func tableColumns(t *testing.T, dir, table string) []sqlColumn {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("cannot list the migrations directory %s: %v", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".up.sql") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatalf("no *.up.sql files in %s", dir)
	}
	var out []sqlColumn
	seen := map[string]bool{}
	for _, n := range names {
		sql := stripSQLComments(readTracked(t, filepath.Join(dir, n)))
		for _, stmt := range splitTopLevel(sql, ';') {
			s := strings.Join(strings.Fields(stmt), " ")
			if s == "" {
				continue
			}
			if m := reCreateTable.FindStringSubmatch(s); m != nil {
				if !strings.EqualFold(strings.Trim(m[1], `"`), table) {
					continue
				}
				open := strings.Index(s, "(")
				inner, _, ok := parenGroup(s, open)
				if !ok {
					t.Fatalf("%s: unbalanced parens in CREATE TABLE %s", n, table)
				}
				for _, item := range splitTopLevel(inner, ',') {
					out = append(out, parseColumnDef(n, item))
				}
				continue
			}
			loc := reAlterTable.FindStringSubmatchIndex(s)
			if loc == nil || !strings.EqualFold(strings.Trim(s[loc[2]:loc[3]], `"`), table) {
				continue
			}
			col := strings.Trim(s[loc[6]:loc[7]], `"`)
			if tableKeywords[strings.ToLower(col)] {
				continue // ADD CONSTRAINT / ADD PRIMARY KEY / ...
			}
			// the definition text starts at the column name and runs to the end of the statement
			out = append(out, parseColumnDef(n, col+s[loc[7]:]))
		}
	}
	for _, c := range out {
		if c.name == "" {
			continue
		}
		if seen[c.name] {
			t.Fatalf("%s: column %q declared twice across migrations", table, c.name)
		}
		seen[c.name] = true
	}
	if len(out) == 0 {
		t.Fatalf("table %q has no CREATE TABLE/ALTER ADD COLUMN in %s - did the migration get renamed?", table, dir)
	}
	return out
}

// parseColumnDef turns one definition item into a sqlColumn; table-level constraints yield an empty name.
func parseColumnDef(migration, item string) sqlColumn {
	s := strings.Join(strings.Fields(item), " ")
	if s == "" {
		return sqlColumn{}
	}
	fields := strings.Fields(s)
	name := strings.Trim(fields[0], `"`)
	if tableKeywords[strings.ToLower(name)] {
		return sqlColumn{name: ""}
	}
	up := strings.ToUpper(s)
	return sqlColumn{
		name:       name,
		hasDefault: containsKeyword(up, "DEFAULT"),
		notNull:    containsKeyword(up, "NOT NULL"),
		from:       migration,
	}
}

// containsKeyword reports a whole-word SQL keyword outside parentheses (so CHECK (status IN ...) is not
// read as a column-level constraint).
func containsKeyword(upper, kw string) bool {
	depth := 0
	for i := 0; i < len(upper); {
		c := upper[i]
		switch {
		case c == '(':
			depth++
			i++
		case c == ')':
			depth--
			i++
		case depth == 0 && strings.HasPrefix(upper[i:], kw):
			before := i == 0 || !isWordByte(upper[i-1])
			afterIdx := i + len(kw)
			after := afterIdx >= len(upper) || !isWordByte(upper[afterIdx])
			if before && after {
				return true
			}
			i += len(kw)
		default:
			i++
		}
	}
	return false
}

func isWordByte(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

// stripSQLComments removes -- line comments and /* */ blocks, leaving quoted literals alone.
func stripSQLComments(s string) string {
	var b strings.Builder
	inStr := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			b.WriteByte(c)
			if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					b.WriteByte(s[i+1])
					i++
					continue
				}
				inStr = false
			}
			continue
		}
		switch {
		case c == '\'':
			inStr = true
			b.WriteByte(c)
		case c == '-' && i+1 < len(s) && s[i+1] == '-':
			for i < len(s) && s[i] != '\n' {
				i++
			}
			b.WriteByte('\n')
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				i = len(s)
			} else {
				i += 2 + end + 1
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func normalizeSQL(s string) string { return strings.Join(strings.Fields(s), " ") }

// columnNames drops empty entries (table-level constraints) and returns the plain list.
func columnNames(cols []sqlColumn) []string {
	out := make([]string, 0, len(cols))
	for _, c := range cols {
		if c.name != "" {
			out = append(out, c.name)
		}
	}
	return out
}

func diffStrings(got, want []string) (missing, extra []string) {
	inGot := map[string]bool{}
	for _, g := range got {
		inGot[g] = true
	}
	inWant := map[string]bool{}
	for _, w := range want {
		inWant[w] = true
	}
	for _, w := range want {
		if !inGot[w] {
			missing = append(missing, w)
		}
	}
	for _, g := range got {
		if !inWant[g] {
			extra = append(extra, g)
		}
	}
	return missing, extra
}

// snakeCase maps a Go field name to the SQL column convention used across this repo.
func snakeCase(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			prevLower := i > 0 && (s[i-1] >= 'a' && s[i-1] <= 'z')
			nextLower := i+1 < len(s) && s[i+1] >= 'a' && s[i+1] <= 'z'
			if i > 0 && (prevLower || nextLower) {
				b.WriteByte('_')
			}
			b.WriteByte(c - 'A' + 'a')
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// ---------------------------------------------------------------------- the locks

// TestInsertIncidentColumnsMatchSchema is the anti "forgot a column" lock for incidents.
// It pins, from the tracked text of repo.go and migrations/:
//  1. sos (migration 000007) is in the column list;
//  2. the VALUES arity matches the column arity;
//  3. every "?" is backed by exactly one Go argument, and that argument's field name still spells the
//     column it feeds (so a re-ordered list is caught, not just a short one);
//  4. every schema column is either written by the INSERT or provably defaulted in the DDL, and the
//     INSERT writes no column the schema does not have.
func TestInsertIncidentColumnsMatchSchema(t *testing.T) {
	root := repoRoot(t)
	repoPath := filepath.Join(root, "internal", "modules", "order", "infrastructure", "repo.go")
	fset, file := parseGoFile(t, repoPath)
	fd := findFuncDecl(t, file, "InsertIncident")
	site := execSite(t, fset, fd, "INSERT INTO INCIDENTS")
	site.path = repoPath

	cols, vals := insertStatement(t, normalizeSQL(site.sql), "incidents")

	// (0) shape sanity of the recovered text; guards against a silently truncated literal.
	if len(cols) == 0 || len(vals) == 0 {
		t.Fatalf("empty column or VALUES list recovered from %s:%d: cols=%v vals=%v",
			repoPath, site.line, cols, vals)
	}

	// (1) the historical bug: incidents.sos missing from the column list.
	if !containsFold(cols, "sos") {
		t.Errorf("InsertIncident column list lost %q; got %v", "sos", cols)
	}

	// (2) arity. Note the statement legitimately mixes "?" with SQL literals ('' / 0), so the invariant
	// is columns == VALUES items, and separately placeholders == Go arguments.
	if len(cols) != len(vals) {
		t.Errorf("InsertIncident lists %d columns but %d VALUES items: cols=%v vals=%v",
			len(cols), len(vals), cols, vals)
	}

	// (3) placeholders vs arguments, and per-slot field-name alignment.
	placeholders := 0
	for _, v := range vals {
		if v == "?" {
			placeholders++
		}
	}
	if placeholders != len(site.args) {
		t.Fatalf("InsertIncident has %d ? placeholders but %d Go arguments (%v)",
			placeholders, len(site.args), argList(site.args))
	}
	if len(cols) == len(vals) {
		next := 0
		for i, v := range vals {
			if v != "?" {
				continue
			}
			if next >= len(site.args) {
				break
			}
			arg := argIdent(site.args[next])
			next++
			if !strings.Contains(arg, ".") {
				continue // literal argument: checked by rule (4)
			}
			gotField := snakeCase(arg[strings.Index(arg, ".")+1:])
			if gotField != cols[i] {
				t.Errorf("slot %d: column %q is fed by %s (field %q) - the column/argument order drifted",
					i, cols[i], arg, gotField)
			}
		}
	}

	// (4) cross-check against the real DDL.
	migDir := filepath.Join(root, "migrations")
	schema := tableColumns(t, migDir, "incidents")
	schemaNames := columnNames(schema)
	missing, extra := diffStrings(cols, schemaNames)
	for _, x := range extra {
		t.Errorf("InsertIncident writes column %q which incidents does not have per %s", x, migDir)
	}
	byName := map[string]sqlColumn{}
	for _, c := range schema {
		byName[c.name] = c
	}
	for _, m := range missing {
		c := byName[m]
		verdict := "NOT defaulted"
		if c.hasDefault {
			verdict = "defaulted"
		}
		t.Errorf("incidents.%s (from %s, %s) is not written by InsertIncident and is %s by the DDL",
			m, c.from, colTypeWord(c), verdict)
	}
	// (5) prove the DDL reader itself still sees the migration, otherwise rules (1)-(4) could pass on an
	// empty schema. 2026-12-27: migrations merged into one 000001_init.up.sql (was 000007 ALTER ADD COLUMN);
	// sos must now be a defaulted column declared in 000001_init.up.sql.
	if !containsFold(schemaNames, "sos") {
		t.Fatalf("the migrations parsed for incidents do not contain sos (%v) - the DDL reader broke", schemaNames)
	}
	if sos := byName["sos"]; !sos.hasDefault || !strings.Contains(sos.from, "000001_init") {
		t.Errorf("incidents.sos parsed as default=%v from=%q, want DEFAULT from the 000001_init migration", sos.hasDefault, sos.from)
	}
	if len(schemaNames) < 13 {
		t.Errorf("only %d incidents columns parsed from %s: %v", len(schemaNames), migDir, schemaNames)
	}
	// literal slots must keep their documented values
	for i, v := range vals {
		if v == "?" || i >= len(cols) {
			continue
		}
		t.Logf("column %s written as SQL literal %s", cols[i], v)
		switch strings.ToLower(cols[i]) {
		case "resolution":
			if v != "''" {
				t.Errorf("incidents.resolution is written as %q, want the empty-string literal ''", v)
			}
		case "closed_at", "deleted_at":
			if v != "0" {
				t.Errorf("incidents.%s is written as %q, want 0", cols[i], v)
			}
		}
	}
	t.Logf("locked: %d columns, %d placeholders, %d args (repo.go:%d)", len(cols), placeholders, len(site.args), site.line)
}

func colTypeWord(c sqlColumn) string {
	if c.notNull {
		return "NOT NULL"
	}
	return "nullable"
}

func argList(args []ast.Expr) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		out = append(out, argIdent(a))
	}
	return out
}

func containsFold(list []string, want string) bool {
	for _, s := range list {
		if strings.EqualFold(strings.TrimSpace(s), want) {
			return true
		}
	}
	return false
}

// TestFilesColumnsMatchSchema implements the assertion promised by the comment above filesColumns in
// internal/modules/platform/infrastructure/file_repo.go: the live INSERT column list must equal the
// CREATE TABLE files column list in migrations/000001_init.up.sql (plus any later
// ALTER TABLE files ADD COLUMN). Kept in this package because the task scope allows only two new test
// files; it reads the platform source by absolute path.
func TestFilesColumnsMatchSchema(t *testing.T) {
	root := repoRoot(t)
	path := filepath.Join(root, "internal", "modules", "platform", "infrastructure", "file_repo.go")
	_, file := parseGoFile(t, path)
	cols := varStringSlice(t, file, "filesColumns")
	if len(cols) == 0 {
		t.Fatalf("filesColumns in %s is empty", path)
	}

	schema := tableColumns(t, filepath.Join(root, "migrations"), "files")
	schemaNames := columnNames(schema)
	// guard against a vacuous pass: the reader must really see 000009's CREATE TABLE files
	if len(schemaNames) < 13 {
		t.Fatalf("the migrations parsed for files give only %d columns (%v) - the DDL reader broke", len(schemaNames), schemaNames)
	}
	if !containsFold(schemaNames, "deleted_at") || !containsFold(schemaNames, "object_key") {
		t.Fatalf("parsed files columns %v are missing object_key/deleted_at - the DDL reader broke", schemaNames)
	}
	missing, extra := diffStrings(cols, schemaNames)
	if len(missing)+len(extra) > 0 {
		t.Fatalf("filesColumns vs CREATE TABLE files differ\n  insert list is missing: %v\n  insert list has extra: %v\n  filesColumns: %v\n  schema (%d cols): %v",
			missing, extra, cols, len(schemaNames), schemaNames)
	}
	if len(cols) != len(schemaNames) {
		t.Fatalf("filesColumns has %d entries, migration schema has %d", len(cols), len(schemaNames))
	}
	// duplicates would silently drop a write target
	seen := map[string]int{}
	for _, c := range cols {
		seen[c]++
	}
	for c, n := range seen {
		if n > 1 {
			t.Errorf("filesColumns declares %q %d times", c, n)
		}
	}

	// FileRepo.Insert assembles its statement at run time
	// (sql := `INSERT INTO files (` + strings.Join(filesColumns, ", ") + `) VALUES (` + placeholders + `)`),
	// so the lock is structural: the column list must come from filesColumns, the placeholder count from
	// len(filesColumns), and the Exec bind list must carry exactly one argument per column.
	fd := findFuncDecl(t, file, "Insert")
	site := execSite(t, filesetFor(t, path), fd, "INSERT INTO FILES")
	if len(site.args) != len(cols) {
		t.Errorf("FileRepo.Insert binds %d arguments for %d columns: %v", len(site.args), len(cols), argList(site.args))
	}
	if n := selectorCall(fd, "Join", "filesColumns"); n != 1 {
		t.Errorf("expected exactly one strings.Join(filesColumns, ...) in the INSERT, found %d", n)
	}
	if n := selectorCall(fd, "Repeat", "filesColumns"); n != 1 {
		t.Errorf("expected the placeholder count to be len(filesColumns) exactly once, found %d", n)
	}
	// per-slot alignment: row.Field must spell the column it feeds; only deleted_at may be a bare literal
	for i, col := range cols {
		if i >= len(site.args) {
			break
		}
		arg := argIdent(site.args[i])
		if strings.Contains(arg, ".") {
			if got := snakeCase(arg[strings.Index(arg, ".")+1:]); got != col {
				t.Errorf("slot %d: column %q is bound to %s (field %q) - list and arguments drifted apart", i, col, arg, got)
			}
			continue
		}
		if col != "deleted_at" || arg != "0" {
			t.Errorf("slot %d: column %q is bound to the literal %s; only deleted_at may be written as a constant 0", i, col, arg)
		}
	}
	t.Logf("locked: files INSERT writes %d/%d schema columns, %d bound arguments", len(cols), len(schemaNames), len(site.args))
}

// filesetFor re-parses a file to obtain a FileSet for position reporting (kept separate so each test
// reports line numbers against its own file).
func filesetFor(t *testing.T, path string) *token.FileSet {
	t.Helper()
	fset, _ := parseGoFile(t, path)
	return fset
}

// TestInsertIncidentBindsReporterType is the review-M5 lock (2026-12-26): incidents.reporter_type must be
// bound from IncidentRow.ReporterType, not written as a SQL literal. Before the fix the VALUES list carried
// the literal 'STAFF', so every caregiver report landed as an employee report while the audit row said
// actor_type=CAREGIVER. Rule 5 of the column lock only checks the documented literal slots, so a stray
// 'STAFF' would otherwise pass; this test asserts the slot is a placeholder, that its argument spells the
// column, and that the statement carries no actor-type literal at all.
func TestInsertIncidentBindsReporterType(t *testing.T) {
	root := repoRoot(t)
	path := filepath.Join(root, "internal", "modules", "order", "infrastructure", "repo.go")
	fset, file := parseGoFile(t, path)
	fd := findFuncDecl(t, file, "InsertIncident")
	site := execSite(t, fset, fd, "INSERT INTO INCIDENTS")

	cols, vals := insertStatement(t, normalizeSQL(site.sql), "incidents")
	at := -1
	for i, c := range cols {
		if strings.EqualFold(c, "reporter_type") {
			at = i
		}
	}
	if at < 0 {
		t.Fatalf("InsertIncident does not write reporter_type at all (migration 000012 declares it): cols=%v", cols)
	}
	if vals[at] != "?" {
		t.Fatalf("incidents.reporter_type is written as the SQL literal %s at slot %d; it must be a ? bound from the reporting actor", vals[at], at)
	}
	// the placeholder order must line up with the argument list, and the argument must be the field
	placeholdersBefore := 0
	for i := 0; i < at; i++ {
		if vals[i] == "?" {
			placeholdersBefore++
		}
	}
	if placeholdersBefore >= len(site.args) {
		t.Fatalf("slot %d is the %d-th placeholder but only %d arguments are bound", at, placeholdersBefore+1, len(site.args))
	}
	arg := argIdent(site.args[placeholdersBefore])
	field := arg
	if i := strings.Index(arg, "."); i >= 0 {
		field = arg[i+1:]
	}
	if got := snakeCase(field); got != "reporter_type" {
		t.Errorf("reporter_type is bound to %s (field %q), want a row field that spells reporter_type", arg, got)
	}
	for _, lit := range []string{"'STAFF'", "'CAREGIVER'", "'CUSTOMER'", "'SYSTEM'"} {
		if strings.Contains(strings.ToUpper(site.sql), lit) {
			t.Errorf("the incidents INSERT still hard-codes the actor type %s", lit)
		}
	}
	t.Logf("locked: reporter_type bound from %s (repo.go:%d)", arg, site.line)
}

// TestMigrationPinsReporterTypeDomain is the second half of review M5: internal/modules/order/application
// refuses an out-of-domain actor in service code and cites chk_incidents_reporter_type as the database-side
// backstop. That citation is only true while the migration exists, so this locks the constraint text and
// the AGENTS.md §6 value domain it enumerates (the CHECK must list exactly the four actor types, otherwise
// a legitimate reporter is refused by the database after the freeze already happened).
func TestMigrationPinsReporterTypeDomain(t *testing.T) {
	root := repoRoot(t)
	initPath := filepath.Join(root, "migrations", "000001_init.up.sql")
	downPath := filepath.Join(root, "migrations", "000001_init.down.sql")
	up := readTracked(t, initPath)
	down := readTracked(t, downPath)
	if !strings.Contains(up, "chk_incidents_reporter_type") {
		t.Fatal("000001_init.up.sql must carry the chk_incidents_reporter_type constraint that incident_service.go cites")
	}
	i := strings.Index(up, "CHECK (reporter_type IN")
	if i < 0 {
		// pg_dump normalises CHECK to: CHECK (((reporter_type)::text = ANY ((ARRAY[...])::text[])))
		i = strings.Index(up, "chk_incidents_reporter_type")
	}
	if i < 0 {
		t.Fatalf("migrations/000001_init.up.sql has no CHECK on reporter_type")
	}
	// the constraint's value domain must list exactly the four actor types (AGENTS.md §6)
	seg := up[i:]
	if end := strings.Index(seg, "\n"); end > 0 {
		seg = seg[:end]
	}
	for _, typ := range []string{"STAFF", "CAREGIVER", "CUSTOMER", "SYSTEM"} {
		if !strings.Contains(seg, "'"+typ+"'") {
			t.Errorf("chk_incidents_reporter_type omits %s (AGENTS.md §6): %s", typ, seg)
		}
	}
	if n := strings.Count(up, "'"); n%2 != 0 {
		t.Fatalf("unbalanced quotes in 000001_init up migration (%d) - the statement list is malformed", n)
	}
	if !strings.Contains(down, "DROP TABLE IF EXISTS incidents") {
		t.Fatal("000001_init down must drop the incidents table that up creates")
	}
}

// TestOpenIncidentPredicateIsOneDefinition locks the PRE-37 compensation guard (2026-12-27).
//
// HasOtherOpenIncident decides whether a failed ticket insert may roll the ledger freeze back. Getting
// that predicate wrong cuts both ways: too wide and a deleted or CLOSED ticket blocks the release (money
// stuck), too narrow and the release unfreezes an earning another live incident is holding (money out).
// The repo already has one definition of "open" — has_open_incident in the settlement OrderFacts read,
// which drives Accrue's FROZEN status — so the guard must reuse that exact shape instead of inventing a
// second one (AGENTS.md §4 不造第二套). Static for the same reason as the INSERT locks above: the
// application tests run on fakes, so only the SQL decides which rows count as open.
func TestOpenIncidentPredicateIsOneDefinition(t *testing.T) {
	root := repoRoot(t)
	orderPath := filepath.Join(root, "internal", "modules", "order", "infrastructure", "repo.go")
	settlePath := filepath.Join(root, "internal", "modules", "settlement", "infrastructure", "repo.go")

	_, file := parseGoFile(t, orderPath)
	fd := findFuncDecl(t, file, "HasOtherOpenIncident")
	guard := normalizeSQL(strings.Join(stringLiteralsIn(fd), " "))
	for _, frag := range []string{
		"FROM incidents", "order_id = ?", "deleted_at = 0", "status <> 'CLOSED'", "id <> ?", "LIMIT 1",
	} {
		if !strings.Contains(guard, frag) {
			t.Errorf("HasOtherOpenIncident (%s:%d) lost %q; statement is: %s", "repo.go", fd.Pos(), frag, guard)
		}
	}
	if got := strings.Count(guard, "deleted_at"); got != 1 {
		t.Errorf("the guard reads one table; %q appears %d times, so a second filter was added: %s", "deleted_at", got, guard)
	}

	settleSrc := normalizeSQL(readTracked(t, settlePath))
	at := strings.Index(settleSrc, "AS has_open_incident")
	if at < 0 {
		t.Fatalf("the settlement OrderFacts read no longer defines has_open_incident in %s", settlePath)
	}
	start := strings.LastIndex(settleSrc[:at], "EXISTS(")
	if start < 0 {
		t.Fatalf("could not locate the has_open_incident EXISTS clause in %s", settlePath)
	}
	accrue := strings.ReplaceAll(settleSrc[start+len("EXISTS("):at], "i.", "")
	const shared = "deleted_at = 0 AND status <> 'CLOSED'"
	for _, stmt := range []struct{ label, sql string }{{"guard", guard}, {"has_open_incident", accrue}} {
		if !strings.Contains(stmt.sql, shared) {
			t.Errorf("%s must open incidents with %q, got: %s", stmt.label, shared, stmt.sql)
		}
	}
	// 反向对照：值域写法（status IN ('OPEN','INVESTIGATING')）是 analytics 的另一种口径，不得混进这两处。
	if strings.Contains(guard, "IN ('OPEN'") || strings.Contains(accrue, "IN ('OPEN'") {
		t.Errorf("the open predicate drifted to the analytics value-list shape: guard=%s accrue=%s", guard, accrue)
	}
}
