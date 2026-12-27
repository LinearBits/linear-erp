// Package recordfields says what a record type is made of: the columns of its
// table, what each one holds, and which record an id field points at. A
// company's own rules on records, the screens that build them and the check
// before one goes live all read it, so they agree on every name.
package recordfields

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/singleflight"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

// Kind is what a field holds.
type Kind string

const (
	Text     Kind = "text"
	Number   Kind = "number"
	YesNo    Kind = "yes_no"
	Date     Kind = "date"
	DateTime Kind = "datetime"
	// Data is a document or a list kept in one column.
	Data Kind = "data"
	// Record is the id of another record (Field.Record).
	Record Kind = "record"
)

// Field is one field of a record type.
type Field struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Kind  Kind   `json:"kind"`
	// Record is the type of the record an id field points at.
	Record string `json:"record,omitempty"`
	// Options are the values a field takes when the record type names them.
	Options []string `json:"options,omitempty"`
}

// Connection is the name the record an id field points at goes by: "customer"
// for customer_id. It is "" for any other field.
func (f Field) Connection() string {
	if f.Record == "" {
		return ""
	}
	return strings.TrimSuffix(f.Name, "_id")
}

// Find is the field of that name, or false.
func Find(fields []Field, name string) (Field, bool) {
	i := slices.IndexFunc(fields, func(f Field) bool { return f.Name == name })
	if i < 0 {
		return Field{}, false
	}
	return fields[i], true
}

// Querier is the part of a pool the reader needs.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// rememberFor is how long the fields of a record type are kept. Columns change
// only with a migration, which restarts the server.
const rememberFor = time.Hour

// Reader reads the fields of record types and remembers them, one entry for
// each type.
type Reader struct {
	db     Querier
	flight singleflight.Group

	mu    sync.RWMutex
	known map[string]remembered
}

type remembered struct {
	fields []Field
	until  time.Time
}

// NewReader returns a reader on db.
func NewReader(db Querier) *Reader {
	return &Reader{db: db, known: map[string]remembered{}}
}

func (r *Reader) recall(name string) ([]Field, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	kept, ok := r.known[name]
	return kept.fields, ok && time.Now().Before(kept.until)
}

func (r *Reader) remember(name string, fields []Field) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.known[name] = remembered{fields: fields, until: time.Now().Add(rememberFor)}
}

// Fields lists the fields of a record type in the order of its table. It is
// empty for a name that is no record type.
func (r *Reader) Fields(ctx context.Context, entity string) ([]Field, error) {
	def, ok := entityregistry.Get(entity)
	if r == nil || !ok || def.TableName == "" {
		return nil, nil
	}
	if fields, hit := r.recall(def.Name); hit {
		return fields, nil
	}
	look := func() ([]Field, error) {
		fields, err := r.read(ctx, def)
		if err == nil && len(fields) > 0 {
			r.remember(def.Name, fields)
		}
		return fields, err
	}
	// A transaction holds a connection already: it reads with that one, and
	// waits for nobody who may be waiting for a connection.
	if db.TxFromContext(ctx) != nil {
		return look()
	}
	own := false
	read, err, _ := r.flight.Do(def.Name, func() (any, error) {
		own = true
		return look()
	})
	if err != nil && !own {
		// The request this one waited for failed, which may be its own affair:
		// its caller went away.
		return look()
	}
	fields, _ := read.([]Field)
	return fields, err
}

const selectColumns = `
SELECT a.attname::text, format_type(a.atttypid, NULL), COALESCE(array_agg(DISTINCT parent.relname::text) FILTER (WHERE parent.relname IS NOT NULL), '{}')
  FROM pg_attribute a
  LEFT JOIN pg_constraint k ON k.contype = 'f' AND k.conrelid = a.attrelid AND a.attnum = ANY (k.conkey)
  LEFT JOIN LATERAL (
       SELECT p.relname
         FROM unnest(k.conkey, k.confkey) AS c(child_col, parent_col)
         JOIN pg_attribute pa ON pa.attrelid = k.confrelid AND pa.attnum = c.parent_col AND pa.attname = 'id'
         JOIN pg_class p ON p.oid = k.confrelid
        WHERE c.child_col = a.attnum) parent ON true
 WHERE a.attrelid = to_regclass($1) AND a.attnum > 0 AND NOT a.attisdropped
 GROUP BY a.attnum, a.attname, a.atttypid
 ORDER BY a.attnum`

