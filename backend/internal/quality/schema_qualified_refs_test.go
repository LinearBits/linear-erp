package quality

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/suites/ownership"
	"github.com/LinearBits/linear-erp/internal/testutil/schemasql"
)

var (
	publicQualifiedName = regexp.MustCompile(`\bpublic\."?([a-z_][a-z0-9_]*)"?`)

	// Index and sequence names, read from the migrations that create them.
	// Postgres puts an index in its table's schema, so a CREATE INDEX never
	// qualifies the index name.
	migrationCreateIndex = regexp.MustCompile(`(?is)\bCREATE\s+(?:UNIQUE\s+)?INDEX\s+(?:CONCURRENTLY\s+)?(?:IF\s+NOT\s+EXISTS\s+)?"?([a-z_][a-z0-9_]*)"?\s+ON\s+(?:ONLY\s+)?(?:(?:public|kernel|commerce|supply|finance|people|crm_ops|analytics|automation)\.)?"?([a-z_][a-z0-9_]*)"?`)
	migrationRenameIndex = regexp.MustCompile(`(?is)\bALTER\s+INDEX\s+(?:IF\s+EXISTS\s+)?(?:(?:public|kernel|commerce|supply|finance|people|crm_ops|analytics|automation)\.)?"?([a-z_][a-z0-9_]*)"?\s+RENAME\s+TO\s+"?([a-z_][a-z0-9_]*)"?`)
	migrationSequence    = regexp.MustCompile(`(?is)\b(?:CREATE|ALTER)\s+SEQUENCE\s+(?:IF\s+(?:NOT\s+)?EXISTS\s+)?(?:(?:public|kernel|commerce|supply|finance|people|crm_ops|analytics|automation)\.)?"?([a-z_][a-z0-9_]*)"?([^;]*)`)
	sequenceOwnedBy      = regexp.MustCompile(`(?is)\bOWNED\s+BY\s+(?:(?:public|kernel|commerce|supply|finance|people|crm_ops|analytics|automation)\.)?"?([a-z_][a-z0-9_]*)"?\.`)
)

// qualifiedRefs knows every name that moves with a suite table: the table,
// its indexes and its owned sequences (ALTER TABLE ... SET SCHEMA takes them
// along; internal/platform/suiteschema rewrites them alike).
type qualifiedRefs struct {
	// movable maps a name to what it is: "" for a table, or "index on t" /
	// "sequence of t".
	movable map[string]string
	// movableTables and tables (every table a migration created) place an
	// implicit serial/identity sequence, <table>_<column>_seq, that no
	// migration names.
	movableTables map[string]bool
	tables        map[string]bool
}

