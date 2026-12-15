package suiteschema

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/suites"
	ownership "github.com/LinearBits/linear-erp/internal/platform/suiteownership"
)

// qualifiedName matches public.<name> and public."<name>".
var qualifiedName = regexp.MustCompile(`\bpublic\.("?)([a-z_][a-z0-9_]*)("?)`)

// unqualify drops the public. prefix from the names of tables that may move.
func unqualify(text string, movable map[string]bool) string {
	return qualifiedName.ReplaceAllStringFunc(text, func(m string) string {
		sub := qualifiedName.FindStringSubmatch(m)
		if sub[1] != sub[3] || !movable[sub[2]] {
			return m
		}
		return sub[1] + sub[2] + sub[3]
	})
}

func movableTables(owners ownership.Map) map[string]bool {
	movable := make(map[string]bool, len(owners))
	for table := range owners {
		if !suites.IsPinnedPublicTable(table) {
			movable[table] = true
		}
	}
	return movable
}

// unqualifyReferences rewrites the public.<table> names that function bodies
// and trigger arguments keep as text: once the table moves to its suite schema
// that name no longer resolves, while an unqualified one does, through the
// search_path, in either layout. Foreign keys, policies, defaults and views
// keep the table itself, not its name, so they follow a move unchanged. A
// rewritten object has nothing left to rewrite, so this is idempotent.
func unqualifyReferences(ctx context.Context, tx pgx.Tx, owners ownership.Map) (functions, triggers []string, err error) {
	movable := movableTables(owners)
	schemas := append([]string{"public"}, suites.Schemas()...)
	if err = addMovableRelations(ctx, tx, schemas, movable); err != nil {
		return nil, nil, err
	}
	if functions, err = unqualifyFunctions(ctx, tx, schemas, movable); err != nil {
		return nil, nil, err
	}
	if triggers, err = unqualifyTriggers(ctx, tx, schemas, movable); err != nil {
		return nil, nil, err
	}
	return functions, triggers, nil
}

