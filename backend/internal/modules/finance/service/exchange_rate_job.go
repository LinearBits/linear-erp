package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type ExchangeRateJob struct {
	repo          *financerepo.PostgresRepository
	txMgr         db.TxManager
	client        pluginkit.EgressPort
	pluginEnabled func(context.Context, string, string) bool
}

func NewExchangeRateJob(pool db.Pool, txMgr db.TxManager, client pluginkit.EgressPort, enabled func(context.Context, string, string) bool) *ExchangeRateJob {
	return &ExchangeRateJob{repo: financerepo.NewRepository(pool), txMgr: txMgr, client: client, pluginEnabled: enabled}
}

func (j *ExchangeRateJob) RunDaily(ctx context.Context) error {
	return j.runAt(ctx, time.Now())
}

func (j *ExchangeRateJob) runAt(ctx context.Context, now time.Time) error {
	if j.repo.Pool == nil || j.txMgr == nil || j.client == nil || j.pluginEnabled == nil {
		return errors.New("exchange rate import requires a database, transactions, HTTP client and app checks")
	}
	companies, err := j.repo.ExchangeRateCompanies(ctx)
	if err != nil {
		return fmt.Errorf("load companies for daily rates: %w", err)
	}
	var quotes dailyQuotes
	var inserted int64
	var failed, processed int
	for _, c := range companies {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(c.Currencies) == 0 || !pluginkit.CompanyHasApps(ctx, j.pluginEnabled, c.TenantID, c.CompanyID, "finance") {
			continue
		}
		if quotes == nil {
			quotes, err = fetchDailyQuotes(ctx, j.client, companyday.Date(now, time.UTC))
			if err != nil {
				return fmt.Errorf("daily exchange rates: %w", err)
			}
		}
		processed++
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: c.TenantID, CompanyID: c.CompanyID})
		n, err := j.importRates(scoped, c, quotes, now)
		inserted += n
		if err != nil {
			failed++
			logging.InfraEvent(scoped, slog.LevelError, "finance.exchange_rates.company_failed",
				logging.ErrorAttr(err), slog.String("tenant_id", c.TenantID), slog.String("company_id", c.CompanyID))
		}
	}
	logging.InfraEvent(ctx, slog.LevelInfo, "finance.exchange_rates.run_completed",
		slog.Int("companies", processed), slog.Int64("inserted", inserted), slog.Int("companies_failed", failed))
	if failed > 0 {
		return fmt.Errorf("exchange rate import failed for %d companies", failed)
	}
	return nil
}

func (j *ExchangeRateJob) importRates(ctx context.Context, c financerepo.ExchangeRateCompany, quotes dailyQuotes, now time.Time) (int64, error) {
	today := companyday.Date(now, companyday.LocationNamed(c.Timezone))
	rates := make([]financerepo.DailyRate, 0, len(c.Currencies))
	for _, from := range c.Currencies {
		if rate, ok := quotes.rate(from, c.Base, today); ok {
			rates = append(rates, rate)
		}
	}
	if len(rates) == 0 {
		return 0, errors.New("no matching exchange rates for company")
	}
	if missing := len(c.Currencies) - len(rates); missing > 0 {
		logging.InfraEvent(ctx, slog.LevelWarn, "finance.exchange_rates.missing_quotes",
			slog.String("tenant_id", c.TenantID), slog.String("company_id", c.CompanyID), slog.Int("missing", missing))
	}
	var inserted int64
	err := j.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		rows, err := j.repo.InsertDailyRates(txCtx, c, rates)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err := crud.PublishCreated(txCtx, "ExchangeRate", crud.Stringify(row["id"]), row); err != nil {
				return fmt.Errorf("announce exchange rate: %w", err)
			}
		}
		inserted = int64(len(rows))
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("save exchange rates: %w", err)
	}
	return inserted, nil
}
