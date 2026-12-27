package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// purchasesPort serves the sales module's purchases per customer and records
// the window it was asked for.
type purchasesPort struct {
	plugincaps.SalesReportingPort
	rows   []plugincaps.CustomerPurchases
	window plugincaps.SalesWindow
	limit  int
}

func (p *purchasesPort) PurchasesByCustomer(_ context.Context, w plugincaps.SalesWindow, limit int) ([]plugincaps.CustomerPurchases, error) {
	p.window, p.limit = w, limit
	return p.rows, nil
}

type financeDocsPort struct {
	plugincaps.FinanceDocumentsPort
	rows   []plugincaps.CustomerPurchases
	window plugincaps.SalesWindow
}

func (p *financeDocsPort) InvoicedByCustomer(_ context.Context, w plugincaps.SalesWindow) ([]plugincaps.CustomerPurchases, error) {
	p.window = w
	return p.rows, nil
}

type failingCustomerListCRUD struct {
	plugincaps.CRUDPort
}

func (c failingCustomerListCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "Customer" {
		return nil, 0, errors.New("db timeout")
	}
	return c.CRUDPort.List(ctx, entity, filters, limit, offset)
}

// ownScope answers the data-scope question for a role limited to its own records.
type ownScope struct{ plugincaps.AuthorizationPort }

func (ownScope) DataScopeType(context.Context, string) string { return "own" }

// readsCustomers lets the caller read every customer field.
type readsCustomers struct{ authztest.DenyAll }

func (readsCustomers) StripReadRestrictedFields(_ context.Context, _ string, row map[string]any) map[string]any {
	return row
}

// hidesContact hides a customer's email and phone from the caller.
type hidesContact struct{ authztest.DenyAll }

func (hidesContact) StripReadRestrictedFields(_ context.Context, _ string, row map[string]any) map[string]any {
	delete(row, "email")
	delete(row, "phone")
	return row
}

func insightsFixture(t *testing.T, port *purchasesPort) (*Insights, context.Context) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "Africa/Cairo"})
	repo.Seed("Customer",
		map[string]any{"id": "champion", "tenant_id": "t1", "company_id": "c1", "full_name": " Amira Hassan ", "email": "amira@example.com", "phone": "+201000000001"},
		map[string]any{"id": "slipping", "tenant_id": "t1", "company_id": "c1", "full_name": "Basil Nour"},
	)
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, readsCustomers{})
	if port != nil {
		reg.Register(plugincaps.CapSalesReporting, plugincaps.SalesReportingPort(port))
	}
	svc := NewInsights(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Registry: reg,
		// 23:30 UTC on 30 November is already 1 December in Cairo.
		Clock: pluginkit.FixedClock{Fixed: time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC)},
	}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	return svc, ctx
}

