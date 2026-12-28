package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/pkg/entityid"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ResolveRegisterHome loads tenant_id and company_id for a register in the current
// tenant context. Company scope from X-Company-ID is not applied.
func (r *PostgresEntityRepository) ResolveRegisterHome(ctx context.Context, registerID string) (string, string, error) {
	var err error
	registerID, err = entityid.ValidateParam("register_id", registerID)
	if err != nil {
		return "", "", err
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		return "", "", apperr.BadRequest("tenant scope required")
	}
	table, err := r.resolveTable("Register")
	if err != nil {
		return "", "", err
	}
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return "", "", err
	}
	q := r.querier(ctx)
	sql := pgkit.FormatSQL(
		`SELECT tenant_id::text, company_id::text FROM %s WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL`,
		tbl,
	).SQL()
	var tenantID, companyID string
	err = q.QueryRow(ctx, sql, registerID, scope.TenantID).Scan(&tenantID, &companyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", apperr.NotFound("register", registerID)
		}
		return "", "", err
	}
	return tenantID, companyID, nil
}
