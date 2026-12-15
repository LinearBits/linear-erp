// Package refguard enforces, in the entity API, the cross-suite foreign keys
// the database no longer does once ERP_DECOUPLE_SUITE_FKS has dropped them
// (internal/platform/suiteschema archives each in public.suite_fk_archive): a
// write may not point at a record that does not exist, and a hard delete may
// not remove a record still referenced (or clears/cascades the reference as
// the archived key said). Errors read exactly like the database's own
// foreign-key violation (errors_core.go, SQLSTATE 23503).
package refguard

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Querier is the subset of a pool or transaction the guard needs.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Ref is one decoupled foreign key.
type Ref struct {
	Table      string
	Constraint string
	Columns    []string
	RefTable   string
	RefColumns []string
	// OnDelete is NO ACTION, RESTRICT, CASCADE, SET NULL or SET DEFAULT.
	OnDelete string
	// SetColumns are the columns ON DELETE SET NULL (col, ...) or SET DEFAULT
	// (col, ...) clears; empty means every one of Columns.
	SetColumns []string
}

var (
	definitionPattern = regexp.MustCompile(`(?i)^FOREIGN KEY \(([^)]+)\) REFERENCES ([a-z_][a-z0-9_.]*)\(([^)]+)\)(.*)$`)
	onDeletePattern   = regexp.MustCompile(`(?i)\bON DELETE (NO ACTION|RESTRICT|CASCADE|SET NULL|SET DEFAULT)\b(?:\s*\(([^)]+)\))?`)
	identPattern      = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
)

// Parse reads a pg_get_constraintdef foreign-key definition.
func Parse(table, constraint, definition string) (Ref, error) {
	m := definitionPattern.FindStringSubmatch(strings.TrimSpace(definition))
	if m == nil {
		return Ref{}, fmt.Errorf("refguard: %s.%s: not a foreign key definition: %q", table, constraint, definition)
	}
	refTable := m[2]
	if _, bare, ok := strings.Cut(refTable, "."); ok {
		refTable = bare
	}
	ref := Ref{
		Table:      table,
		Constraint: constraint,
		Columns:    splitColumns(m[1]),
		RefTable:   refTable,
		RefColumns: splitColumns(m[3]),
		OnDelete:   "NO ACTION",
	}
	if d := onDeletePattern.FindStringSubmatch(m[4]); d != nil {
		ref.OnDelete = strings.ToUpper(d[1])
		ref.SetColumns = splitColumns(d[2])
	}
	if len(ref.Columns) == 0 || len(ref.Columns) != len(ref.RefColumns) {
		return Ref{}, fmt.Errorf("refguard: %s.%s: column lists do not match: %q", table, constraint, definition)
	}
	for _, c := range ref.SetColumns {
		if !slices.Contains(ref.Columns, c) {
			return Ref{}, fmt.Errorf("refguard: %s.%s: ON DELETE clears %q, not a key column: %q", table, constraint, c, definition)
		}
	}
	for _, c := range append(append([]string{ref.Table, ref.RefTable}, ref.Columns...), ref.RefColumns...) {
		if !identPattern.MatchString(c) {
			return Ref{}, fmt.Errorf("refguard: %s.%s: unexpected identifier %q", table, constraint, c)
		}
	}
	return ref, nil
}

