package customfields

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Querier is the part of a pool or transaction Load needs.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

const selectFields = `SELECT id, COALESCE(company_id, ''), entity_type, field_key, label, field_type, options,
	help_text, is_required, show_in_list, position, retired_at IS NOT NULL
FROM custom_field_definitions
WHERE tenant_id = $1::uuid AND (company_id IS NULL OR company_id = $2)`

// Load reads the definitions of one record type, or of all when entity is
// empty, that the caller's company has, retired ones included.
func Load(ctx context.Context, q Querier, entity string) (Fields, error) {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" {
		return nil, nil
	}
	sql, args := selectFields, []any{scope.TenantID, scope.CompanyID}
	if entity != "" {
		name, ok := RecordName(entity)
		if !ok {
			return nil, nil
		}
		sql, args = sql+` AND entity_type = $3`, append(args, name)
	}
	rows, err := q.Query(ctx, sql+` ORDER BY entity_type, position, created_at, id`, args...)
	if err != nil {
		return nil, fmt.Errorf("custom fields: read definitions: %w", err)
	}
	return Scan(rows)
}

// Scan reads the rows of a query that selects the columns Load does.
func Scan(rows pgx.Rows) (Fields, error) {
	defer rows.Close()
	out := Fields{}
	for rows.Next() {
		var f Field
		var options []byte
		if err := rows.Scan(&f.ID, &f.CompanyID, &f.Entity, &f.Key, &f.Label, &f.Type, &options,
			&f.Help, &f.Required, &f.InList, &f.Position, &f.Retired); err != nil {
			return nil, fmt.Errorf("custom fields: read a definition: %w", err)
		}
		if err := json.Unmarshal(options, &f.Options); err != nil {
			return nil, fmt.Errorf("custom fields: read the choices of %s: %w", f.Key, err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
