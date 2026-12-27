package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// fakeSales is sales.reporting with fixed answers; it records the windows.
type fakeSales struct {
	plugincaps.SalesReportingPort
	windows   []plugincaps.SalesWindow
	saleIDs   []string
	returnIDs []string
	recent    []plugincaps.RecentDocument
}

func (f *fakeSales) DailyRevenue(_ context.Context, w plugincaps.SalesWindow) ([]plugincaps.SalesDayRevenue, error) {
	f.windows = append(f.windows, w)
	return []plugincaps.SalesDayRevenue{{Date: "2026-01-02", Sales: 75, Returns: 20, Net: 55, Transactions: 1, ReturnCount: 1}}, nil
}

func (f *fakeSales) WindowDocumentIDs(_ context.Context, w plugincaps.SalesWindow) ([]string, []string, error) {
	f.windows = append(f.windows, w)
	return f.saleIDs, f.returnIDs, nil
}

func (f *fakeSales) WindowTotals(_ context.Context, w plugincaps.SalesWindow) (plugincaps.SalesWindowTotals, error) {
	f.windows = append(f.windows, w)
	return plugincaps.SalesWindowTotals{Count: 3, Total: 125, ReturnCount: 1, Returns: 15, Net: 110}, nil
}

func (f *fakeSales) RecentSales(context.Context, string, string, plugincaps.RowScope, int) ([]plugincaps.RecentDocument, error) {
	return f.recent, nil
}

// fakeFinance is finance.documents with fixed answers; it records the ids
// it was asked about.
type fakeFinance struct {
	plugincaps.FinanceDocumentsPort
	saleIDs, returnIDs []string
	recent             []plugincaps.RecentDocument
}

func (f *fakeFinance) TenderRevenue(_ context.Context, _, _ string, saleIDs, returnIDs []string) ([]plugincaps.TenderRevenue, error) {
	f.saleIDs, f.returnIDs = saleIDs, returnIDs
	return []plugincaps.TenderRevenue{{Method: "cash", Taken: 100, Refunded: 10, Net: 90}}, nil
}

func (f *fakeFinance) OpenSalesInvoices(context.Context, string, string, plugincaps.RowScope) (plugincaps.OpenInvoiceSummary, error) {
	return plugincaps.OpenInvoiceSummary{Count: 3, Amount: 650, Overdue: 1}, nil
}

func (f *fakeFinance) RecentSalesInvoices(context.Context, string, string, plugincaps.RowScope, int) ([]plugincaps.RecentDocument, error) {
	return f.recent, nil
}

type fakeLowStock struct{ queries []plugincaps.LowStockQuery }

func (f *fakeLowStock) LowStockCountAndSample(_ context.Context, q plugincaps.LowStockQuery) (int64, []map[string]any, error) {
	f.queries = append(f.queries, q)
	return 1, []map[string]any{{"id": "p-low"}}, nil
}

type fakeProducts struct {
	plugincaps.CatalogProductReadsPort
	scopes []plugincaps.RowScope
	ids    []string
}

func (f *fakeProducts) ProductIDsInScope(_ context.Context, _, _ string, scope plugincaps.RowScope) ([]string, error) {
	f.scopes = append(f.scopes, scope)
	return f.ids, nil
}

func TestPortReader_UnavailableOwnersReadEmpty(t *testing.T) {
	ctx := context.Background()
	r := NewPortReaderFrom(nil, nil, nil, nil)
	w := SalesWindow{TenantID: "t1", CompanyID: "c1"}
	if daily, err := r.DailyRevenue(ctx, w); err != nil || daily == nil || len(daily) != 0 {
		t.Fatalf("daily = %v, %v; want empty", daily, err)
	}
	if tenders, err := r.RevenueByTender(ctx, w); err != nil || tenders == nil || len(tenders) != 0 {
		t.Fatalf("tenders = %v, %v; want empty", tenders, err)
	}
	if cashiers, err := r.RevenueByCashier(ctx, w); err != nil || len(cashiers) != 0 {
		t.Fatalf("cashiers = %v, %v; want empty", cashiers, err)
	}
	if products, err := r.RevenueByProduct(ctx, w, 5); err != nil || len(products) != 0 {
		t.Fatalf("products = %v, %v; want empty", products, err)
	}
	if categories, err := r.RevenueByCategory(ctx, w); err != nil || len(categories) != 0 {
		t.Fatalf("categories = %v, %v; want empty", categories, err)
	}
	if n, sample, err := r.LowStockCountAndSample(ctx, "t1", "c1", 5, nil); err != nil || n != 0 || sample == nil || len(sample) != 0 {
		t.Fatalf("low stock = %d %v, %v; want none", n, sample, err)
	}
	if recent, err := r.RecentActivity(ctx, "t1", "c1", nil, nil, 10); err != nil || recent == nil || len(recent) != 0 {
		t.Fatalf("recent = %v, %v; want empty", recent, err)
	}
	// A tile that is only the unavailable figure is left out, not zeroed.
	if _, err := r.SalesTotals(ctx, w); !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("sales totals err = %v, want ErrCapabilityUnavailable", err)
	}
	if _, err := r.OpenInvoices(ctx, "t1", "c1", nil); !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("open invoices err = %v, want ErrCapabilityUnavailable", err)
	}
	// Tenders need both owners: sales picks the documents, finance the tenders.
	sales := &fakeSales{saleIDs: []string{"s1"}}
	if tenders, err := NewPortReaderFrom(sales, nil, nil, nil).RevenueByTender(ctx, w); err != nil || len(tenders) != 0 {
		t.Fatalf("tenders without finance = %v, %v; want empty", tenders, err)
	}
}