func TestGetCustomerInsights(t *testing.T) {
	port := &purchasesPort{rows: []plugincaps.CustomerPurchases{
		{CustomerID: "champion", Orders: 12, Spent: 6000, First: isoDate("2025-12-20"), Last: isoDate("2026-11-25")},
		{CustomerID: "slipping", Orders: 6, Spent: 3000, First: isoDate("2026-02-01"), Last: isoDate("2026-07-30")},
		{CustomerID: "deleted", Orders: 1, Spent: 40, First: isoDate("2026-01-05"), Last: isoDate("2026-01-05")},
	}}
	svc, ctx := insightsFixture(t, port)

	got, err := svc.GetCustomerInsights(ctx, CustomerInsightsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	// The window is the company's last 365 calendar days, today included.
	if got.AsOf != "2026-12-01" || got.Days != 365 || port.window.TZ != "Africa/Cairo" ||
		port.window.TenantID != "t1" || port.window.CompanyID != "c1" || port.limit != maxScoredCustomers+1 {
		t.Fatalf("insights as of %s over %d days, window %+v, limit %d", got.AsOf, got.Days, port.window, port.limit)
	}
	cairo, _ := time.LoadLocation("Africa/Cairo")
	if !port.window.Start.Equal(time.Date(2025, 12, 2, 0, 0, 0, 0, cairo)) || !port.window.End.Equal(time.Date(2026, 12, 2, 0, 0, 0, 0, cairo)) {
		t.Fatalf("window = %s to %s, want 2 December 2025 to the end of 1 December 2026 in Cairo", port.window.Start, port.window.End)
	}
	if got.Summary.Customers != 3 || got.Summary.Spent != 9040 || got.Truncated {
		t.Fatalf("summary = %+v", got.Summary)
	}
	if len(got.Best) != 1 || got.Best[0].CustomerID != "champion" || got.Best[0].Name != "Amira Hassan" ||
		got.Best[0].Email != "amira@example.com" || got.Best[0].Segment != SegmentChampions {
		t.Fatalf("best = %+v", got.Best)
	}
	// The two who stopped buying, the bigger spender first; a customer deleted
	// since keeps their figures without a name.
	if len(got.WinBack) != 2 || got.WinBack[0].CustomerID != "slipping" || got.WinBack[0].Name != "Basil Nour" ||
		got.WinBack[0].ChurnRisk != RiskHigh || got.WinBack[1].CustomerID != "deleted" || got.WinBack[1].Name != "" {
		t.Fatalf("win back = %+v", got.WinBack)
	}

	short, err := svc.GetCustomerInsights(ctx, CustomerInsightsRequest{Days: 90, Limit: 1})
	if err != nil || short.Days != 90 || len(short.WinBack) != 1 {
		t.Fatalf("90 days, one row = %+v, %v", short, err)
	}
	if !port.window.Start.Equal(time.Date(2026, 9, 3, 0, 0, 0, 0, cairo)) {
		t.Fatalf("90-day window starts %s", port.window.Start)
	}
}

func TestGetCustomerInsights_Refusals(t *testing.T) {
	svc, ctx := insightsFixture(t, &purchasesPort{})
	for name, req := range map[string]CustomerInsightsRequest{
		"a week":           {Days: 7},
		"three years":      {Days: 1095},
		"a negative limit": {Limit: -1},
		"too many rows":    {Limit: 101},
	} {
		if _, err := svc.GetCustomerInsights(ctx, req); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
			t.Errorf("%s: err = %v, want a validation error", name, err)
		}
	}
	if _, err := svc.GetCustomerInsights(context.Background(), CustomerInsightsRequest{}); err == nil {
		t.Error("a call without a company must be refused")
	}

	// Without the sales module there is nothing to score.
	noSales, ctx2 := insightsFixture(t, nil)
	if _, err := noSales.GetCustomerInsights(ctx2, CustomerInsightsRequest{}); apperr.HTTPStatus(err) != http.StatusServiceUnavailable {
		t.Errorf("without sales: err = %v, want service unavailable", err)
	}

	// A role limited to its own records does not see the whole base.
	svc.authz = ownScope{}
	if _, err := svc.GetCustomerInsights(ctx, CustomerInsightsRequest{}); apperr.HTTPStatus(err) != http.StatusForbidden {
		t.Errorf("own-records role: err = %v, want forbidden", err)
	}
}

func TestCustomerInsightsFunction(t *testing.T) {
	svc, ctx := insightsFixture(t, &purchasesPort{})
	reg := functions.NewRegistry()
	RegisterInsightFunctions(reg, svc)
	perm, _ := reg.GetPermission("getCustomerInsights")
	if perm.Resource != "customer" || perm.Action != "view" || !reg.IsReadOnly("getCustomerInsights") {
		t.Fatalf("getCustomerInsights = %+v read-only %v", perm, reg.IsReadOnly("getCustomerInsights"))
	}
	raw, _ := json.Marshal(map[string]any{"days": 180})
	out, err := reg.Dispatch(ctx, "getCustomerInsights", raw)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := out.(*CustomerInsights); !ok || got.Days != 180 || got.Best == nil || got.WinBack == nil || len(got.Summary.Segments) != len(ValueSegments) {
		t.Fatalf("dispatch = %#v", out)
	}
	raw, _ = json.Marshal(map[string]any{"segment": "champions"})
	if _, err := reg.Dispatch(ctx, "getCustomerInsights", raw); apperr.HTTPStatus(err) != http.StatusBadRequest {
		t.Fatalf("unknown field: err = %v, want a bad request", err)
	}
}

