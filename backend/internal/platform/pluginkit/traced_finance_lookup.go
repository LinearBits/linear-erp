package pluginkit

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// TracedFinanceLookup forwards finance lookups and keeps the existing span names.
type TracedFinanceLookup struct {
	Resolve func(context.Context) (plugincaps.FinanceLookupPort, error)
}

func (p TracedFinanceLookup) GetCurrency(ctx context.Context, currencyID string) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.GetCurrency")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetCurrency(ctx, currencyID)
}

func (p TracedFinanceLookup) GetBaseCurrency(ctx context.Context, companyID string) (string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.GetBaseCurrency")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return "", err
	}
	return port.GetBaseCurrency(ctx, companyID)
}

func (p TracedFinanceLookup) GetInvoice(ctx context.Context, invoiceID string) (*plugincaps.FinanceInvoiceInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.GetInvoice")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetInvoice(ctx, invoiceID)
}

func (p TracedFinanceLookup) CountInvoices(ctx context.Context, tenantID, companyID string) (int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.CountInvoices")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return 0, err
	}
	return port.CountInvoices(ctx, tenantID, companyID)
}

func (p TracedFinanceLookup) AggregateLedgers(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]plugincaps.FinanceLedgerAggregateRow, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.AggregateLedgers")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.AggregateLedgers(ctx, tenantID, companyID, dateFrom, dateTo)
}

func (p TracedFinanceLookup) AggregateLedgersByCostCenter(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]plugincaps.FinanceCostCenterLedgerRow, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.AggregateLedgersByCostCenter")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.AggregateLedgersByCostCenter(ctx, tenantID, companyID, dateFrom, dateTo)
}

func (p TracedFinanceLookup) IntercompanyLedger(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]plugincaps.FinanceIntercompanyRow, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.IntercompanyLedger")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.IntercompanyLedger(ctx, tenantID, companyID, dateFrom, dateTo)
}

func (p TracedFinanceLookup) CostCenters(ctx context.Context, tenantID, companyID string) ([]plugincaps.FinanceCostCenter, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.CostCenters")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.CostCenters(ctx, tenantID, companyID)
}

func (p TracedFinanceLookup) AggregateLedgerSources(ctx context.Context, tenantID, companyID, dateFrom, dateTo string, accountIDs []string) ([]plugincaps.FinanceLedgerSourceRow, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.AggregateLedgerSources")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.AggregateLedgerSources(ctx, tenantID, companyID, dateFrom, dateTo, accountIDs)
}

func (p TracedFinanceLookup) PostingAccounts(ctx context.Context, tenantID, companyID string) (map[string]string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.PostingAccounts")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.PostingAccounts(ctx, tenantID, companyID)
}

func (p TracedFinanceLookup) OpenItems(ctx context.Context, tenantID, companyID, side string, asOf time.Time) ([]plugincaps.FinanceOpenItem, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.OpenItems")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.OpenItems(ctx, tenantID, companyID, side, asOf)
}

func (p TracedFinanceLookup) ExchangeRateOn(ctx context.Context, tenantID, companyID, from, to string, day time.Time) (float64, time.Time, bool, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.ExchangeRateOn")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return 0, time.Time{}, false, err
	}
	return port.ExchangeRateOn(ctx, tenantID, companyID, from, to, day)
}

func (p TracedFinanceLookup) CollectionActivity(ctx context.Context, tenantID, companyID string, customerIDs []string) (map[string]plugincaps.CollectionActivity, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.CollectionActivity")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.CollectionActivity(ctx, tenantID, companyID, customerIDs)
}

func (p TracedFinanceLookup) ListCurrencies(ctx context.Context, filters map[string]any, limit int) ([]map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyFinanceLookupPort.ListCurrencies")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ListCurrencies(ctx, filters, limit)
}

// FinanceLookupFromRegistry returns a FinanceLookupPort that resolves CapFinanceLookup through
// registry on every call.
func FinanceLookupFromRegistry(registry ServiceRegistry) plugincaps.FinanceLookupPort {
	return TracedFinanceLookup{Resolve: NewPort(registry, FinanceLookupCapability).Resolve}
}
