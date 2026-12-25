// Package workspacedata works on everything one workspace stores: it writes a
// full copy for the owner, keeps the record of a deleted workspace while it can
// still be restored, and erases its data once that time is over.
//
// It reads the database's own catalog for the tables and keys it works on, so a
// table a migration adds is copied and erased without a change here.
package workspacedata

import (
	"context"
	"fmt"
	"strings"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/suiteownership"
	"github.com/LinearBits/linear-erp/internal/suites"
)

const (
	tenantsTable   = "tenants"
	deletionsTable = "workspace_deletions"
)

type column struct {
	Name string
	Type string
}

// table is a table whose rows belong to workspaces (it has tenant_id).
type table struct {
	Name    string
	Columns []column
	// Unreadable is set for a table of the prediction service that this server
	// was not given the right to read.
	Unreadable bool
}

// reference is a foreign key: From cannot outlive To.
type reference struct {
	From, To string
}

// workspaceTables lists every table of the suites that holds rows of a
// workspace, sorted by name, and then those of the prediction service. The tenants row and the deletion record are not
// among them: both outlive the workspace.
func workspaceTables(ctx context.Context, q dbpkg.DBTX) ([]table, error) {
	owners, err := suiteownership.Build(pluginkit.All())
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `
		SELECT c.relname, n.nspname, a.attname, format_type(a.atttypid, NULL)
		  FROM pg_class c
		  JOIN pg_namespace n ON n.oid = c.relnamespace
		  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
		 WHERE c.relkind IN ('r', 'p')
		   AND NOT c.relispartition
		   AND n.nspname = ANY ($1)
		   AND EXISTS (SELECT 1 FROM pg_attribute t
		                WHERE t.attrelid = c.oid AND t.attname = 'tenant_id' AND NOT t.attisdropped)
		 ORDER BY c.relname, a.attnum`, append([]string{"public"}, suites.Schemas()...))
	if err != nil {
		return nil, fmt.Errorf("read the workspace tables: %w", err)
	}
	defer rows.Close()
	var out []table
	for rows.Next() {
		var name, schema string
		var col column
		if err := rows.Scan(&name, &schema, &col.Name, &col.Type); err != nil {
			return nil, fmt.Errorf("read the workspace tables: %w", err)
		}
		if name == tenantsTable || name == deletionsTable || (schema == predictionSchema && strings.HasPrefix(name, predictionPrefix)) {
			continue
		}
		if _, owned := owners.Suite(name); !owned {
			if schema == "public" {
				continue // the host's table, which shares this database
			}
			return nil, fmt.Errorf("table %s.%s holds workspace rows and no module owns it", schema, name)
		}
		if len(out) == 0 || out[len(out)-1].Name != name {
			out = append(out, table{Name: name})
		}
		last := &out[len(out)-1]
		last.Columns = append(last.Columns, col)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the workspace tables: %w", err)
	}
	predictions, err := predictionTables(ctx, q)
	return append(out, predictions...), err
}

// tableReferences lists the foreign keys between the named tables. A key that
// deletes or clears the row that points is no reason to go first, but keeping
// its order costs nothing and saves the database the work.
func tableReferences(ctx context.Context, q dbpkg.DBTX, tables []table) ([]reference, error) {
	known := make(map[string]bool, len(tables))
	for _, t := range tables {
		known[t.Name] = true
	}
	rows, err := q.Query(ctx, `
		SELECT DISTINCT f.relname, t.relname
		  FROM pg_constraint k
		  JOIN pg_class f ON f.oid = k.conrelid
		  JOIN pg_namespace fn ON fn.oid = f.relnamespace
		  JOIN pg_class t ON t.oid = k.confrelid
		  JOIN pg_namespace tn ON tn.oid = t.relnamespace
		 WHERE k.contype = 'f' AND fn.nspname = ANY ($1) AND tn.nspname = ANY ($1)
		 ORDER BY 1, 2`, append([]string{"public"}, suites.Schemas()...))
	if err != nil {
		return nil, fmt.Errorf("read the keys between workspace tables: %w", err)
	}
	defer rows.Close()
	var out []reference
	for rows.Next() {
		var ref reference
		if err := rows.Scan(&ref.From, &ref.To); err != nil {
			return nil, fmt.Errorf("read the keys between workspace tables: %w", err)
		}
		if known[ref.From] && known[ref.To] {
			out = append(out, ref)
		}
	}
	return out, rows.Err()
}

// EntityNames maps a table to the entity a module declares on it, so the copy
// can be read next to the screens.
func EntityNames() map[string]string {
	out := map[string]string{}
	for _, manifest := range pluginkit.All() {
		for _, entity := range manifest.Entities {
			out[strings.ToLower(entity.Table)] = entity.Name
		}
	}
	return out
}
