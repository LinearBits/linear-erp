package workspacedata

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
)

// predictionSchema belongs to the prediction service (ml/services/erp), which
// makes its own tables there. A server without that service may not have it.
const (
	predictionSchema = "erp"
	predictionPrefix = "ml_"
)

func isPredictionTable(name string) bool {
	return strings.HasPrefix(name, predictionSchema+"."+predictionPrefix)
}

// quotedTable is the name of a table for a query. Those of the suites have no
// schema in it: the search path finds them wherever they live.
func quotedTable(name string) string { return pgx.Identifier(strings.Split(name, ".")).Sanitize() }

// predictionTables lists what the prediction service wrote about workspaces,
// each called by its schema and name.
func predictionTables(ctx context.Context, q dbpkg.DBTX) ([]table, error) {
	rows, err := q.Query(ctx, `
		SELECT n.nspname || '.' || c.relname, has_schema_privilege(n.oid, 'USAGE') AND has_table_privilege(c.oid, 'SELECT'),
		       a.attname, format_type(a.atttypid, NULL)
		  FROM pg_class c
		  JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = $1
		  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
		 WHERE c.relkind IN ('r', 'p') AND NOT c.relispartition
		   AND c.relname LIKE $2 ESCAPE '\'
		   AND EXISTS (SELECT 1 FROM pg_attribute t WHERE t.attrelid = c.oid AND t.attname = 'tenant_id' AND NOT t.attisdropped)
		 ORDER BY c.relname, a.attnum`, predictionSchema, `ml\_%`)
	if err != nil {
		return nil, fmt.Errorf("read the prediction tables: %w", err)
	}
	defer rows.Close()
	var out []table
	for rows.Next() {
		var name string
		var readable bool
		var col column
		if err := rows.Scan(&name, &readable, &col.Name, &col.Type); err != nil {
			return nil, fmt.Errorf("read the prediction tables: %w", err)
		}
		if len(out) == 0 || out[len(out)-1].Name != name {
			out = append(out, table{Name: name, Unreadable: !readable})
		}
		last := &out[len(out)-1]
		last.Columns = append(last.Columns, col)
	}
	return out, rows.Err()
}

// removePredictions removes one batch. erase_workspace_rows takes the tables of
// the suites only, so what it checks is checked here: a restore or a hold that
// comes in now waits for this batch, and the next batch sees it.
func removePredictions(ctx context.Context, q dbpkg.DBTX, tenantID, name string) (map[string]int64, error) {
	if _, err := q.Exec(ctx, `SELECT 1 FROM workspace_deletions WHERE tenant_id = $1 AND status = 'erasing' FOR SHARE`, tenantID); err != nil {
		return nil, err
	}
	var due bool
	if err := q.QueryRow(ctx, `SELECT workspace_is_being_erased($1)`, tenantID).Scan(&due); err != nil {
		return nil, err
	}
	if !due {
		return nil, errors.New("the workspace is not due to be erased")
	}
	tag, err := q.Exec(ctx, pgkit.FormatSQL(
		`DELETE FROM %[1]s WHERE ctid = ANY (ARRAY(SELECT ctid FROM %[1]s WHERE tenant_id = $1 LIMIT $2)) AND tenant_id = $1`,
		pgkit.LiteralSQL(quotedTable(name))).SQL(), tenantID, eraseBatch)
	return map[string]int64{name: tag.RowsAffected()}, err
}