// addMovableRelations adds the indexes and owned sequences of movable tables:
// they move with their table, so a body that names one (to_regclass on an
// index) must not pin it to public either.
func addMovableRelations(ctx context.Context, tx pgx.Tx, schemas []string, movable map[string]bool) error {
	rows, err := tx.Query(ctx, `
SELECT r.relname, t.relname
FROM pg_class r
JOIN pg_namespace n ON n.oid = r.relnamespace
JOIN LATERAL (
	SELECT i.indrelid AS table_oid FROM pg_index i WHERE i.indexrelid = r.oid
	UNION ALL
	SELECT d.refobjid FROM pg_depend d
	WHERE d.classid = 'pg_class'::regclass AND d.objid = r.oid AND d.refclassid = 'pg_class'::regclass AND d.deptype IN ('a', 'i')
) owner ON true
JOIN pg_class t ON t.oid = owner.table_oid
WHERE n.nspname = ANY ($1) AND r.relkind IN ('i', 'I', 'S')`, schemas)
	if err != nil {
		return fmt.Errorf("suiteschema: list indexes and sequences: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var rel, table string
		if err := rows.Scan(&rel, &table); err != nil {
			return fmt.Errorf("suiteschema: list indexes and sequences: %w", err)
		}
		if movable[table] {
			movable[rel] = true
		}
	}
	return rows.Err()
}

func unqualifyFunctions(ctx context.Context, tx pgx.Tx, schemas []string, movable map[string]bool) ([]string, error) {
	rows, err := tx.Query(ctx, `
SELECT p.oid::regprocedure::text, p.prosrc, pg_get_functiondef(p.oid)
FROM pg_proc p
JOIN pg_namespace n ON n.oid = p.pronamespace
JOIN pg_language l ON l.oid = p.prolang
WHERE n.nspname = ANY ($1) AND p.prokind IN ('f', 'p') AND l.lanname IN ('plpgsql', 'sql')
  AND p.prosrc ~ 'public\.'
  AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype = 'e')
ORDER BY 1`, schemas)
	if err != nil {
		return nil, fmt.Errorf("suiteschema: list functions: %w", err)
	}
	type fn struct{ name, src, def string }
	var todo []fn
	for rows.Next() {
		var f fn
		if err := rows.Scan(&f.name, &f.src, &f.def); err != nil {
			rows.Close()
			return nil, fmt.Errorf("suiteschema: list functions: %w", err)
		}
		todo = append(todo, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("suiteschema: list functions: %w", err)
	}
	var done []string
	for _, f := range todo {
		body := unqualify(f.src, movable)
		if body == f.src {
			continue
		}
		at := strings.Index(f.def, f.src)
		if at < 0 {
			return nil, fmt.Errorf("suiteschema: %s: its body is not in its definition", f.name)
		}
		def := f.def[:at] + body + f.def[at+len(f.src):]
		if _, err := tx.Exec(ctx, def); err != nil {
			return nil, fmt.Errorf("suiteschema: rewrite %s: %w", f.name, err)
		}
		done = append(done, f.name)
	}
	return done, nil
}

func unqualifyTriggers(ctx context.Context, tx pgx.Tx, schemas []string, movable map[string]bool) ([]string, error) {
	rows, err := tx.Query(ctx, `
SELECT t.tgname, n.nspname, c.relname, pg_get_triggerdef(t.oid), t.tgenabled::text, t.tgconstraint <> 0
FROM pg_trigger t
JOIN pg_class c ON c.oid = t.tgrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE NOT t.tgisinternal AND t.tgparentid = 0 AND t.tgnargs > 0 AND n.nspname = ANY ($1)
  AND position('public.' IN encode(t.tgargs, 'escape')) > 0
ORDER BY 2, 3, 1`, schemas)
	if err != nil {
		return nil, fmt.Errorf("suiteschema: list triggers: %w", err)
	}
	type trg struct {
		name, schema, table, def, enabled string
		constraint                        bool
	}
	var todo []trg
	for rows.Next() {
		var t trg
		if err := rows.Scan(&t.name, &t.schema, &t.table, &t.def, &t.enabled, &t.constraint); err != nil {
			rows.Close()
			return nil, fmt.Errorf("suiteschema: list triggers: %w", err)
		}
		todo = append(todo, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("suiteschema: list triggers: %w", err)
	}
	var done []string
	for _, t := range todo {
		stmt, changed, err := rewriteTrigger(t.def, t.constraint, movable)
		if err != nil {
			return nil, fmt.Errorf("suiteschema: trigger %s on %s: %w", t.name, t.table, err)
		}
		if !changed {
			continue
		}
		table := pgx.Identifier{t.schema, t.table}.Sanitize()
		name := pgx.Identifier{t.name}.Sanitize()
		if t.constraint {
			if _, err := tx.Exec(ctx, "DROP TRIGGER "+name+" ON "+table); err != nil {
				return nil, fmt.Errorf("suiteschema: drop trigger %s on %s: %w", t.name, t.table, err)
			}
		}
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return nil, fmt.Errorf("suiteschema: recreate trigger %s on %s: %w", t.name, t.table, err)
		}
		// Either way the trigger comes back enabled ('O').
		if mode := triggerMode(t.enabled); mode != "" {
			if _, err := tx.Exec(ctx, "ALTER TABLE "+table+" "+mode+" TRIGGER "+name); err != nil {
				return nil, fmt.Errorf("suiteschema: restore trigger %s state: %w", t.name, err)
			}
		}
		done = append(done, t.table+"."+t.name)
	}
	sort.Strings(done)
	return done, nil
}

// rewriteTrigger turns a pg_get_triggerdef definition into the statement that
// recreates it with its arguments unqualified, and reports whether they
// changed. A plain trigger is replaced in place: CREATE OR REPLACE TRIGGER
// takes SHARE ROW EXCLUSIVE, which readers pass, where DROP TRIGGER takes
// ACCESS EXCLUSIVE on tables that are not even moving (users, roles, ...).
// Postgres refuses CREATE OR REPLACE for a constraint trigger, so that one
// keeps the plain CREATE, after a DROP.
func rewriteTrigger(def string, constraint bool, movable map[string]bool) (string, bool, error) {
	// Only the arguments: the ON clause already names the table itself.
	at := strings.Index(def, " EXECUTE FUNCTION ")
	if at < 0 {
		at = strings.Index(def, " EXECUTE PROCEDURE ")
	}
	if at < 0 {
		return def, false, nil
	}
	out := def[:at] + unqualify(def[at:], movable)
	if out == def {
		return def, false, nil
	}
	if constraint {
		return out, true, nil
	}
	const plain = "CREATE TRIGGER "
	if !strings.HasPrefix(out, plain) {
		return "", false, fmt.Errorf("unexpected definition %q", def)
	}
	return "CREATE OR REPLACE TRIGGER " + out[len(plain):], true, nil
}

// triggerMode is the ALTER TABLE clause that restores pg_trigger.tgenabled.
func triggerMode(enabled string) string {
	switch enabled {
	case "D":
		return "DISABLE"
	case "R":
		return "ENABLE REPLICA"
	case "A":
		return "ENABLE ALWAYS"
	}
	return ""
}
