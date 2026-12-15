package apperr

import (
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgconn"
)

// uniqueIndexColumns maps a unique index (or unique constraint) name to the
// key columns it covers, in order. The server loads it from the catalog at
// boot (SetUniqueIndexColumns) so a duplicate can name the field it clashed
// on; row-level security keeps PostgreSQL from saying so itself (the error's
// Detail is empty for an RLS table).
var uniqueIndexColumns atomic.Pointer[map[string][]string]

// SetUniqueIndexColumns installs the index name → key columns map. Each
// column is the catalog's text for that key: a column name or an expression
// such as lower((name)::text).
func SetUniqueIndexColumns(m map[string][]string) {
	uniqueIndexColumns.Store(&m)
}

// UniqueIndexColumnsQuery lists every unique, non-primary index of the schemas
// on the search path (public and the suite schemas) with the text of each key
// column, for SetUniqueIndexColumns.
const UniqueIndexColumnsQuery = `
SELECT ic.relname, array_agg(pg_get_indexdef(x.indexrelid, k.ord::int, true) ORDER BY k.ord)
FROM pg_index x
JOIN pg_class ic ON ic.oid = x.indexrelid
JOIN pg_namespace n ON n.oid = ic.relnamespace AND n.nspname = ANY (current_schemas(false))
CROSS JOIN LATERAL generate_series(1, x.indnkeyatts) AS k(ord)
WHERE x.indisunique AND NOT x.indisprimary
GROUP BY ic.relname`

// scopeColumns never identify what the person typed: every row of a company
// shares them.
var scopeColumns = map[string]bool{
	"tenant_id": true, "company_id": true, "deleted_at": true, "archived": true,
	"is_active": true, "is_deleted": true, "status": true,
}

var sqlWords = map[string]bool{
	"lower": true, "upper": true, "btrim": true, "trim": true, "coalesce": true, "text": true,
	"varchar": true, "character": true, "varying": true, "citext": true, "uuid": true, "null": true,
	"date": true, "timestamp": true, "with": true, "time": true, "zone": true, "bpchar": true,
	"nullif": true, "public": true,
}

var identRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
var keyDetailRe = regexp.MustCompile(`^Key \((.*?)\)=\(`)

// uniqueViolationField names the column a duplicate clashed on: the driver's
// Detail when PostgreSQL gave one, else the index's key columns. Scope columns
// (tenant, company) and SQL functions are skipped; with several candidates
// the last one that is not a reference (…_id) wins, since unique keys list the
// grouping columns first ("event_id, code").
func uniqueViolationField(pgErr *pgconn.PgError) string {
	var keys []string
	if m := keyDetailRe.FindStringSubmatch(pgErr.Detail); m != nil {
		keys = []string{m[1]}
	} else if p := uniqueIndexColumns.Load(); p != nil {
		keys = (*p)[pgErr.ConstraintName]
	}
	var candidates []string
	for _, key := range keys {
		for _, ident := range identRe.FindAllString(key, -1) {
			ident = strings.ToLower(ident)
			if sqlWords[ident] || scopeColumns[ident] {
				continue
			}
			candidates = append(candidates, ident)
		}
	}
	for i := len(candidates) - 1; i >= 0; i-- {
		if !strings.HasSuffix(candidates[i], "_id") {
			return candidates[i]
		}
	}
	if len(candidates) > 0 {
		return candidates[len(candidates)-1]
	}
	return ""
}

// entityNouns names tables whose singular is not the word people use.
var entityNouns = map[string]string{
	"vendors":           "supplier",
	"users":             "user",
	"people":            "person",
	"chart_of_accounts": "account",
}

// fieldWords spells column names the way a form label does.
var fieldWords = map[string]string{
	"sku": "SKU", "upc": "UPC", "iban": "IBAN", "vat": "VAT", "id": "ID", "url": "URL",
	"phone": "phone number", "email": "email", "slug": "slug",
}

func tableNoun(table string) string {
	table = strings.ToLower(strings.TrimSpace(table))
	if table == "" {
		return ""
	}
	if n, ok := entityNouns[table]; ok {
		return n
	}
	words := strings.Split(table, "_")
	last := words[len(words)-1]
	switch {
	case strings.HasSuffix(last, "ies"):
		last = strings.TrimSuffix(last, "ies") + "y"
	case strings.HasSuffix(last, "sses"), strings.HasSuffix(last, "xes"),
		strings.HasSuffix(last, "ches"), strings.HasSuffix(last, "shes"):
		last = strings.TrimSuffix(last, "es")
	case strings.HasSuffix(last, "ss"), strings.HasSuffix(last, "us"):
	case strings.HasSuffix(last, "s"):
		last = strings.TrimSuffix(last, "s")
	}
	words[len(words)-1] = last
	return strings.Join(words, " ")
}

func fieldLabel(column string) string {
	if w, ok := fieldWords[column]; ok {
		return w
	}
	words := strings.Split(column, "_")
	for i, w := range words {
		if up, ok := fieldWords[w]; ok && up != w && strings.ToUpper(up) == up {
			words[i] = up
		}
	}
	return strings.Join(words, " ")
}

func withArticle(noun string) string {
	if noun == "" {
		return noun
	}
	switch noun[0] {
	case 'a', 'e', 'i', 'o', 'u':
		return "an " + noun
	}
	return "a " + noun
}

// uniqueViolation returns the plain sentence for a duplicate and the field it
// is about (empty when unknown): the mapped message for a known constraint,
// else "a <record> with this <field> already exists".
func uniqueViolation(pgErr *pgconn.PgError) (string, string) {
	field := uniqueViolationField(pgErr)
	if msg, ok := constraintMessages[pgErr.ConstraintName]; ok {
		return msg, field
	}
	noun := tableNoun(pgErr.TableName)
	switch {
	case noun != "" && field != "":
		return withArticle(noun) + " with this " + fieldLabel(field) + " already exists", field
	case noun != "":
		return "this " + noun + " already exists", field
	case field != "":
		return "a record with this " + fieldLabel(field) + " already exists", field
	}
	return "this record already exists", field
}
