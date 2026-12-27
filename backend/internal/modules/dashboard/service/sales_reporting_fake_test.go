package service

import (
	"context"
	"errors"
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// memSalesReporting answers sales.reporting from in-memory sales, honouring
// a created_by scope the way the sales module's SQL does, and records every
// window it is asked about. fail makes every call fail after recording it.
type memSalesReporting struct {
	mu      sync.Mutex
	sales   []map[string]any
	windows []plugincaps.SalesWindow
	fail    bool
}

func newMemSalesReporting() *memSalesReporting {
	return &memSalesReporting{sales: []map[string]any{row("u-own", 100), row("u-other", 50), row("u-own", 25)}}
}

var errRecorded = errors.New("recorded")

func (m *memSalesReporting) record(w plugincaps.SalesWindow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.windows = append(m.windows, w)
	if m.fail {
		return errRecorded
	}
	return nil
}

func (m *memSalesReporting) recorded() []plugincaps.SalesWindow {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]plugincaps.SalesWindow(nil), m.windows...)
}

func (m *memSalesReporting) DailyRevenue(_ context.Context, w plugincaps.SalesWindow) ([]plugincaps.SalesDayRevenue, error) {
	if err := m.record(w); err != nil {
		return nil, err
	}
	var total float64
	var orders int64
	for _, s := range m.sales {
		if owner, scoped := w.Scope["created_by"]; !scoped || s["created_by"] == owner {
			total += s["total"].(float64)
			orders++
		}
	}
	if orders == 0 {
		return []plugincaps.SalesDayRevenue{}, nil
	}
	return []plugincaps.SalesDayRevenue{{Date: "2026-09-25", Sales: total, Net: total, Transactions: orders}}, nil
}

func (m *memSalesReporting) HourlyRevenue(_ context.Context, w plugincaps.SalesWindow) ([]plugincaps.SalesHourRevenue, error) {
	return []plugincaps.SalesHourRevenue{}, m.record(w)
}

func (m *memSalesReporting) WeeklyRevenue(_ context.Context, w plugincaps.SalesWindow) ([]plugincaps.SalesWeekRevenue, error) {
	return []plugincaps.SalesWeekRevenue{}, m.record(w)
}

func (m *memSalesReporting) RevenueByLocation(_ context.Context, w plugincaps.SalesWindow) ([]plugincaps.LocationRevenue, error) {
	return []plugincaps.LocationRevenue{}, m.record(w)
}

func (m *memSalesReporting) RevenueByRegister(_ context.Context, w plugincaps.SalesWindow) ([]plugincaps.RegisterRevenue, error) {
	return []plugincaps.RegisterRevenue{}, m.record(w)
}

func (m *memSalesReporting) RevenueByCashier(_ context.Context, w plugincaps.SalesWindow) ([]plugincaps.CashierRevenue, error) {
	return []plugincaps.CashierRevenue{}, m.record(w)
}

func (m *memSalesReporting) RevenueByProduct(_ context.Context, w plugincaps.SalesWindow, _ int) ([]plugincaps.ProductRevenue, error) {
	return []plugincaps.ProductRevenue{}, m.record(w)
}

func (m *memSalesReporting) RevenueByCategory(_ context.Context, w plugincaps.SalesWindow) ([]plugincaps.CategoryRevenue, error) {
	return []plugincaps.CategoryRevenue{}, m.record(w)
}

func (m *memSalesReporting) WindowTotals(ctx context.Context, w plugincaps.SalesWindow) (plugincaps.SalesWindowTotals, error) {
	daily, err := m.DailyRevenue(ctx, w)
	var out plugincaps.SalesWindowTotals
	for _, d := range daily {
		out.Count, out.Total, out.Net = out.Count+d.Transactions, out.Total+d.Sales, out.Net+d.Net
	}
	return out, err
}

func (m *memSalesReporting) RevenueBySaleField(_ context.Context, w plugincaps.SalesWindow, _ string, _ int) ([]plugincaps.SaleFieldRevenue, error) {
	return []plugincaps.SaleFieldRevenue{}, m.record(w)
}

func (m *memSalesReporting) WindowDocumentIDs(_ context.Context, w plugincaps.SalesWindow) ([]string, []string, error) {
	return nil, nil, m.record(w)
}

func (m *memSalesReporting) RecentSales(context.Context, string, string, plugincaps.RowScope, int) ([]plugincaps.RecentDocument, error) {
	return nil, nil
}

func (m *memSalesReporting) PurchasesByCustomer(context.Context, plugincaps.SalesWindow, int) ([]plugincaps.CustomerPurchases, error) {
	return nil, nil
}

func (m *memSalesReporting) ReturnNumbers(context.Context, string, []string) (map[string]string, error) {
	return map[string]string{}, nil
}

var _ plugincaps.SalesReportingPort = (*memSalesReporting)(nil)