func suiteQualifiedRefs(t *testing.T) qualifiedRefs {
	t.Helper()
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	owners, err := ownership.Build(pluginkit.All())
	if err != nil {
		t.Fatal(err)
	}
	refs := qualifiedRefs{movable: make(map[string]string), movableTables: make(map[string]bool), tables: make(map[string]bool)}
	for table := range owners {
		refs.tables[table] = true
		if !suites.IsPinnedPublicTable(table) {
			refs.movableTables[table] = true
			refs.movable[table] = ""
		}
	}

	indexOn := make(map[string]string)
	sequenceOf := make(map[string]string)
	tableRenames := make(map[string]string)
	var indexRenames [][2]string
	for _, f := range schemasql.Files(t) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sql := strings.ToLower(migrationLineComment.ReplaceAllString(string(raw), ""))
		for _, m := range migrationCreateTable.FindAllStringSubmatch(sql, -1) {
			refs.tables[m[1]] = true
		}
		for _, m := range migrationRenameTable.FindAllStringSubmatch(sql, -1) {
			tableRenames[m[1]] = m[2]
			refs.tables[m[2]] = true
		}
		for _, m := range migrationCreateIndex.FindAllStringSubmatch(sql, -1) {
			switch m[1] {
			case "concurrently", "if", "on": // an unnamed CREATE INDEX
				continue
			}
			indexOn[m[1]] = m[2]
		}
		for _, m := range migrationRenameIndex.FindAllStringSubmatch(sql, -1) {
			indexRenames = append(indexRenames, [2]string{m[1], m[2]})
		}
		for _, m := range migrationSequence.FindAllStringSubmatch(sql, -1) {
			if owner := sequenceOwnedBy.FindStringSubmatch(m[2]); owner != nil {
				sequenceOf[m[1]] = owner[1]
			}
		}
	}
	// A table renamed after its index was created keeps the index.
	movableTable := func(table string) (string, bool) {
		for range 16 {
			if refs.movableTables[table] {
				return table, true
			}
			next, ok := tableRenames[table]
			if !ok {
				break
			}
			table = next
		}
		return "", false
	}
	for index, table := range indexOn {
		if final, ok := movableTable(table); ok {
			if _, taken := refs.movable[index]; !taken {
				refs.movable[index] = "index on " + final
			}
		}
	}
	for seq, table := range sequenceOf {
		if final, ok := movableTable(table); ok {
			if _, taken := refs.movable[seq]; !taken {
				refs.movable[seq] = "sequence of " + final
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, r := range indexRenames {
			what, ok := refs.movable[r[0]]
			if _, taken := refs.movable[r[1]]; ok && what != "" && !taken {
				refs.movable[r[1]] = what
				changed = true
			}
		}
	}
	return refs
}

// implicitSequenceTable places <table>_<column>_seq on the longest table name
// it starts with, so users_archive_id_seq belongs to users_archive, not users.
func (r qualifiedRefs) implicitSequenceTable(name string) (string, bool) {
	if !strings.HasSuffix(name, "_seq") {
		return "", false
	}
	best := ""
	for i := 1; i <= len(name)-len("_seq"); i++ {
		if name[i] == '_' && (r.tables[name[:i]] || r.movableTables[name[:i]]) {
			best = name[:i]
		}
	}
	return best, best != "" && r.movableTables[best]
}

func (r qualifiedRefs) hits(text string) []string {
	var hits []string
	for _, m := range publicQualifiedName.FindAllStringSubmatchIndex(text, -1) {
		name := text[m[2]:m[3]]
		what, ok := r.movable[name]
		switch {
		case ok:
		case strings.HasSuffix(name, "_xsuite_idx"):
			// suiteschema indexes the columns of a key it decouples, on the
			// suite table, so no migration names it.
			what = "index suiteschema adds for a decoupled key"
		case strings.HasPrefix(strings.TrimLeft(text[m[1]:], " \t"), "("):
			// Shaped like an implicit sequence but called: a function.
			continue
		default:
			table, movable := r.implicitSequenceTable(name)
			if !movable {
				continue
			}
			what = "sequence of " + table
		}
		hit := "public." + name
		if what != "" {
			hit += " (" + what + ")"
		}
		hits = append(hits, hit)
	}
	return hits
}

// Suite tables move to their suite schema (internal/platform/suiteschema),
// taking their indexes and owned sequences along; the search_path finds them
// there by their bare name. Code and the ERP migrations after the baseline
// name them unqualified, so they work in either layout. The baseline names
// them public.<table>: it runs before any table could leave public.
func TestSuiteTables_AreNotNamedPublicQualified(t *testing.T) {
	refs := suiteQualifiedRefs(t)
	root := erpBackendRoot(t)
	var offenders []string
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			// suiteschema rewrites these names and this gate checks them; their
			// tests spell them on purpose.
			slash := filepath.ToSlash(path)
			if strings.Contains(slash, "/internal/platform/suiteschema/") || strings.HasSuffix(slash, "/internal/quality/schema_qualified_refs_test.go") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if hits := refs.hits(string(raw)); len(hits) > 0 {
				rel, _ := filepath.Rel(root, path)
				offenders = append(offenders, rel+": "+strings.Join(hits, ", "))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range schemasql.AfterBaseline(t) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sql := migrationLineComment.ReplaceAllString(string(raw), "")
		if hits := refs.hits(sql); len(hits) > 0 {
			offenders = append(offenders, filepath.Base(f)+": "+strings.Join(hits, ", "))
		}
	}
	sort.Strings(offenders)
	if len(offenders) > 0 {
		t.Fatalf("suite tables, their indexes and owned sequences named public.<name>: they move to the suite schema, "+
			"where public.<name> does not resolve (DROP INDEX IF EXISTS public.<index> silently does nothing); drop the public. prefix:\n%s",
			strings.Join(offenders, "\n"))
	}
}

func TestSuiteTablesInSQLCQueriesUseSearchPath(t *testing.T) {
	refs := suiteQualifiedRefs(t)
	schemas := append([]string{"public"}, suites.Schemas()...)
	qualified := regexp.MustCompile(`(?i)\b(?:` + strings.Join(schemas, "|") + `)"?\s*\.\s*"?([a-z_][a-z0-9_]*)"?`)
	queries, err := filepath.Glob(filepath.Join(erpBackendRoot(t), "db", "sqlc", "queries", "*.sql"))
	if err != nil || len(queries) == 0 {
		t.Fatalf("expected ERP sqlc queries, got %v (%v)", queries, err)
	}
	for _, path := range queries {
		query, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sql := migrationLineComment.ReplaceAllString(string(query), "")
		for _, hit := range qualified.FindAllStringSubmatch(sql, -1) {
			if refs.movableTables[strings.ToLower(hit[1])] {
				t.Errorf("%s: use the ERP search path instead of %s", filepath.Base(path), hit[0])
			}
		}
	}
}

// A suite table named with its suite schema resolves only in the split layout:
// under ERP_SUITE_SCHEMAS=none the table is in public and the statement fails.
func TestSuiteTablesInGoSQLUseSearchPath(t *testing.T) {
	refs := suiteQualifiedRefs(t)
	root := erpBackendRoot(t)
	qualified := regexp.MustCompile(`(?i)\b(?:from|join|into|update|table|only)\s+"?(?:` + strings.Join(suites.Schemas(), "|") + `)"?\."?([a-z_][a-z0-9_]*)"?`)
	for _, dir := range []string{"internal", "cmd", "erp"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d os.DirEntry, err error) error {
			slash := filepath.ToSlash(path)
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") ||
				strings.Contains(slash, "/internal/platform/suiteschema/") || strings.HasSuffix(slash, "/internal/quality/schema_qualified_refs_test.go") {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, hit := range qualified.FindAllStringSubmatch(string(raw), -1) {
				if refs.movableTables[strings.ToLower(hit[1])] {
					rel, _ := filepath.Rel(root, path)
					t.Errorf("%s: %q does not resolve when ERP_SUITE_SCHEMAS keeps the table in public; drop the schema", rel, hit[0])
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestQualifiedRefsCoverIndexesAndSequences(t *testing.T) {
	refs := qualifiedRefs{
		movable: map[string]string{
			"sales": "", "idx_sales_date": "index on sales", "idx_sales_day": "index on sales", "sales_seq_no": "sequence of sales",
		},
		movableTables: map[string]bool{"sales": true, "users": true},
		tables:        map[string]bool{"sales": true, "users": true, "users_archive": true, "schema_migrations": true},
	}
	cases := map[string][]string{
		"DROP INDEX IF EXISTS public.idx_sales_date;":                   {"public.idx_sales_date (index on sales)"},
		`ALTER INDEX public."idx_sales_day" RENAME TO x;`:               {"public.idx_sales_day (index on sales)"},
		"SELECT nextval('public.sales_id_seq')":                         {"public.sales_id_seq (sequence of sales)"},
		"SELECT setval('public.sales_seq_no', 1)":                       {"public.sales_seq_no (sequence of sales)"},
		"SELECT * FROM public.sales":                                    {"public.sales"},
		"SELECT nextval('public.users_archive_id_seq')":                 nil,
		"SELECT nextval('public.schema_migrations_id_seq')":             nil,
		"PERFORM public.sales_next_seq (NEW.id)":                        nil,
		"DROP INDEX public.idx_audit_log_time":                          nil,
		"DROP INDEX IF EXISTS public.sales_customer_id_fkey_xsuite_idx": {"public.sales_customer_id_fkey_xsuite_idx (index suiteschema adds for a decoupled key)"},
	}
	for in, want := range cases {
		if got := refs.hits(in); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("hits(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMigrationIndexAndSequencePatterns(t *testing.T) {
	sql := strings.ToLower(`CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS idx_a ON ONLY public.sales (x);
CREATE INDEX idx_b ON sales USING btree (y);
CREATE INDEX ON sales (z);
ALTER INDEX IF EXISTS public.idx_b RENAME TO idx_c;
CREATE SEQUENCE IF NOT EXISTS public.sales_no_seq AS integer OWNED BY public.sales.no;
ALTER SEQUENCE public.legacy_counter OWNED BY sales.id;
CREATE SEQUENCE public.free_counter;`)
	var indexes []string
	for _, m := range migrationCreateIndex.FindAllStringSubmatch(sql, -1) {
		indexes = append(indexes, m[1]+"@"+m[2])
	}
	if got := strings.Join(indexes, ","); got != "idx_a@sales,idx_b@sales" {
		t.Errorf("indexes = %s", got)
	}
	if m := migrationRenameIndex.FindStringSubmatch(sql); m == nil || m[1] != "idx_b" || m[2] != "idx_c" {
		t.Errorf("rename = %q", m)
	}
	var owned []string
	for _, m := range migrationSequence.FindAllStringSubmatch(sql, -1) {
		if o := sequenceOwnedBy.FindStringSubmatch(m[2]); o != nil {
			owned = append(owned, m[1]+"@"+o[1])
		} else {
			owned = append(owned, m[1])
		}
	}
	if got := strings.Join(owned, ","); got != "sales_no_seq@sales,legacy_counter@sales,free_counter" {
		t.Errorf("sequences = %s", got)
	}
}
