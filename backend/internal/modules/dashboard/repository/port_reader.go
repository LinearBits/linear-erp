package repository

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// SalesWindow reads sales and returns in [Start, End). Sales are counted on
// their sale day; returns are counted on the day they were made, not the sale
// day. Days are calendar days in the company timezone TZ. Scope narrows the
// sales ("own records" callers) and the returns to the returns of those
// sales.
type SalesWindow = plugincaps.SalesWindow

// PortReader reads the dashboard figures from the modules that own their
// rows: sales and returns from sales (sales.reporting), tenders and invoices
// from finance (finance.documents), low stock from inventory
// (inventory.low_stock) and a caller's products from the catalog
// (catalog.product_reads). Each owner is resolved per call; a figure whose
// owner is unavailable to the tenant reads as empty, and a tile that is only
// that figure fails with plugincaps.ErrCapabilityUnavailable so it is left
// out.
type PortReader struct {
	sales    func(context.Context) (plugincaps.SalesReportingPort, error)
	finance  func(context.Context) (plugincaps.FinanceDocumentsPort, error)
	lowStock func(context.Context) (plugincaps.InventoryLowStockPort, error)
	products func(context.Context) (plugincaps.CatalogProductReadsPort, error)
}

// NewPortReader resolves the figures' owners through reg.
func NewPortReader(reg pluginkit.ServiceRegistry) *PortReader {
	r := &PortReader{}
	if reg == nil {
		return r
	}
	r.sales = pluginkit.NewPort(reg, pluginkit.SalesReportingCapability).Resolve
	r.finance = pluginkit.NewPort(reg, pluginkit.FinanceDocumentsCapability).Resolve
	r.lowStock = pluginkit.NewPort(reg, pluginkit.InventoryLowStockCapability).Resolve
	r.products = pluginkit.NewPort(reg, pluginkit.CatalogProductReadsCapability).Resolve
	return r
}

// NewPortReaderFrom builds a reader over the given ports (tests); a nil port
// is unavailable.
func NewPortReaderFrom(
	sales plugincaps.SalesReportingPort,
	finance plugincaps.FinanceDocumentsPort,
	lowStock plugincaps.InventoryLowStockPort,
	products plugincaps.CatalogProductReadsPort,
) *PortReader {
	return &PortReader{
		sales:    fixedPort(sales),
		finance:  fixedPort(finance),
		lowStock: fixedPort(lowStock),
		products: fixedPort(products),
	}
}

func fixedPort[T comparable](port T) func(context.Context) (T, error) {
	return func(context.Context) (T, error) {
		var zero T
		if port == zero {
			return zero, plugincaps.ErrCapabilityUnavailable
		}
		return port, nil
	}
}

// resolve returns the port, or ok false when its owner is unavailable.
func resolve[T any](ctx context.Context, get func(context.Context) (T, error)) (port T, ok bool, err error) {
	if get == nil {
		return port, false, nil
	}
	port, err = get(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return port, false, nil
	}
	if err != nil {
		return port, false, err
	}
	return port, true, nil
}

// DailyRevenue is each day's sales, returns and net revenue, days with
// neither left out.
func (r *PortReader) DailyRevenue(ctx context.Context, w SalesWindow) ([]types.DailyRevenue, error) {
	out := []types.DailyRevenue{}
	if err := w.Scope.Validate(); err != nil {
		return out, err
	}
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil || !ok {
		return out, err
	}
	days, err := sales.DailyRevenue(ctx, w)
	for _, d := range days {
		out = append(out, types.DailyRevenue(d))
	}
	return out, err
}

// HourlyRevenue is each clock-hour's sales, returns and net revenue in TZ.
func (r *PortReader) HourlyRevenue(ctx context.Context, w SalesWindow) ([]types.HourlyRevenue, error) {
	out := []types.HourlyRevenue{}
	if err := w.Scope.Validate(); err != nil {
		return out, err
	}
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil || !ok {
		return out, err
	}
	hours, err := sales.HourlyRevenue(ctx, w)
	for _, h := range hours {
		out = append(out, types.HourlyRevenue(h))
	}
	return out, err
}

// WeeklyRevenue is each ISO week's sales, returns and net revenue in TZ.
func (r *PortReader) WeeklyRevenue(ctx context.Context, w SalesWindow) ([]types.WeeklyRevenue, error) {
	out := []types.WeeklyRevenue{}
	if err := w.Scope.Validate(); err != nil {
		return out, err
	}
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil || !ok {
		return out, err
	}
	weeks, err := sales.WeeklyRevenue(ctx, w)
	for _, wk := range weeks {
		out = append(out, types.WeeklyRevenue(wk))
	}
	return out, err
}

// RevenueByLocation is net revenue per shop location (warehouse).
func (r *PortReader) RevenueByLocation(ctx context.Context, w SalesWindow) ([]types.LocationRevenue, error) {
	out := []types.LocationRevenue{}
	if err := w.Scope.Validate(); err != nil {
		return out, err
	}
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil || !ok {
		return out, err
	}
	locs, err := sales.RevenueByLocation(ctx, w)
	for _, loc := range locs {
		out = append(out, types.LocationRevenue(loc))
	}
	return out, err
}