func TestPortReader_RegistryWithoutProvidersIsUnavailable(t *testing.T) {
	r := NewPortReader(nil)
	if daily, err := r.DailyRevenue(context.Background(), SalesWindow{}); err != nil || len(daily) != 0 {
		t.Fatalf("daily = %v, %v; want empty", daily, err)
	}
}

func TestPortReader_RejectsUnsupportedScopeBeforeResolving(t *testing.T) {
	ctx := context.Background()
	r := NewPortReaderFrom(nil, nil, nil, nil)
	bad := RowScope{"1bad": "x"}
	w := SalesWindow{TenantID: "t1", CompanyID: "c1", Scope: bad}
	if _, err := r.DailyRevenue(ctx, w); !errors.Is(err, ErrUnsupportedRowScope) {
		t.Fatalf("revenue err = %v", err)
	}
	if _, err := r.RevenueByProduct(ctx, w, 5); !errors.Is(err, ErrUnsupportedRowScope) {
		t.Fatalf("top products err = %v", err)
	}
	if _, _, err := r.LowStockCountAndSample(ctx, "t1", "c1", 5, bad); !errors.Is(err, ErrUnsupportedRowScope) {
		t.Fatalf("low stock err = %v", err)
	}
	if _, err := r.RecentActivity(ctx, "t1", "c1", nil, bad, 5); !errors.Is(err, ErrUnsupportedRowScope) {
		t.Fatalf("recent err = %v", err)
	}
}

func TestPortReader_ForwardsWindowAndConverts(t *testing.T) {
	sales := &fakeSales{}
	r := NewPortReaderFrom(sales, nil, nil, nil)
	w := SalesWindow{TenantID: "t1", CompanyID: "c1", Start: time.Unix(0, 0), End: time.Unix(60, 0), TZ: "Africa/Cairo", Scope: RowScope{"created_by": "u-own"}}
	daily, err := r.DailyRevenue(context.Background(), w)
	if err != nil || len(daily) != 1 || daily[0].Net != 55 || daily[0].ReturnCount != 1 {
		t.Fatalf("daily = %+v, %v", daily, err)
	}
	if len(sales.windows) != 1 || !reflect.DeepEqual(sales.windows[0], w) {
		t.Fatalf("window sent to sales = %+v, want %+v", sales.windows, w)
	}
	totals, err := r.SalesTotals(context.Background(), w)
	if err != nil || totals.Count != 3 || totals.Net != 110 {
		t.Fatalf("totals = %+v, %v", totals, err)
	}
}

// Finance sums the tenders of exactly the sales and returns the sales module
// counted in the window.
func TestPortReader_TendersOfTheWindowsDocuments(t *testing.T) {
	sales := &fakeSales{saleIDs: []string{"s1", "s2"}, returnIDs: []string{"r1"}}
	finance := &fakeFinance{}
	out, err := NewPortReaderFrom(sales, finance, nil, nil).RevenueByTender(context.Background(), SalesWindow{TenantID: "t1", CompanyID: "c1"})
	if err != nil || len(out) != 1 || out[0].Method != "cash" || out[0].Net != 90 {
		t.Fatalf("tenders = %+v, %v", out, err)
	}
	if !reflect.DeepEqual(finance.saleIDs, sales.saleIDs) || !reflect.DeepEqual(finance.returnIDs, sales.returnIDs) {
		t.Fatalf("finance asked about %v/%v, want %v/%v", finance.saleIDs, finance.returnIDs, sales.saleIDs, sales.returnIDs)
	}
}

type chunkRecordingFinance struct {
	fakeFinance
	calls int
}

func (c *chunkRecordingFinance) TenderRevenue(_ context.Context, _, _ string, saleIDs, returnIDs []string) ([]plugincaps.TenderRevenue, error) {
	c.calls++
	if len(saleIDs) > tenderPortChunkSize || len(returnIDs) > tenderPortChunkSize {
		return nil, errors.New("chunk size exceeded")
	}
	return []plugincaps.TenderRevenue{
		{Method: "card", Taken: float64(len(saleIDs)), Refunded: float64(len(returnIDs)), Net: float64(len(saleIDs) - len(returnIDs))},
	}, nil
}

