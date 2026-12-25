// Package schemasql reads the ERP schema from the migrations (the ERP
// baseline plus every later ERP migration of the linear-pad tree) for tests
// that check code against the real tables without a database.
package schemasql

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/LinearBits/linear-bits/shared/migrate"
)

// MigrationsDir locates the canonical migration tree containing 002_erp_enterprise_schema.sql.
func MigrationsDir() string {
	if explicit := strings.TrimSpace(os.Getenv("MIGRATIONS_DIR")); explicit != "" {
		return explicit
	}
	_, file, _, _ := runtime.Caller(0)
	base := filepath.Dir(file)
	for _, rel := range []string{
		filepath.Join("..", "..", "..", "..", "db", "migrations"),
		filepath.Join("..", "..", "..", "..", "..", "linear-bits", "backend", "db", "migrations"),
		filepath.Join("..", "..", "..", "..", "..", "linear-bits", "backend", "db", "migrations"),
	} {
		candidate := filepath.Join(base, rel)
		if info, err := os.Stat(filepath.Join(candidate, migrate.ERPBaselineVersion+".sql")); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return filepath.Join(base, "..", "..", "..", "..", "..", "linear-bits", "backend", "db", "migrations")
}

// Files returns the ERP's migration files in apply order: the baseline and
// each later migration named <prefix>_erp_<name>.
func Files(t testing.TB) []string {
	t.Helper()
	versions, err := migrate.Tree(os.DirFS(MigrationsDir())).Versions()
	if err != nil {
		t.Fatalf("read migrations in %s: %v", MigrationsDir(), err)
	}
	erp := migrate.ERPVersions(versions)
	if len(erp) == 0 {
		t.Fatalf("no ERP baseline (%s.sql) in %s", migrate.ERPBaselineVersion, MigrationsDir())
	}
	files := make([]string, len(erp))
	for i, version := range erp {
		files[i] = filepath.Join(MigrationsDir(), version+".sql")
	}
	return files
}

// AfterBaseline returns the ERP migration files that follow the baseline.
func AfterBaseline(t testing.TB) []string {
	t.Helper()
	return Files(t)[1:]
}

// SQL returns the ERP's migrations concatenated in apply order.
func SQL(t testing.TB) string {
	t.Helper()
	var b strings.Builder
	for _, f := range Files(t) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	return b.String()
}

var (
	createTable = regexp.MustCompile(`(?is)CREATE TABLE (?:IF NOT EXISTS )?(?:(?:public|erp|kernel|commerce|supply|finance|people|crm_ops|analytics|automation)\.)?([a-z0-9_]+)\s*\((.*?)\n[ \t]*\);`)
	columnLine  = regexp.MustCompile(`^\s*"?([a-zA-Z_][a-zA-Z0-9_]*)"?\s+`)
	alterTable  = regexp.MustCompile(`(?is)ALTER TABLE (?:ONLY )?(?:IF EXISTS )?(?:(?:public|erp|kernel|commerce|supply|finance|people|crm_ops|analytics|automation)\.)?([a-z0-9_]+)\s+(.*?);`)
	addColumn   = regexp.MustCompile(`(?i)ADD COLUMN (?:IF NOT EXISTS )?"?([a-z0-9_]+)"?`)
	dropColumn  = regexp.MustCompile(`(?i)DROP COLUMN (?:IF EXISTS )?"?([a-z0-9_]+)"?`)
	renameCol   = regexp.MustCompile(`(?i)RENAME COLUMN "?([a-z0-9_]+)"? TO "?([a-z0-9_]+)"?`)
	dropTable   = regexp.MustCompile(`(?is)DROP TABLE (?:IF EXISTS )?(.*?)(?:CASCADE)?;`)
	statement   = regexp.MustCompile(`(?is)CREATE TABLE .*?\n[ \t]*\);|ALTER TABLE .*?;|DROP TABLE .*?;`)
)

// Columns replays the migrations' CREATE TABLE, ALTER TABLE ADD/DROP/RENAME
// COLUMN and DROP TABLE statements into table → column set.
func Columns(t testing.TB) map[string]map[string]bool {
	t.Helper()
	out := map[string]map[string]bool{}
	for _, stmt := range statement.FindAllString(stripComments(SQL(t)), -1) {
		upper := strings.ToUpper(strings.TrimSpace(stmt))
		switch {
		case strings.HasPrefix(upper, "CREATE TABLE"):
			m := createTable.FindStringSubmatch(stmt)
			if m == nil {
				continue
			}
			cols := map[string]bool{}
			for _, line := range strings.Split(m[2], "\n") {
				name := columnLine.FindStringSubmatch(line)
				if name == nil {
					continue
				}
				switch strings.ToUpper(name[1]) {
				case "CONSTRAINT", "PRIMARY", "UNIQUE", "FOREIGN", "CHECK", "EXCLUDE", "LIKE":
					continue
				}
				cols[name[1]] = true
			}
			out[m[1]] = cols
		case strings.HasPrefix(upper, "ALTER TABLE"):
			m := alterTable.FindStringSubmatch(stmt)
			if m == nil || out[m[1]] == nil {
				continue
			}
			cols := out[m[1]]
			for _, c := range addColumn.FindAllStringSubmatch(m[2], -1) {
				cols[c[1]] = true
			}
			for _, c := range dropColumn.FindAllStringSubmatch(m[2], -1) {
				delete(cols, c[1])
			}
			if r := renameCol.FindStringSubmatch(m[2]); r != nil {
				delete(cols, r[1])
				cols[r[2]] = true
			}
		case strings.HasPrefix(upper, "DROP TABLE"):
			m := dropTable.FindStringSubmatch(stmt)
			if m == nil {
				continue
			}
			for _, name := range strings.Split(m[1], ",") {
				name = strings.TrimSpace(name)
				name = strings.TrimPrefix(strings.TrimPrefix(name, "public."), "erp.")
				delete(out, name)
			}
		}
	}
	return out
}

func stripComments(sql string) string {
	lines := strings.Split(sql, "\n")
	for i, l := range lines {
		if idx := strings.Index(l, "--"); idx >= 0 {
			lines[i] = l[:idx]
		}
	}
	return strings.Join(lines, "\n")
}