// A role that may not read customers' email or phone does not get them
// through the insights lists either.
func TestGetCustomerInsights_HidesContactFieldsTheRoleMayNotRead(t *testing.T) {
	port := &purchasesPort{rows: []plugincaps.CustomerPurchases{
		{CustomerID: "champion", Orders: 12, Spent: 6000, First: isoDate("2025-12-20"), Last: isoDate("2026-11-25")},
	}}
	svc, ctx := insightsFixture(t, port)
	svc.authz = hidesContact{}
	got, err := svc.GetCustomerInsights(ctx, CustomerInsightsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Best) != 1 || got.Best[0].Name != "Amira Hassan" || got.Best[0].Email != "" || got.Best[0].Phone != "" {
		t.Fatalf("best = %+v, want the name without email or phone", got.Best)
	}
}

func TestGetCustomerInsights_IncludesInvoicedOnlyPurchasesAndFallbackNameOnReadFailure(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "UTC"})
	repo.Seed("Customer",
		map[string]any{"id": "invoiced-only", "tenant_id": "t1", "company_id": "c1", "full_name": "Nadia Kamal"},
	)
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, readsCustomers{})
	reg.Register(plugincaps.CapSalesReporting, plugincaps.SalesReportingPort(&purchasesPort{rows: []plugincaps.CustomerPurchases{
		{CustomerID: "invoiced-only", Orders: 3, Spent: 900, First: isoDate("2026-08-01"), Last: isoDate("2026-09-01")},
	}}))
	reg.Register(plugincaps.CapFinanceDocuments, plugincaps.FinanceDocumentsPort(&financeDocsPort{rows: []plugincaps.CustomerPurchases{
		{CustomerID: "invoiced-only", Orders: 9, Spent: 5100, First: isoDate("2026-01-10"), Last: isoDate("2026-11-25")},
	}}))
	svc := NewInsights(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Registry: reg,
		Clock: pluginkit.FixedClock{Fixed: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)},
	}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	got, err := svc.GetCustomerInsights(ctx, CustomerInsightsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Best) != 1 || got.Best[0].CustomerID != "invoiced-only" || got.Best[0].Orders != 12 || got.Best[0].Spent != 6000 || got.Best[0].Name != "Nadia Kamal" {
		t.Fatalf("merged best = %+v, want orders=12 spent=6000", got.Best)
	}

	// Works even with finance documents alone (without sales reporting), and uses fallback name if customer list read fails.
	regOnlyFinance := pluginkit.NewServiceRegistry()
	regOnlyFinance.Register(plugincaps.CapAuthorization, readsCustomers{})
	regOnlyFinance.Register(plugincaps.CapFinanceDocuments, plugincaps.FinanceDocumentsPort(&financeDocsPort{rows: []plugincaps.CustomerPurchases{
		{CustomerID: "invoiced-only", Orders: 12, Spent: 6000, First: isoDate("2026-01-10"), Last: isoDate("2026-11-25")},
	}}))
	svcFallback := NewInsights(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: failingCustomerListCRUD{CRUDPort: crud.NewCRUDPort(repo)}, Registry: regOnlyFinance,
		Clock: pluginkit.FixedClock{Fixed: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)},
	}))
	fallbackGot, err := svcFallback.GetCustomerInsights(ctx, CustomerInsightsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(fallbackGot.Best) != 1 || fallbackGot.Best[0].Name != "Unnamed customer" {
		t.Fatalf("fallback name = %+v, want Unnamed customer", fallbackGot.Best)
	}
}