func splitColumns(list string) []string {
	var out []string
	for _, c := range strings.Split(list, ",") {
		if c = strings.Trim(strings.TrimSpace(c), `"`); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// Index holds the decoupled keys by referencing and referenced table.
type Index struct {
	byTable    map[string][]Ref
	byRefTable map[string][]Ref
}

// NewIndex indexes refs.
func NewIndex(refs []Ref) *Index {
	ix := &Index{byTable: map[string][]Ref{}, byRefTable: map[string][]Ref{}}
	for _, r := range refs {
		ix.byTable[r.Table] = append(ix.byTable[r.Table], r)
		ix.byRefTable[r.RefTable] = append(ix.byRefTable[r.RefTable], r)
	}
	return ix
}

// Len is the number of decoupled keys.
func (ix *Index) Len() int {
	if ix == nil {
		return 0
	}
	n := 0
	for _, refs := range ix.byTable {
		n += len(refs)
	}
	return n
}

// Load reads public.suite_fk_archive; a database without it has no
// decoupled keys.
func Load(ctx context.Context, q Querier) (*Index, error) {
	var present bool
	if err := q.QueryRow(ctx, `SELECT to_regclass('public.suite_fk_archive') IS NOT NULL`).Scan(&present); err != nil {
		return nil, fmt.Errorf("refguard: check archive: %w", err)
	}
	if !present {
		return NewIndex(nil), nil
	}
	rows, err := q.Query(ctx, `SELECT table_name, constraint_name, definition FROM public.suite_fk_archive ORDER BY 1, 2`)
	if err != nil {
		return nil, fmt.Errorf("refguard: read archive: %w", err)
	}
	defer rows.Close()
	var refs []Ref
	for rows.Next() {
		var table, constraint, definition string
		if err := rows.Scan(&table, &constraint, &definition); err != nil {
			return nil, err
		}
		ref, err := Parse(table, constraint, definition)
		if err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return NewIndex(refs), nil
}

// Guard caches the index, loaded from the pool Bind gave it, and reloads it
// after TTL so a reconcile on another replica reaches this process without a
// restart. An unbound guard enforces nothing (unit tests with a mocked
// database never see its queries).
type Guard struct {
	TTL      time.Duration
	mu       sync.Mutex
	source   Querier
	index    *Index
	loadedAt time.Time
	// loading: one caller is reloading; the others keep using the stale index
	// meanwhile, so no write waits on the reload.
	loading bool
}

// reloadTimeout bounds one index reload, apart from the request that ran it.
const reloadTimeout = 10 * time.Second

// Bind sets the pool the index is read from; the host calls it at boot.
func (g *Guard) Bind(source Querier) {
	g.mu.Lock()
	g.source, g.index = source, nil
	g.mu.Unlock()
}

var defaultGuard = &Guard{TTL: time.Minute}

// Default is the process-wide guard the entity repository uses.
func Default() *Guard { return defaultGuard }

func (g *Guard) current(ctx context.Context) (*Index, error) {
	// The lock is never held across the reload's query: a write holding a pool
	// connection would otherwise wait on it while the reload waits for a
	// connection.
	g.mu.Lock()
	source, ix := g.source, g.index
	if source == nil {
		g.mu.Unlock()
		return nil, nil
	}
	if ix != nil && (time.Since(g.loadedAt) < g.TTL || g.loading) {
		g.mu.Unlock()
		return ix, nil
	}
	g.loading = true
	g.mu.Unlock()

	loadCtx := context.WithoutCancel(ctx)
	query := source
	if tx := db.TxFromContext(ctx); tx != nil {
		// Catalog reads can use the caller's transaction when writes already
		// hold the pool's connections, including at the first company setup.
		query, loadCtx = tx, ctx
	}
	loadCtx, cancel := context.WithTimeout(loadCtx, reloadTimeout)
	defer cancel()
	next, err := Load(loadCtx, query)

	g.mu.Lock()
	defer g.mu.Unlock()
	g.loading = false
	if err != nil {
		if ix != nil {
			return ix, nil // keep enforcing the keys known so far
		}
		return nil, err
	}
	if g.source == source {
		g.index, g.loadedAt = next, time.Now()
	}
	return next, nil
}

// Guards reports whether table has decoupled foreign keys to enforce.
func (g *Guard) Guards(ctx context.Context, table string) (bool, error) {
	ix, err := g.current(ctx)
	if err != nil || ix == nil {
		return false, err
	}
	return len(ix.byTable[bare(table)]) > 0, nil
}

// GuardsDeletes reports whether decoupled foreign keys reference table, so a
// hard delete of one of its rows must go through BeforeHardDelete.
func (g *Guard) GuardsDeletes(ctx context.Context, table string) (bool, error) {
	ix, err := g.current(ctx)
	if err != nil || ix == nil {
		return false, err
	}
	return len(ix.byRefTable[bare(table)]) > 0, nil
}

// CheckWrite refuses a create or update of table whose values point at a
// record a decoupled key references and that does not exist. Only keys whose
// every column is in values with a non-null value are checked, as the
// database does.
func (g *Guard) CheckWrite(ctx context.Context, q Querier, table string, values map[string]any) error {
	ix, err := g.current(ctx)
	if err != nil || ix.Len() == 0 {
		return err
	}
	for _, ref := range ix.byTable[bare(table)] {
		args := make([]any, 0, len(ref.Columns))
		for _, c := range ref.Columns {
			v, ok := values[c]
			if !ok || v == nil {
				args = nil
				break
			}
			args = append(args, v)
		}
		if args == nil {
			continue
		}
		var exists bool
		// FOR KEY SHARE holds the referenced row until the write commits, as
		// the foreign key would: a concurrent hard delete waits for it.
		sql := fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %s WHERE %s FOR KEY SHARE)", pgx.Identifier{ref.RefTable}.Sanitize(), matchClause(ref.RefColumns, 1))
		if err := q.QueryRow(ctx, sql, args...).Scan(&exists); err != nil {
			return fmt.Errorf("refguard: check %s.%s: %w", ref.Table, ref.Constraint, err)
		}
		if !exists {
			return apperr.Conflict("a referenced record does not exist")
		}
	}
	return nil
}

// ReferencedColumns lists the columns of table that decoupled keys
// reference: an update changing one must pass CheckKeyUpdate.
func (g *Guard) ReferencedColumns(ctx context.Context, table string) ([]string, error) {
	ix, err := g.current(ctx)
	if err != nil || ix == nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, ref := range ix.byRefTable[bare(table)] {
		for _, c := range ref.RefColumns {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// CheckKeyUpdate is the dropped keys' ON UPDATE NO ACTION (the archived keys
// use no other update action), run after an update of a table row in the
// update's transaction: it refuses while a decoupled key still has rows
// pointing at the values the row held before (old) in referenced columns the
// update changed (updated). Rows that moved along in the same transaction no
// longer match and pass.
func (g *Guard) CheckKeyUpdate(ctx context.Context, q Querier, table string, old, updated map[string]any) error {
	ix, err := g.current(ctx)
	if err != nil || ix.Len() == 0 {
		return err
	}
	for _, ref := range ix.byRefTable[bare(table)] {
		changed := false
		args := make([]any, 0, len(ref.RefColumns))
		for _, c := range ref.RefColumns {
			was, ok := old[c]
			if !ok || was == nil {
				args = nil
				break
			}
			if fmt.Sprint(was) != fmt.Sprint(updated[c]) {
				changed = true
			}
			args = append(args, was)
		}
		if args == nil || !changed {
			continue
		}
		var used bool
		sql := fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %s WHERE %s)", pgx.Identifier{ref.Table}.Sanitize(), matchClause(ref.Columns, 1))
		if err := q.QueryRow(ctx, sql, args...).Scan(&used); err != nil {
			return fmt.Errorf("refguard: check %s.%s on update: %w", ref.Table, ref.Constraint, err)
		}
		if used {
			return apperr.Conflict("other records still point at this record as it was, so this change cannot be made")
		}
	}
	return nil
}

// BeforeHardDelete applies each decoupled key that references table to the
// row id is about to remove: refuses (NO ACTION, RESTRICT) while a row still
// references it, or clears (SET NULL, SET DEFAULT) or deletes (CASCADE) the
// referencing rows. Run it in the delete's transaction, at READ COMMITTED
// where the caller can: the checks after the row lock then read what has been
// committed, as the database's own key check does. A REPEATABLE READ
// transaction reads its earlier snapshot, so a reference committed between
// that snapshot and the lock goes unseen (the entity API's hard deletes, a
// narrow window; the retention purge uses READ COMMITTED).
func (g *Guard) BeforeHardDelete(ctx context.Context, q Querier, table, id string) error {
	ix, err := g.current(ctx)
	if err != nil || ix.Len() == 0 {
		return err
	}
	refs := ix.byRefTable[bare(table)]
	if len(refs) == 0 {
		return nil
	}
	// Lock the row first: a write that is referencing it (CheckWrite's KEY
	// SHARE lock) commits before the checks below look for its rows.
	if _, err := q.Exec(ctx, fmt.Sprintf("SELECT 1 FROM %s WHERE id = $1 FOR UPDATE", pgx.Identifier{bare(table)}.Sanitize()), id); err != nil {
		return fmt.Errorf("refguard: lock %s %s: %w", table, id, err)
	}
	for _, ref := range refs {
		values, ok, err := referencedValues(ctx, q, ref, table, id)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		child := pgx.Identifier{ref.Table}.Sanitize()
		where := matchClause(ref.Columns, 1)
		switch ref.OnDelete {
		case "CASCADE":
			_, err = q.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE %s", child, where), values...)
		case "SET NULL", "SET DEFAULT":
			value := "NULL"
			if ref.OnDelete == "SET DEFAULT" {
				value = "DEFAULT"
			}
			cleared := ref.SetColumns
			if len(cleared) == 0 {
				cleared = ref.Columns
			}
			sets := make([]string, len(cleared))
			for i, c := range cleared {
				sets[i] = pgx.Identifier{c}.Sanitize() + " = " + value
			}
			_, err = q.Exec(ctx, fmt.Sprintf("UPDATE %s SET %s WHERE %s", child, strings.Join(sets, ", "), where), values...)
		default:
			var used bool
			if err = q.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %s WHERE %s)", child, where), values...).Scan(&used); err == nil && used {
				return apperr.Conflict("this record is still in use by other records and cannot be deleted")
			}
		}
		if err != nil {
			return fmt.Errorf("refguard: %s.%s on delete: %w", ref.Table, ref.Constraint, err)
		}
	}
	return nil
}

// referencedValues reads the referenced columns of the row being deleted (the
// id itself when the key references id).
func referencedValues(ctx context.Context, q Querier, ref Ref, table, id string) ([]any, bool, error) {
	if len(ref.RefColumns) == 1 && ref.RefColumns[0] == "id" {
		return []any{id}, true, nil
	}
	cols := make([]string, len(ref.RefColumns))
	dest := make([]any, len(ref.RefColumns))
	vals := make([]any, len(ref.RefColumns))
	for i, c := range ref.RefColumns {
		cols[i] = pgx.Identifier{c}.Sanitize()
		dest[i] = &vals[i]
	}
	sql := fmt.Sprintf("SELECT %s FROM %s WHERE id = $1", strings.Join(cols, ", "), pgx.Identifier{bare(table)}.Sanitize())
	if err := q.QueryRow(ctx, sql, id).Scan(dest...); err != nil {
		if err == pgx.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("refguard: read %s %s: %w", table, id, err)
	}
	for _, v := range vals {
		if v == nil {
			return nil, false, nil
		}
	}
	return vals, true, nil
}

func matchClause(cols []string, first int) string {
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = fmt.Sprintf("%s = $%d", pgx.Identifier{c}.Sanitize(), first+i)
	}
	return strings.Join(parts, " AND ")
}

func bare(table string) string {
	if _, t, ok := strings.Cut(table, "."); ok {
		return t
	}
	return table
}
