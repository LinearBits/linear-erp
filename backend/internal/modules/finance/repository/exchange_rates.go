package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// CompanyBaseCurrency returns the company base currency: companies.currency,
// its only source.
func (r *PostgresRepository) CompanyBaseCurrency(ctx context.Context, tenantID, companyID string) (string, error) {
	var code string
	err := r.Querier(ctx).QueryRow(ctx,
		`SELECT currency FROM companies WHERE tenant_id = $1::uuid AND id = $2`, tenantID, companyID).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("Company", companyID)
	}
	if err != nil {
		logFinanceRepoInfra(ctx, "db.finance.base_currency_failed", "finance.repository.PostgresRepository.CompanyBaseCurrency", "query", err)
		return "", fmt.Errorf("resolve company base currency: %w", err)
	}
	return code, nil
}

// LatestExchangeRate returns the rate converting one unit of from into to that
// is in force on date: the latest rate dated on or before it, entered either
// as from→to or as to→from (inverted). found is false when there is none.
func (r *PostgresRepository) LatestExchangeRate(ctx context.Context, tenantID, companyID, from, to string, date time.Time) (float64, time.Time, bool, error) {
	var rate float64
	var effective time.Time
	err := r.Querier(ctx).QueryRow(ctx, `SELECT
			(CASE WHEN from_currency = $3 THEN rate ELSE 1 / rate END)::float8,
			effective_date
		FROM exchange_rates
		WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL
		  AND NOT COALESCE(archived, false)
		  AND ((from_currency = $3 AND to_currency = $4) OR (from_currency = $4 AND to_currency = $3))
		  AND effective_date <= $5::date
		ORDER BY effective_date DESC, CASE WHEN from_currency = $3 THEN 0 ELSE 1 END, updated_at DESC
		LIMIT 1`, tenantID, companyID, from, to, date.Format("2006-01-02")).Scan(&rate, &effective)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, time.Time{}, false, nil
	}
	if err != nil {
		logFinanceRepoInfra(ctx, "db.finance.exchange_rate_failed", "finance.repository.PostgresRepository.LatestExchangeRate", "query", err)
		return 0, time.Time{}, false, fmt.Errorf("look up exchange rate: %w", err)
	}
	return rate, effective, true, nil
}
