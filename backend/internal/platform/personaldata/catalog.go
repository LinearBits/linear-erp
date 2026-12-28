// Package personaldata answers privacy requests: it writes a copy of what a
// company keeps about one customer or employee, and erases it by replacing the
// personal fields. What each table holds is declared by the module that owns it
// (pluginkit.PersonalTable), so this package names no module's tables.
package personaldata

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

// Kinds are the kinds of people a request can be about.
var Kinds = []pluginkit.PersonKind{pluginkit.PersonCustomer, pluginkit.PersonEmployee}

type column struct {
	Name     string
	Type     string
	Required bool
	Default  string
}

// personalTable is a declaration with the columns the database has for it.
type personalTable struct {
	pluginkit.PersonalTable
	Module  string
	columns []column
}

func (t personalTable) column(name string) (column, bool) {
	for _, c := range t.columns {
		if c.Name == name {
			return c, true
		}
	}
	return column{}, false
}

func (t personalTable) quoted() string { return pgx.Identifier{t.Table}.Sanitize() }

func (t personalTable) hasCompanyID() bool {
	_, ok := t.column("company_id")
	return ok
}

func (t personalTable) companyClause() string {
	if t.hasCompanyID() {
		return " AND t.company_id = $4"
	}
	return ""
}

// declared lists what every module declares about a kind of person: sign-in
// accounts first, since other tables are matched by them.
func declared(kind pluginkit.PersonKind) []personalTable {
	var out []personalTable
	for _, manifest := range pluginkit.All() {
		for _, p := range manifest.PersonalData {
			if p.Of == kind {
				out = append(out, personalTable{PersonalTable: p, Module: manifest.ID})
			}
		}
	}
	rank := func(t personalTable) int {
		switch {
		case t.Person:
			return 0
		case t.Account:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(out, func(a, b personalTable) int { return rank(a) - rank(b) })
	return out
}

// tables reads the columns of every declared table.
func tables(ctx context.Context, q dbpkg.DBTX, kind pluginkit.PersonKind) ([]personalTable, error) {
	list := declared(kind)
	names := make([]string, 0, len(list))
	for _, t := range list {
		names = append(names, t.Table)
	}
	rows, err := q.Query(ctx, `
		SELECT n.name, a.attname, format_type(a.atttypid, NULL), a.attnotnull, COALESCE(pg_get_expr(d.adbin, d.adrelid), '')
		  FROM unnest($1::text[]) AS n(name)
		  JOIN pg_attribute a ON a.attrelid = to_regclass(quote_ident(n.name)) AND a.attnum > 0 AND NOT a.attisdropped
		   AND a.attgenerated = ''
		  LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		 ORDER BY n.name, a.attnum`, slices.Compact(slices.Sorted(slices.Values(names))))
	if err != nil {
		return nil, fmt.Errorf("read the tables with personal data: %w", err)
	}
	defer rows.Close()
	found := map[string][]column{}
	for rows.Next() {
		var name string
		var c column
		if err := rows.Scan(&name, &c.Name, &c.Type, &c.Required, &c.Default); err != nil {
			return nil, err
		}
		found[name] = append(found[name], c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range list {
		list[i].columns = found[list[i].Table]
		if len(list[i].columns) == 0 {
			return nil, fmt.Errorf("personal data: table %s of module %s does not exist", list[i].Table, list[i].Module)
		}
	}
	for i := range list {
		switch {
		case list[i].OfRecords:
			list[i].Where = onRecords(list, func(personalTable) string { return "true" })
		case list[i].Record != "":
			where, err := onRecord(list, list[i])
			if err != nil {
				return nil, err
			}
			list[i].Where = where
		}
	}
	return list, nil
}

// sameEntity is a record type without the case and underscores its spellings
// differ in.
func sameEntity(name string) string { return strings.ToLower(strings.ReplaceAll(name, "_", "")) }

// onRecord is the condition that finds the rows hanging on the person's records
// of one kind.
func onRecord(list []personalTable, on personalTable) (string, error) {
	entities := workspacedata.EntityNames()
	for _, t := range list {
		if sameEntity(entities[t.Table]) == sameEntity(on.Record) && !t.OnlyNamed && !t.OfRecords {
			return pgkit.FormatSQL(`t.%s IN (SELECT t.id::text FROM %s t WHERE t.tenant_id = $1%s AND (%s))`,
				pgkit.LiteralSQL(pgx.Identifier{on.RecordColumn}.Sanitize()), pgkit.LiteralSQL(t.quoted()), pgkit.LiteralSQL(t.companyClause()), pgkit.LiteralSQL(t.Match())).SQL(), nil
		}
	}
	return "", fmt.Errorf("personal data: %s hangs on %s, which nobody declares", on.Table, on.Record)
}

// onRecords is the condition that finds the rows of an OfRecords table that
// hang on the person's records. of narrows the records of each table; blank
// leaves the table out.
func onRecords(list []personalTable, of func(t personalTable) string) string {
	entities := workspacedata.EntityNames()
	conditions := []string{"false"}
	for _, t := range list {
		entity, narrowed := entities[t.Table], ""
		if entity == "" || t.OfRecords || t.OnlyNamed || t.Work {
			continue
		}
		if narrowed = of(t); narrowed == "" {
			continue
		}
		conditions = append(conditions, pgkit.FormatSQL(
			`(lower(replace(t.entity_type, '_', '')) = '%s' AND t.entity_id IN (SELECT t.id::text FROM %s t WHERE t.tenant_id = $1%s AND (%s) AND (%s)))`,
			pgkit.LiteralSQL(sameEntity(entity)), pgkit.LiteralSQL(t.quoted()), pgkit.LiteralSQL(t.companyClause()), pgkit.LiteralSQL(t.Match()), pgkit.LiteralSQL(narrowed)).SQL())
	}
	return strings.Join(conditions, " OR ")
}

// notOnDocuments leaves out what hangs on a document whose name stays for now.
func notOnDocuments(t personalTable) string {
	if t.Document != "" {
		return ""
	}
	return "true"
}

// onDocumentsUntil finds what hangs on the documents of that day and before.
func onDocumentsUntil(day time.Time) func(personalTable) string {
	return func(t personalTable) string {
		if t.Document == "" {
			return ""
		}
		return t.documentDay() + " <= DATE '" + day.Format(time.DateOnly) + "'"
	}
}

// personTable is the table whose row is the person.
func personTable(list []personalTable) (personalTable, error) {
	for _, t := range list {
		if t.Person {
			return t, nil
		}
	}
	return personalTable{}, fmt.Errorf("no module keeps this kind of person")
}

// from is the FROM and WHERE that finds the person's rows, with the parameters
// workspace, person, accounts and company.
func (t personalTable) from() string {
	return fmt.Sprintf(`FROM %s t WHERE t.tenant_id = $1 AND $2::text IS NOT NULL AND $3::text[] IS NOT NULL AND $4::text IS NOT NULL%s AND (%s)`,
		t.quoted(), t.companyClause(), t.Match())
}

// documentDay is the date a document's name is kept from.
func (t personalTable) documentDay() string {
	return "COALESCE(t." + pgx.Identifier{t.Document}.Sanitize() + ", t.created_at)::date"
}

// change is what takes the personal data out of a row: the assignments, and the
// conditions of which one holds while there is something left to take out. Its
// parameters are numbered after the first base ones of the statement around it.
type change struct {
	sets []string
	left []string
	base int
	args []any
	// fields are the names under which the data also stands in copies of the row.
	fields []string
}

func (c *change) arg(value any) string {
	c.args = append(c.args, value)
	return fmt.Sprintf("$%d", c.base+len(c.args))
}

func (c *change) set(name, value string) {
	quoted := pgx.Identifier{name}.Sanitize()
	c.sets = append(c.sets, quoted+" = "+value)
	c.left = append(c.left, "t."+quoted+" IS DISTINCT FROM "+value)
	c.fields = append(c.fields, name)
}

// contactFields and nameFields are what personal data is called inside
// raw_payload, where a record keeps what a client sent.
var (
	contactFields = []string{
		"customer_email", "customer_phone", "email", "phone", "mobile", "whatsapp", "personal_email",
		"invitee_email", "invitee_phone", "invitee_notes",
	}
	nameFields = map[pluginkit.PersonKind][]string{
		pluginkit.PersonCustomer: {
			"customer", "customer_name", "customer_address", "full_name", "first_name", "last_name", "invitee_name",
			"address", "billing_address", "shipping_address", "tax_id",
		},
		pluginkit.PersonEmployee: {"cashier_name", "employee_name", "user_name", "full_name", "first_name", "last_name"},
	}
)

// newChange builds the change of a table: everything, or with names false what
// goes at once from a document whose name stays for now.
func (t personalTable) newChange(names bool, replacement string, base int) (*change, error) {
	c := &change{base: base}
	clearing := slices.Concat(t.Clear, t.Files)
	if names {
		clearing = append(clearing, t.ClearWithName...)
		for _, name := range t.Names {
			col, ok := t.column(name)
			if !ok {
				return nil, fmt.Errorf("personal data: %s has no column %s", t.Table, name)
			}
			quoted := "t." + pgx.Identifier{name}.Sanitize()
			c.set(name, "CASE WHEN "+quoted+" <> '' THEN "+c.arg(replacement)+"::"+col.Type+" ELSE "+quoted+" END")
		}
	}
	for _, name := range clearing {
		col, ok := t.column(name)
		if !ok {
			return nil, fmt.Errorf("personal data: %s has no column %s", t.Table, name)
		}
		empty, err := col.empty()
		if err != nil {
			return nil, fmt.Errorf("personal data: %s.%s: %w", t.Table, name, err)
		}
		c.set(name, empty)
	}
	for _, name := range sortedKeys(t.Set) {
		if _, ok := t.column(name); !ok {
			return nil, fmt.Errorf("personal data: %s has no column %s", t.Table, name)
		}
		c.set(name, t.Set[name])
	}
	c.fields = append(c.fields, contactFields...)
	if names {
		c.fields = append(c.fields, nameFields[t.Of]...)
	}
	if _, ok := t.column("raw_payload"); ok && !slices.Contains(t.Clear, "raw_payload") {
		fields := c.fields
		c.set("raw_payload", "redact_json_fields(t.raw_payload, "+c.arg(fields)+"::text[])")
		c.fields = fields
	}
	return c, nil
}

// empty is what a cleared column holds: nothing where it may, else the plainest
// value of its type.
func (c column) empty() (string, error) {
	if !c.Required {
		return "NULL", nil
	}
	switch {
	case strings.HasSuffix(c.Type, "[]"):
		return "'{}'::" + c.Type, nil
	case c.Type == "text" || c.Type == "character varying":
		return "''::" + c.Type, nil
	case c.Type == "jsonb" && c.Default != "":
		return c.Default, nil
	case c.Type == "jsonb":
		return "'{}'::jsonb", nil
	case c.Type == "boolean":
		return "false", nil
	}
	return "", fmt.Errorf("a required %s cannot be emptied", c.Type)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