func TestPortReader_RevenueByTenderChunksLargeIDLists(t *testing.T) {
	saleIDs := make([]string, tenderPortChunkSize*2+5)
	returnIDs := make([]string, tenderPortChunkSize+3)
	for i := range saleIDs {
		saleIDs[i] = "s"
	}
	for i := range returnIDs {
		returnIDs[i] = "r"
	}
	sales := &fakeSales{saleIDs: saleIDs, returnIDs: returnIDs}
	finance := &chunkRecordingFinance{}
	out, err := NewPortReaderFrom(sales, finance, nil, nil).RevenueByTender(context.Background(), SalesWindow{TenantID: "t1", CompanyID: "c1"})
	if err != nil {
		t.Fatalf("RevenueByTender: %v", err)
	}
	if finance.calls != 3 {
		t.Fatalf("expected 3 chunked calls, got %d", finance.calls)
	}
	if len(out) != 1 || out[0].Taken != float64(len(saleIDs)) || out[0].Refunded != float64(len(returnIDs)) {
		t.Fatalf("merged totals = %+v", out)
	}
}

// A document of any day of a long window is counted once.
func TestPortReader_RevenueByTenderCoversALongWindowInParts(t *testing.T) {
	sales := &fakeSales{saleIDs: []string{"s"}, returnIDs: []string{"r"}}
	start, end := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	out, err := NewPortReaderFrom(sales, &chunkRecordingFinance{}, nil, nil).RevenueByTender(context.Background(),
		SalesWindow{TenantID: "t1", CompanyID: "c1", Start: start, End: end})
	if err != nil {
		t.Fatal(err)
	}
	next := start
	for _, w := range sales.windows {
		if !w.Start.Equal(next) || !w.End.After(w.Start) || w.End.Sub(w.Start) > tenderWindowPart {
			t.Fatalf("part %v..%v does not follow %v", w.Start, w.End, next)
		}
		next = w.End
	}
	if !next.Equal(end) || len(sales.windows) != 36 || len(out) != 1 || out[0].Taken != 36 || out[0].Refunded != 36 {
		t.Fatalf("%d parts up to %v, tenders %+v", len(sales.windows), next, out)
	}
}

func TestPortReader_RecentActivityMergesNewestFirst(t *testing.T) {
	at := func(m int) time.Time { return time.Date(2026, 9, 1, 12, m, 0, 0, time.UTC) }
	sales := &fakeSales{recent: []plugincaps.RecentDocument{
		{Kind: "sale", Number: "S-3", Date: at(30)}, {Kind: "sale", Number: "S-2", Date: at(20)}, {Kind: "sale", Number: "S-1", Date: at(5)},
	}}
	finance := &fakeFinance{recent: []plugincaps.RecentDocument{
		{Kind: "invoice", Number: "INV-2", Date: at(20)}, {Kind: "invoice", Number: "INV-1", Date: at(10)},
	}}
	r := NewPortReaderFrom(sales, finance, nil, nil)
	got, err := r.RecentActivity(context.Background(), "t1", "c1", nil, nil, 4)
	if err != nil {
		t.Fatal(err)
	}
	var numbers []string
	for _, a := range got {
		numbers = append(numbers, a.Kind+":"+a.Number)
	}
	want := []string{"sale:S-3", "sale:S-2", "invoice:INV-2", "invoice:INV-1"}
	if !reflect.DeepEqual(numbers, want) {
		t.Fatalf("recent = %v, want %v", numbers, want)
	}
	// Without finance the sales are still listed.
	got, err = NewPortReaderFrom(sales, nil, nil, nil).RecentActivity(context.Background(), "t1", "c1", nil, nil, 10)
	if err != nil || len(got) != 3 {
		t.Fatalf("recent without finance = %+v, %v", got, err)
	}
}

func TestPortReader_LowStockNarrowedToTheCallersProducts(t *testing.T) {
	ctx := context.Background()
	inventory := &fakeLowStock{}
	products := &fakeProducts{ids: []string{"p1", "p2"}}
	r := NewPortReaderFrom(nil, nil, inventory, products)

	if n, _, err := r.LowStockCountAndSample(ctx, "t1", "c1", 5, nil); err != nil || n != 1 {
		t.Fatalf("company-wide = %d, %v", n, err)
	}
	if q := inventory.queries[0]; q.Restricted || q.ProductIDs != nil || q.SampleLimit != 5 || q.TenantID != "t1" || q.CompanyID != "c1" {
		t.Fatalf("company-wide query = %+v, want every product", q)
	}
	own := RowScope{"created_by": "u-own"}
	if _, _, err := r.LowStockCountAndSample(ctx, "t1", "c1", 5, own); err != nil {
		t.Fatal(err)
	}
	if q := inventory.queries[1]; !q.Restricted || !reflect.DeepEqual(q.ProductIDs, products.ids) {
		t.Fatalf("scoped query = %+v, want the catalog's %v", q, products.ids)
	}
	if !reflect.DeepEqual(products.scopes, []plugincaps.RowScope{own}) {
		t.Fatalf("catalog scopes = %v", products.scopes)
	}
	// A scoped caller sees nothing when the catalog cannot name their products.
	noCatalog := NewPortReaderFrom(nil, nil, inventory, nil)
	if n, sample, err := noCatalog.LowStockCountAndSample(ctx, "t1", "c1", 5, own); err != nil || n != 0 || len(sample) != 0 || len(inventory.queries) != 2 {
		t.Fatalf("scoped without catalog = %d %v, %v (queries %d)", n, sample, err, len(inventory.queries))
	}
}
