package quality

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	migrationLineComment = regexp.MustCompile(`--[^\n]*`)
	migrationCreateTable = regexp.MustCompile(`(?is)\bCREATE\s+(?:UNLOGGED\s+)?TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?(?:(public|erp|kernel|commerce|supply|finance|people|crm_ops|analytics|automation|ml)\.)?"?([a-z_][a-z0-9_]*)"?`)
	migrationTempTable   = regexp.MustCompile(`(?is)\bCREATE\s+(?:LOCAL\s+|GLOBAL\s+)?TEMP(?:ORARY)?\s+TABLE`)
	migrationRenameTable = regexp.MustCompile(`(?is)\bALTER\s+TABLE\s+(?:IF\s+EXISTS\s+)?(?:ONLY\s+)?(?:(?:public|erp|kernel|commerce|supply|finance|people|crm_ops|analytics|automation)\.)?"?([a-z_][a-z0-9_]*)"?\s+RENAME\s+TO\s+"?([a-z_][a-z0-9_]*)"?`)
	migrationDropTable   = regexp.MustCompile(`(?is)\bDROP\s+TABLE\s+(?:IF\s+EXISTS\s+)?((?:(?:(?:public|erp|kernel|commerce|supply|finance|people|crm_ops|analytics|automation|ml)\.)?"?[a-z_][a-z0-9_]*"?\s*,\s*)*(?:(?:public|erp|kernel|commerce|supply|finance|people|crm_ops|analytics|automation|ml)\.)?"?[a-z_][a-z0-9_]*"?)`)
)

type migrationTableEvent struct {
	pos  int
	kind byte // c create, t temp create, r rename, d drop
	a, b string
}

// migratedTables replays the ERP's migrations (the baseline and every later
// ERP migration of backend/db/migrations) to the set of tables that exist once they
// have all run.
func migratedTables(t *testing.T) map[string]bool {
	t.Helper()
	tables := make(map[string]bool)
	for _, f := range schemasql.Files(t) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sql := migrationLineComment.ReplaceAllString(string(raw), "")
		var events []migrationTableEvent
		for _, m := range migrationCreateTable.FindAllStringSubmatchIndex(sql, -1) {
			schema := ""
			if m[2] >= 0 && m[3] >= 0 {
				schema = strings.ToLower(sql[m[2]:m[3]])
			}
			// External non-ERP schemas (e.g. `identity`, `platform`) are not owned by ERP suites.
			if schema == "ml" {
				continue
			}
			events = append(events, migrationTableEvent{pos: m[0], kind: 'c', a: sql[m[4]:m[5]]})
		}
		for _, m := range migrationTempTable.FindAllStringIndex(sql, -1) {
			events = append(events, migrationTableEvent{pos: m[0], kind: 't'})
		}
		for _, m := range migrationRenameTable.FindAllStringSubmatchIndex(sql, -1) {
			events = append(events, migrationTableEvent{pos: m[0], kind: 'r', a: sql[m[2]:m[3]], b: sql[m[4]:m[5]]})
		}
		for _, m := range migrationDropTable.FindAllStringSubmatchIndex(sql, -1) {
			for _, name := range strings.Split(sql[m[2]:m[3]], ",") {
				name = strings.TrimSpace(name)
				name = strings.Trim(strings.TrimPrefix(strings.TrimPrefix(name, "public."), "erp."), `"`)
				events = append(events, migrationTableEvent{pos: m[0], kind: 'd', a: name})
			}
		}
		sort.SliceStable(events, func(i, j int) bool { return events[i].pos < events[j].pos })
		skipCreate := false
		for _, e := range events {
			switch e.kind {
			case 't':
				skipCreate = true
			case 'c':
				if skipCreate {
					skipCreate = false
					continue
				}
				tables[strings.ToLower(e.a)] = true
			case 'r':
				if tables[strings.ToLower(e.a)] {
					delete(tables, strings.ToLower(e.a))
					tables[strings.ToLower(e.b)] = true
				}
			case 'd':
				delete(tables, strings.ToLower(e.a))
			}
		}
	}
	for table := range hostMadeTables(t) {
		tables[table] = true
	}
	return tables
}

// hostMadeTables are the tables a migration of the host creates in one of the
// ERP's schemas. They hold workspace rows like any other table there, so a
// module has to own them too.
func hostMadeTables(t *testing.T) map[string]bool {
	t.Helper()
	ours := make(map[string]bool)
	for _, f := range schemasql.Files(t) {
		ours[filepath.Base(f)] = true
	}
	files, err := filepath.Glob(filepath.Join(schemasql.MigrationsDir(), "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	tables := make(map[string]bool)
	for _, f := range files {
		if ours[filepath.Base(f)] {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sql := migrationLineComment.ReplaceAllString(string(raw), "")
		for _, m := range migrationCreateTable.FindAllStringSubmatch(sql, -1) {
			if schema := strings.ToLower(m[1]); schema != "public" && slices.Contains(suites.Schemas(), schema) {
				tables[strings.ToLower(m[2])] = true
			}
		}
	}
	return tables
}

// Every table the migrations leave behind has exactly one owning suite, so the
// suite schema layout and the cross-suite gates cover the whole database.
func TestTableOwnership_EveryMigratedTableHasOneOwningSuite(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	owners, err := ownership.Build(pluginkit.All())
	if err != nil {
		t.Fatal(err)
	}
	tables := migratedTables(t)
	if len(tables) < 200 {
		t.Fatalf("parsed only %d tables from the migrations; the parser is broken", len(tables))
	}
	var unowned []string
	for table := range tables {
		if _, ok := owners[table]; ok || suites.IsPinnedPublicTable(table) {
			continue
		}
		unowned = append(unowned, table)
	}
	sort.Strings(unowned)
	if len(unowned) > 0 {
		t.Fatalf("tables without an owning suite (%d): declare them as a manifest entity or add them to suites.tableOwners:\n%s",
			len(unowned), strings.Join(unowned, "\n"))
	}
	var stale []string
	for table := range suites.UnlistedTables() {
		if !tables[table] {
			stale = append(stale, table)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Fatalf("suites.tableOwners lists tables no migration creates (%d):\n%s", len(stale), strings.Join(stale, "\n"))
	}
}
