package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type ExchangeRateCompany struct {
	TenantID, CompanyID, Base, Timezone string
	Currencies                          []string
}

type DailyRate struct {
	From string
	Rate float64
	Date time.Time
}

// ExchangeRateCompanies scans the job pool across tenants. A company or workspace
// can turn off a currency inherited from the shared catalog.
func (r *PostgresRepository) ExchangeRateCompanies(ctx context.Context) ([]ExchangeRateCompany, error) {
	rows, err := r.Querier(ctx).Query(tenant.BypassContext(ctx), `
		SELECT c.tenant_id::text, c.id, c.currency, COALESCE(c.timezone, ''),
			ARRAY(
				SELECT code FROM (
					SELECT DISTINCT ON (upper(trim(code))) upper(trim(code)) AS code, is_active
					FROM currencies
					WHERE deleted_at IS NULL AND code IS NOT NULL
					  AND (tenant_id IS NULL OR tenant_id = c.tenant_id)
					  AND (company_id IS NULL OR company_id = c.id)
					ORDER BY upper(trim(code)), company_id NULLS LAST, tenant_id NULLS LAST
				) catalog WHERE is_active AND code <> c.currency
			)
		FROM companies c
		JOIN tenants t ON t.id = c.tenant_id
		WHERE c.is_active AND NOT c.archived AND c.deleted_at IS NULL
		  AND t.is_active AND NOT t.archived AND t.deleted_at IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("list active companies for exchange rates: %w", err)
	}
	defer rows.Close()
	var companies []ExchangeRateCompany
	for rows.Next() {
		var c ExchangeRateCompany
		if err := rows.Scan(&c.TenantID, &c.CompanyID, &c.Base, &c.Timezone, &c.Currencies); err != nil {
			return nil, fmt.Errorf("scan exchange rate company: %w", err)
		}
		companies = append(companies, c)
	}
	return companies, rows.Err()
}

// InsertDailyRates never replaces a same-day quote in either direction, even
// on a retry. Recheck the base in case it changed during the network request.
func (r *PostgresRepository) InsertDailyRates(ctx context.Context, c ExchangeRateCompany, rates []DailyRate) ([]map[string]any, error) {
	if err := r.ResolveScope(ctx, &c.TenantID, &c.CompanyID); err != nil {
		return nil, err
	}
	codes, values, dates := make([]string, len(rates)), make([]float64, len(rates)), make([]time.Time, len(rates))
	for i, rate := range rates {
		codes[i], values[i], dates[i] = rate.From, rate.Rate, rate.Date
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		INSERT INTO exchange_rates (id, tenant_id, company_id, from_currency, to_currency, rate, effective_date, source)
		SELECT gen_random_uuid()::text, c.tenant_id, c.id, q.code, c.currency, q.rate, q.day, 'Frankfurter'
		FROM companies c
		JOIN tenants t ON t.id = c.tenant_id
		CROSS JOIN unnest($4::text[], $5::float8[], $6::date[]) AS q(code, rate, day)
		WHERE c.tenant_id = $1::uuid AND c.id = $2 AND c.currency = $3
		  AND c.is_active AND NOT c.archived AND c.deleted_at IS NULL
		  AND t.is_active AND NOT t.archived AND t.deleted_at IS NULL
		  AND NOT EXISTS (
			SELECT 1 FROM exchange_rates e
			WHERE e.tenant_id = c.tenant_id AND e.company_id = c.id AND e.deleted_at IS NULL
			  AND e.effective_date = q.day
			  AND ((e.from_currency = q.code AND e.to_currency = c.currency)
			    OR (e.from_currency = c.currency AND e.to_currency = q.code))
		  )
		ON CONFLICT (tenant_id, company_id, from_currency, to_currency, effective_date)
			WHERE deleted_at IS NULL DO NOTHING
		RETURNING to_jsonb(exchange_rates)`, c.TenantID, c.CompanyID, c.Base, codes, values, dates)
	if err != nil {
		return nil, fmt.Errorf("insert company exchange rates: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[map[string]any])
}