func (r *Reader) read(ctx context.Context, def entityregistry.EntityDefinition) ([]Field, error) {
	q := r.db
	if tx := db.TxFromContext(ctx); tx != nil {
		q = tx
	}
	rows, err := q.Query(ctx, selectColumns, def.QualifiedTableName())
	if err != nil {
		return nil, fmt.Errorf("record fields of %s: %w", def.CanonicalName, err)
	}
	defer rows.Close()
	out := []Field{}
	for rows.Next() {
		var name, typed string
		var parents []string
		if err := rows.Scan(&name, &typed, &parents); err != nil {
			return nil, fmt.Errorf("record fields of %s: %w", def.CanonicalName, err)
		}
		if field, ok := fieldOf(def, name, typed, parents); ok {
			out = append(out, field)
		}
	}
	return out, rows.Err()
}

// hidden are the columns that are no field of the record to anybody.
var hidden = map[string]bool{"tenant_id": true, "company_id": true, "search_vector": true, "deleted_at": true}

// unfilled are the columns of a record type that nothing in the ERP fills. A
// rule or a workflow that read one would take the empty value for a fact.
var unfilled = map[string][]string{
	"customer": {"total_orders", "total_purchases", "average_order_value", "first_purchase_date", "last_purchase_date"},
	"employee": {"work_schedule"},
	"timelog":  {"minutes", "logged_at", "user_name"},
}

func fieldOf(def entityregistry.EntityDefinition, name, typed string, parents []string) (Field, bool) {
	kind, ok := kindOf(typed)
	if !ok || hidden[name] || slices.Contains(unfilled[def.Name], name) || entitypolicy.IsSecretField(name) {
		return Field{}, false
	}
	field := Field{Name: name, Label: Label(name), Kind: kind}
	if name == "status" {
		field.Options = slices.Clone(def.AllowedStatuses)
	}
	if kind == Text && strings.HasSuffix(name, "_id") {
		if record := pointsAt(name, parents); record != "" {
			field.Kind, field.Record = Record, record
			field.Label = Label(field.Connection())
		}
	}
	return field, true
}

func kindOf(typed string) (Kind, bool) {
	switch {
	case typed == "bytea", typed == "tsvector":
		return "", false
	case typed == "boolean":
		return YesNo, true
	case typed == "date":
		return Date, true
	case strings.HasPrefix(typed, "timestamp"):
		return DateTime, true
	case typed == "json", typed == "jsonb", strings.HasSuffix(typed, "[]"):
		return Data, true
	case slices.Contains([]string{"smallint", "integer", "bigint", "numeric", "real", "double precision"}, typed):
		return Number, true
	}
	return Text, true
}

// aliases are the id fields whose name is not the name of the record type.
var aliases = map[string]string{"supplier": "Vendor", "variant": "ProductVariant", "bill": "Invoice"}

// ConnectedRecord is the record type an id field names by its own name alone,
// as Spelled has it: "Customer" for customer_id and for billed_customer_id. It
// serves the fields no foreign key describes, a function's payload among them.
func ConnectedRecord(name string) string {
	stem, ok := strings.CutSuffix(name, "_id")
	for ok && stem != "" {
		if alias := aliases[stem]; alias != "" {
			return alias
		}
		if def, found := entityregistry.Get(stem); found && !def.Internal {
			return Spelled(def.Name)
		}
		_, stem, ok = strings.Cut(stem, "_")
	}
	return ""
}

func pointsAt(name string, parents []string) string {
	named := ConnectedRecord(name)
	if len(parents) == 0 {
		return named
	}
	var candidates []string
	for _, def := range entityregistry.GetAPIEntities() {
		if slices.Contains(parents, def.TableName) {
			record := Spelled(def.Name)
			if record == named {
				return named
			}
			candidates = append(candidates, record)
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	slices.SortFunc(candidates, func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
	return candidates[0]
}

// Label is a field name as people read it: "Credit limit" for credit_limit.
func Label(name string) string {
	if label := Phrase(name); label != "" {
		return label
	}
	return name
}
