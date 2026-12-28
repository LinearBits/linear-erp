// Package customermerge moves what two customer cards hold onto one. Every
// module declares the columns of its tables that name a customer
// (pluginkit.CustomerRecords), so this package names no module's tables.
package customermerge

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Pair is the customer that is kept and the one that is joined to it.
type Pair struct{ TenantID, Keep, Joined string }

func (p Pair) args() pgx.NamedArgs {
	return pgx.NamedArgs{"tenant": p.TenantID, "keep": p.Keep, "joined": p.Joined}
}

// Records are how many records of one kind move.
type Records struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

type declaration struct {
	pluginkit.CustomerRecords
	module                 string
	hasUpdated, hasVersion bool
}

func (d declaration) quoted() string { return pgx.Identifier{d.Table}.Sanitize() }

// declared lists the customer columns of every module, in one order for every
// merge so that two of them never wait for each other.
func declared(ctx context.Context, q dbpkg.DBTX) ([]declaration, error) {
	var out []declaration
	var names []string
	for _, manifest := range pluginkit.All() {
		for _, c := range manifest.CustomerRecords {
			out = append(out, declaration{CustomerRecords: c, module: manifest.ID})
			names = append(names, c.Table)
		}
	}
	rows, err := q.Query(ctx, `
		SELECT n.name, COALESCE(bool_or(a.attname = 'updated_at'), false), COALESCE(bool_or(a.attname = 'version'), false)
		  FROM (SELECT DISTINCT unnest($1::text[]) AS name) n
		  JOIN pg_attribute a ON a.attrelid = to_regclass(quote_ident(n.name)) AND a.attnum > 0 AND NOT a.attisdropped
		 GROUP BY n.name`, names)
	if err != nil {
		return nil, fmt.Errorf("read the tables that name a customer: %w", err)
	}
	defer rows.Close()
	found := map[string][2]bool{}
	for rows.Next() {
		var name string
		var has [2]bool
		if err := rows.Scan(&name, &has[0], &has[1]); err != nil {
			return nil, err
		}
		found[name] = has
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		has, ok := found[out[i].Table]
		if !ok {
			return nil, fmt.Errorf("customer records: table %s of module %s does not exist", out[i].Table, out[i].module)
		}
		out[i].hasUpdated, out[i].hasVersion = has[0], has[1]
	}
	return out, nil
}

// Blocked returns why the two customers cannot be joined yet, or "".
func Blocked(ctx context.Context, q dbpkg.DBTX, pair Pair) (string, error) {
	for _, manifest := range pluginkit.All() {
		for _, c := range manifest.CustomerRecords {
			for _, b := range c.Blockers {
				var holds bool
				// #nosec G202 -- the condition is declared by the module that owns the table.
				if err := q.QueryRow(ctx, "SELECT COALESCE("+b.When+", false)", pair.args()).Scan(&holds); err != nil {
					return "", fmt.Errorf("check whether %s can move: %w", c.Table, err)
				}
				if holds {
					return b.Reason, nil
				}
			}
		}
	}
	return "", nil
}

// Count says how many records of each kind belong to the customer that is joined.
func Count(ctx context.Context, q dbpkg.DBTX, pair Pair) ([]Records, error) {
	list, err := declared(ctx, q)
	if err != nil {
		return nil, err
	}
	var out []Records
	for _, d := range list {
		if d.Stays != "" || d.Label == "" {
			continue
		}
		var n int64
		if err := q.QueryRow(ctx, pgkit.FormatSQL(`SELECT count(*) FROM %s t WHERE t.tenant_id = @tenant AND %s`, pgkit.LiteralSQL(d.quoted()), pgkit.LiteralSQL(d.Match())).SQL(), pair.args()).Scan(&n); err != nil {
			return nil, fmt.Errorf("count %s: %w", d.Table, err)
		}
		if n > 0 {
			out = append(out, Records{Label: d.Label, Count: n})
		}
	}
	return out, nil
}

// Any reports whether a record still names the customer that is joined.
func Any(ctx context.Context, q dbpkg.DBTX, pair Pair) (bool, error) {
	list, err := declared(ctx, q)
	if err != nil {
		return false, err
	}
	var parts []string
	for _, d := range list {
		if d.Stays == "" {
			parts = append(parts, pgkit.FormatSQL(`EXISTS (SELECT 1 FROM %s t WHERE t.tenant_id = @tenant AND %s)`, pgkit.LiteralSQL(d.quoted()), pgkit.LiteralSQL(d.Match())).SQL())
		}
	}
	var found bool
	// #nosec G202 -- declared by the modules that own the tables; the names are quoted.
	if err := q.QueryRow(ctx, `SELECT `+strings.Join(parts, " OR "), pair.args()).Scan(&found); err != nil {
		return false, fmt.Errorf("look for records of a joined customer: %w", err)
	}
	return found, nil
}

// Move gives every record of the joined customer to the kept one. It runs in
// the caller's transaction, which holds both customers, and can be repeated.
func Move(ctx context.Context, tx dbpkg.DBTX, pair Pair) error {
	list, err := declared(ctx, tx)
	if err != nil {
		return err
	}
	for _, d := range list {
		if d.Stays != "" {
			continue
		}
		for _, statement := range d.Before {
			if _, err := tx.Exec(ctx, statement, pair.args()); err != nil {
				return fmt.Errorf("make room in %s: %w", d.Table, err)
			}
		}
		if _, err := tx.Exec(ctx, pgkit.FormatSQL(`UPDATE %s t SET %s WHERE t.tenant_id = @tenant AND %s`,
			pgkit.LiteralSQL(d.quoted()), pgkit.LiteralSQL(strings.Join(d.sets(), ", ")), pgkit.LiteralSQL(d.Match())).SQL(), pair.args()); err != nil {
			return fmt.Errorf("move %s: %w", d.Table, err)
		}
	}
	return nil
}

// sets change the customer, and the version with it: somebody who has the
// record open must not save the old customer back.
func (d declaration) sets() []string {
	sets := []string{d.Set}
	if d.Set == "" {
		sets[0] = pgx.Identifier{d.ColumnName()}.Sanitize() + " = @keep"
	}
	if d.hasUpdated {
		sets = append(sets, "updated_at = now()")
	}
	if d.hasVersion {
		sets = append(sets, "version = COALESCE(t.version, 0) + 1")
	}
	return sets
}
