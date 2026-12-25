package quality

import (
	"regexp"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil/schemasql"
)

// criticalUnindexedFKs lists FK columns that must have a supporting index in
// schema/migration SQL. The gate warns (does not fail) so new gaps are visible
// in CI without blocking unrelated work.
var criticalUnindexedFKs = []struct {
	table  string
	column string
}{
	{table: "cash_movements", column: "session_id"},
	{table: "employees", column: "user_id"},
}

func TestFKIndexGate_CriticalForeignKeysIndexed(t *testing.T) {
	sql := schemasql.SQL(t)

	for _, fk := range criticalUnindexedFKs {
		if indexExistsForColumn(sql, fk.table, fk.column) {
			continue
		}
		t.Errorf(
			"WARN: missing index for FK %s.%s — add CREATE INDEX in schema or migration",
			fk.table, fk.column,
		)
	}
}

func indexExistsForColumn(sql, table, column string) bool {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?is)CREATE\s+(?:UNIQUE\s+)?INDEX\s+(?:IF\s+NOT\s+EXISTS\s+)?\S+\s+ON\s+(?:ONLY\s+)?(?:(?:public|erp|kernel|commerce|supply|finance|people|crm_ops|analytics|automation)\.)?` + regexp.QuoteMeta(table) + `\s*(?:USING\s+\w+\s*)?\([^)]*\b` + regexp.QuoteMeta(column) + `\b`),
	}
	for _, re := range patterns {
		if re.MatchString(sql) {
			return true
		}
	}
	return false
}
