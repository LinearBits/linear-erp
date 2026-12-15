package suiteschema

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/suites"
	ownership "github.com/LinearBits/linear-erp/internal/platform/suiteownership"
)

type foreignKey struct {
	table, schema, constraint, refTable, definition string
	columns                                         []string
}

// crossSuiteForeignKeys lists the foreign keys the decoupling cuts: between
// tables of two suites, the referenced one not the kernel's.
func crossSuiteForeignKeys(ctx context.Context, tx pgx.Tx, owners ownership.Map) ([]foreignKey, error) {
	rows, err := tx.Query(ctx, `
SELECT rel.relname, n.nspname, c.conname, ref.relname, pg_get_constraintdef(c.oid),
       ARRAY(SELECT a.attname FROM unnest(c.conkey) WITH ORDINALITY k(attnum, ord)
             JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum ORDER BY k.ord)::text[]
FROM pg_constraint c
JOIN pg_class rel ON rel.oid = c.conrelid
JOIN pg_namespace n ON n.oid = rel.relnamespace
JOIN pg_class ref ON ref.oid = c.confrelid
WHERE c.contype = 'f' AND n.nspname = ANY ($1)
ORDER BY rel.relname, c.conname`, append([]string{"public"}, suites.Schemas()...))
	if err != nil {
		return nil, fmt.Errorf("suiteschema: list foreign keys: %w", err)
	}
	defer rows.Close()
	var out []foreignKey
	for rows.Next() {
		var fk foreignKey
		if err := rows.Scan(&fk.table, &fk.schema, &fk.constraint, &fk.refTable, &fk.definition, &fk.columns); err != nil {
			return nil, err
		}
		if owners.CrossSuite(fk.table, fk.refTable) {
			out = append(out, fk)
		}
	}
	return out, rows.Err()
}

// decoupleForeignKeys archives and drops every cross-suite foreign key. The
// referencing columns keep an index, which the entity API's existence and
// in-use checks (and the old constraint's deletes) rely on.
func decoupleForeignKeys(ctx context.Context, tx pgx.Tx, owners ownership.Map) ([]string, error) {
	fks, err := crossSuiteForeignKeys(ctx, tx, owners)
	if err != nil {
		return nil, err
	}
	var dropped []string
	for _, fk := range fks {
		if _, err := tx.Exec(ctx, `
INSERT INTO public.suite_fk_archive (table_name, constraint_name, ref_table, definition)
VALUES ($1, $2, $3, $4)
ON CONFLICT (table_name, constraint_name) DO UPDATE SET ref_table = EXCLUDED.ref_table, definition = EXCLUDED.definition`,
			fk.table, fk.constraint, fk.refTable, fk.definition); err != nil {
			return nil, fmt.Errorf("suiteschema: archive %s.%s: %w", fk.table, fk.constraint, err)
		}
		if err := ensureReferencingIndex(ctx, tx, fk); err != nil {
			return nil, err
		}
		stmt := fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s",
			pgx.Identifier{fk.schema, fk.table}.Sanitize(), pgx.Identifier{fk.constraint}.Sanitize())
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return nil, fmt.Errorf("suiteschema: drop %s.%s: %w", fk.table, fk.constraint, err)
		}
		dropped = append(dropped, fmt.Sprintf("%s.%s -> %s", fk.table, fk.constraint, fk.refTable))
	}
	return dropped, nil
}

// ensureReferencingIndex adds an index on the referencing columns unless one
// already leads with them.
func ensureReferencingIndex(ctx context.Context, tx pgx.Tx, fk foreignKey) error {
	var indexed bool
	if err := tx.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1 FROM pg_index x
  WHERE x.indrelid = to_regclass($1)
    AND (SELECT array_agg(a.attname::text ORDER BY k.ord)
         FROM unnest((x.indkey::int2[])[0:$3 - 1]) WITH ORDINALITY k(attnum, ord)
         JOIN pg_attribute a ON a.attrelid = x.indrelid AND a.attnum = k.attnum) = $2::text[])`,
		pgx.Identifier{fk.schema, fk.table}.Sanitize(), fk.columns, len(fk.columns)).Scan(&indexed); err != nil {
		return fmt.Errorf("suiteschema: check index for %s.%s: %w", fk.table, fk.constraint, err)
	}
	if indexed {
		return nil
	}
	name := fk.constraint + "_xsuite_idx"
	if len(name) > 63 {
		name = name[:63]
	}
	cols := make([]string, len(fk.columns))
	for i, c := range fk.columns {
		cols[i] = pgx.Identifier{c}.Sanitize()
	}
	stmt := fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON %s (%s)",
		pgx.Identifier{name}.Sanitize(), pgx.Identifier{fk.schema, fk.table}.Sanitize(), strings.Join(cols, ", "))
	if _, err := tx.Exec(ctx, stmt); err != nil {
		return fmt.Errorf("suiteschema: index %s.%s: %w", fk.table, fk.constraint, err)
	}
	return nil
}

// restoreForeignKeys re-adds every archived foreign key that is missing. A key
// whose rows no longer all match (written while it was decoupled) is restored
// NOT VALID: new writes are checked again, and the report names it.
func restoreForeignKeys(ctx context.Context, tx pgx.Tx) (restored, notValidated []string, err error) {
	rows, err := tx.Query(ctx, `
SELECT a.table_name, a.constraint_name, a.ref_table, a.definition,
       EXISTS (SELECT 1 FROM pg_constraint c WHERE c.conrelid = to_regclass(quote_ident(a.table_name)) AND c.conname = a.constraint_name)
FROM public.suite_fk_archive a
ORDER BY a.table_name, a.constraint_name`)
	if err != nil {
		return nil, nil, fmt.Errorf("suiteschema: read foreign key archive: %w", err)
	}
	type archived struct {
		table, constraint, refTable, definition string
		present                                 bool
	}
	var entries []archived
	for rows.Next() {
		var a archived
		if err := rows.Scan(&a.table, &a.constraint, &a.refTable, &a.definition, &a.present); err != nil {
			rows.Close()
			return nil, nil, err
		}
		entries = append(entries, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	for _, a := range entries {
		if !a.present {
			if !strings.HasPrefix(a.definition, "FOREIGN KEY") {
				return nil, nil, fmt.Errorf("suiteschema: archived %s.%s is not a foreign key", a.table, a.constraint)
			}
			table := pgx.Identifier{a.table}.Sanitize()
			constraint := pgx.Identifier{a.constraint}.Sanitize()
			// The archived definition names the referenced table as it was
			// written (resolved through search_path), so it reads the same in
			// either layout.
			if _, err := tx.Exec(ctx, fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s %s NOT VALID", table, constraint, a.definition)); err != nil {
				return nil, nil, fmt.Errorf("suiteschema: restore %s.%s: %w", a.table, a.constraint, err)
			}
			if _, err := tx.Exec(ctx, "SAVEPOINT suiteschema_validate"); err != nil {
				return nil, nil, err
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf("ALTER TABLE %s VALIDATE CONSTRAINT %s", table, constraint)); err != nil {
				if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT suiteschema_validate"); rbErr != nil {
					return nil, nil, rbErr
				}
				notValidated = append(notValidated, a.table+"."+a.constraint)
			} else if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT suiteschema_validate"); err != nil {
				return nil, nil, err
			}
			restored = append(restored, fmt.Sprintf("%s.%s -> %s", a.table, a.constraint, a.refTable))
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.suite_fk_archive WHERE table_name = $1 AND constraint_name = $2`, a.table, a.constraint); err != nil {
			return nil, nil, err
		}
	}
	sort.Strings(notValidated)
	return restored, notValidated, nil
}