// RevenueByRegister is net revenue per POS register.
func (r *PortReader) RevenueByRegister(ctx context.Context, w SalesWindow) ([]types.RegisterRevenue, error) {
	out := []types.RegisterRevenue{}
	if err := w.Scope.Validate(); err != nil {
		return out, err
	}
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil || !ok {
		return out, err
	}
	regs, err := sales.RevenueByRegister(ctx, w)
	for _, reg := range regs {
		out = append(out, types.RegisterRevenue(reg))
	}
	return out, err
}

// SalesWindowTotals returns totals for a sales window (used for previous-period comparison).
func (r *PortReader) SalesWindowTotals(ctx context.Context, w SalesWindow) (plugincaps.SalesWindowTotals, error) {
	if err := w.Scope.Validate(); err != nil {
		return plugincaps.SalesWindowTotals{}, err
	}
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil || !ok {
		return plugincaps.SalesWindowTotals{}, err
	}
	return sales.WindowTotals(ctx, w)
}

// RevenueBySaleField is the window's sales count and net revenue per value of
// one column of a sale.
func (r *PortReader) RevenueBySaleField(ctx context.Context, w SalesWindow, field string, limit int) ([]plugincaps.SaleFieldRevenue, error) {
	if err := w.Scope.Validate(); err != nil {
		return nil, err
	}
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil || !ok {
		return nil, err
	}
	return sales.RevenueBySaleField(ctx, w, field, limit)
}

// tenderPortChunkSize bounds each TenderRevenue port call so neither side
// builds an oversized parameter array or payload for wide dashboard windows.
const tenderPortChunkSize = 1000

// tenderWindowPart is how much of a window's documents are listed at once, so
// years of them are never all in memory.
const tenderWindowPart = 31 * 24 * time.Hour

func windowParts(w SalesWindow) []SalesWindow {
	var parts []SalesWindow
	for w.End.Sub(w.Start) > tenderWindowPart {
		part := w
		part.End = w.Start.Add(tenderWindowPart)
		parts = append(parts, part)
		w.Start = part.End
	}
	return append(parts, w)
}

// RevenueByTender is the money taken per payment method: each tender of a
// split payment under its own method, net of the refunds paid out through
// that method. Sales picks the window's sales and returns; finance sums the
// tenders recorded for them.
func (r *PortReader) RevenueByTender(ctx context.Context, w SalesWindow) ([]types.TenderRevenue, error) {
	out := []types.TenderRevenue{}
	if err := w.Scope.Validate(); err != nil {
		return out, err
	}
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil || !ok {
		return out, err
	}
	finance, ok, err := resolve(ctx, r.finance)
	if err != nil || !ok {
		return out, err
	}
	byMethod := map[string]*types.TenderRevenue{}
	for _, part := range windowParts(w) {
		saleIDs, returnIDs, err := sales.WindowDocumentIDs(ctx, part)
		if err != nil {
			return out, err
		}
		for len(saleIDs) > 0 || len(returnIDs) > 0 {
			if err := ctx.Err(); err != nil {
				return out, err
			}
			saleChunk, returnChunk := saleIDs[:min(tenderPortChunkSize, len(saleIDs))], returnIDs[:min(tenderPortChunkSize, len(returnIDs))]
			saleIDs, returnIDs = saleIDs[len(saleChunk):], returnIDs[len(returnChunk):]
			tenders, err := finance.TenderRevenue(ctx, w.TenantID, w.CompanyID, saleChunk, returnChunk)
			if err != nil {
				return out, err
			}
			for _, t := range tenders {
				entry, exists := byMethod[t.Method]
				if !exists {
					entry = &types.TenderRevenue{Method: t.Method}
					byMethod[t.Method] = entry
				}
				entry.Taken += t.Taken
				entry.Refunded += t.Refunded
				entry.Net = entry.Taken - entry.Refunded
			}
		}
	}
	for _, entry := range byMethod {
		out = append(out, *entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Net != out[j].Net {
			return out[i].Net > out[j].Net
		}
		return out[i].Method < out[j].Method
	})
	return out, nil
}

// RevenueByCashier is each cashier's sales rung up and returns processed.
func (r *PortReader) RevenueByCashier(ctx context.Context, w SalesWindow) ([]types.CashierRevenue, error) {
	out := []types.CashierRevenue{}
	if err := w.Scope.Validate(); err != nil {
		return out, err
	}
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil || !ok {
		return out, err
	}
	cashiers, err := sales.RevenueByCashier(ctx, w)
	for _, c := range cashiers {
		out = append(out, types.CashierRevenue(c))
	}
	return out, err
}

// RevenueByProduct ranks products by net revenue, returns taken off: the best
// limit of them.
func (r *PortReader) RevenueByProduct(ctx context.Context, w SalesWindow, limit int) ([]types.ProductRevenue, error) {
	out := []types.ProductRevenue{}
	if err := w.Scope.Validate(); err != nil {
		return out, err
	}
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil || !ok {
		return out, err
	}
	products, err := sales.RevenueByProduct(ctx, w, limit)
	for _, p := range products {
		out = append(out, types.ProductRevenue(p))
	}
	return out, err
}

