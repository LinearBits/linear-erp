package testutil

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// entityRows is the part of an entity port the FX lookups below read.
type entityRows interface {
	Get(ctx context.Context, entity, id string) (map[string]any, error)
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// CompanyBaseCurrencyFromRows answers FinanceRepository.CompanyBaseCurrency
// from a Company row, for finance repository fakes over an entity mock.
func CompanyBaseCurrencyFromRows(ctx context.Context, rows entityRows, tenantID, companyID string) (string, error) {
	if rows == nil {
		return "", nil
	}
	company, err := rows.Get(ctx, "Company", companyID)
	if err != nil || company == nil || conv.AsString(company["tenant_id"]) != tenantID {
		return "", nil //nolint:nilerr // a fixture without the company has no base currency
	}
	return conv.AsString(company["currency"]), nil
}

// LatestExchangeRateFromRows answers FinanceRepository.LatestExchangeRate
// from ExchangeRate rows (either direction, the latest on or before date;
// on a same-day tie the asked direction wins), for fakes over an entity mock.
func LatestExchangeRateFromRows(ctx context.Context, rows entityRows, tenantID, companyID, from, to string, date time.Time) (float64, time.Time, bool, error) {
	if rows == nil {
		return 0, time.Time{}, false, nil
	}
	day := date.Format("2006-01-02")
	var best float64
	var bestDate time.Time
	found := false
	for _, dir := range []struct {
		from, to string
		invert   bool
	}{{from, to, false}, {to, from, true}} {
		list, _, err := rows.List(ctx, "ExchangeRate", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "from_currency": dir.from, "to_currency": dir.to,
		}, 1000, 0)
		if err != nil {
			return 0, time.Time{}, false, fmt.Errorf("list exchange rates: %w", err)
		}
		for _, row := range list {
			raw := strings.TrimSpace(conv.AsString(row["effective_date"]))
			eff, err := time.Parse("2006-01-02", raw[:min(10, len(raw))])
			rate := conv.ToFloat64(row["rate"])
			if err != nil || eff.Format("2006-01-02") > day || rate <= 0 {
				continue
			}
			if found && !eff.After(bestDate) {
				continue
			}
			if dir.invert {
				rate = 1 / rate
			}
			best, bestDate, found = rate, eff, true
		}
	}
	return best, bestDate, found, nil
}