// RevenueByCategory is net product revenue per product category (an empty
// name for products without one).
func (r *PortReader) RevenueByCategory(ctx context.Context, w SalesWindow) ([]types.CategoryRevenue, error) {
	out := []types.CategoryRevenue{}
	if err := w.Scope.Validate(); err != nil {
		return out, err
	}
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil || !ok {
		return out, err
	}
	categories, err := sales.RevenueByCategory(ctx, w)
	for _, c := range categories {
		out = append(out, types.CategoryRevenue(c))
	}
	return out, err
}

// LowStockCountAndSample counts the products in productScope with a sellable
// item at or below its reorder threshold, by the inventory low-stock rule
// (productfields.LowStockProductsCTE: the reports stock figure and the low
// stock page count the same), and returns the sampleLimit lowest. A scoped caller's products come from the catalog; without it a
// scoped caller sees none.
func (r *PortReader) LowStockCountAndSample(
	ctx context.Context,
	tenantID, companyID string,
	sampleLimit int,
	productScope RowScope,
) (int64, []map[string]any, error) {
	empty := make([]map[string]any, 0)
	if err := productScope.Validate(); err != nil {
		return 0, empty, err
	}
	inventory, ok, err := resolve(ctx, r.lowStock)
	if err != nil || !ok {
		return 0, empty, err
	}
	q := plugincaps.LowStockQuery{TenantID: tenantID, CompanyID: companyID, SampleLimit: sampleLimit}
	if len(productScope) > 0 {
		catalog, ok, err := resolve(ctx, r.products)
		if err != nil || !ok {
			return 0, empty, err
		}
		if q.ProductIDs, err = catalog.ProductIDsInScope(ctx, tenantID, companyID, productScope); err != nil {
			return 0, empty, err
		}
		q.Restricted = true
	}
	return inventory.LowStockCountAndSample(ctx, q)
}

// SalesTotals is the window's sales count and takings and the refunds of its
// returns (the same sales and returns every revenue figure reads).
func (r *PortReader) SalesTotals(ctx context.Context, w SalesWindow) (types.ShopSalesTotals, error) {
	if err := w.Scope.Validate(); err != nil {
		return types.ShopSalesTotals{}, err
	}
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil {
		return types.ShopSalesTotals{}, err
	}
	if !ok {
		return types.ShopSalesTotals{}, plugincaps.ErrCapabilityUnavailable
	}
	totals, err := sales.WindowTotals(ctx, w)
	return types.ShopSalesTotals(totals), err
}

// OpenInvoices counts the company's issued sales invoices with money still
// owed, the amount owed in the company's base currency and how many are past
// due.
func (r *PortReader) OpenInvoices(ctx context.Context, tenantID, companyID string, scope RowScope) (types.ShopOpenInvoices, error) {
	if err := scope.Validate(); err != nil {
		return types.ShopOpenInvoices{}, err
	}
	finance, ok, err := resolve(ctx, r.finance)
	if err != nil {
		return types.ShopOpenInvoices{}, err
	}
	if !ok {
		return types.ShopOpenInvoices{}, plugincaps.ErrCapabilityUnavailable
	}
	open, err := finance.OpenSalesInvoices(ctx, tenantID, companyID, scope)
	return types.ShopOpenInvoices(open), err
}

// RecentActivity is the company's latest sales (POS) and invoices raised
// outside the POS, newest first. Each owner hands over only its own newest
// limit rows; the newest limit of both are kept (a sale before an invoice of
// the same moment).
func (r *PortReader) RecentActivity(
	ctx context.Context,
	tenantID, companyID string,
	saleScope, invoiceScope RowScope,
	limit int,
) ([]types.ShopActivity, error) {
	out := []types.ShopActivity{}
	if err := saleScope.Validate(); err != nil {
		return out, err
	}
	if err := invoiceScope.Validate(); err != nil {
		return out, err
	}
	if limit <= 0 {
		limit = 10
	}
	var docs []plugincaps.RecentDocument
	sales, ok, err := resolve(ctx, r.sales)
	if err != nil {
		return out, err
	}
	if ok {
		recent, err := sales.RecentSales(ctx, tenantID, companyID, saleScope, limit)
		if err != nil {
			return out, err
		}
		docs = append(docs, recent...)
	}
	finance, ok, err := resolve(ctx, r.finance)
	if err != nil {
		return out, err
	}
	if ok {
		recent, err := finance.RecentSalesInvoices(ctx, tenantID, companyID, invoiceScope, limit)
		if err != nil {
			return out, err
		}
		docs = append(docs, recent...)
	}
	sort.SliceStable(docs, func(i, j int) bool { return docs[i].Date.After(docs[j].Date) })
	if len(docs) > limit {
		docs = docs[:limit]
	}
	for _, d := range docs {
		out = append(out, types.ShopActivity(d))
	}
	return out, nil
}
