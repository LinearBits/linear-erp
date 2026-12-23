package service

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// taxTestService seeds a single active exclusive company tax rate (10%) and a
// product so ProcessSaleTransaction exercises the B-009 server-side tax guard.
func taxTestService(t *testing.T) (*DefaultService, context.Context) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	seedTestSession(mock, "tenant-test", "company-test")
	mock.Seed("Product", map[string]any{
		"id": "prod-tax", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Taxable", "price": 100.0, "sku": "TX1", "allow_negative_stock": true,
		"track_inventory": false,
	})
	mock.Seed("Warehouse", map[string]any{
		"id": "wh-tax", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})
	mock.Seed("TaxRule", map[string]any{
		"id": "tr-10", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "VAT", "rate": 10.0, "status": "active",
	})

	svc, ok := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock),
		Registry: salesTestRegistry(crud.NewCRUDPort(mock)),
		EventBus: events.NewBus(),
		TxMgr:    testutil.NoOpTxManager{},
	}), newMockSaleStore(mock)).(*DefaultService)
	if !ok {
		t.Fatal("NewService did not return *DefaultService")
	}

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})

	svc.deps.Registry.Register(plugincaps.CapTaxCalculation, mockTaxPort{repo: crud.NewCRUDPort(mock)})
	svc.deps.Registry.Register(plugincaps.CapWorkflow, mockWorkflowPort{})

	return svc, ctx
}

// registerSaleTaxCaps registers, on the registry svc resolves from, the ports
// ProcessSaleTransaction calls that the test registry may leave out: a tax
// engine taxing with the active TaxRule rows of repo (none seeded: no tax),
// the catalog lookup and the workflow port the post-commit trigger uses.
// Checkout fails closed without the tax engine. repo should wrap the mock the
// test seeds, e.g. crud.NewCRUDPort(repo).
func registerSaleTaxCaps(svc Service, repo plugincaps.CRUDPort) {
	reg := svc.(*DefaultService).deps.Registry
	for capability, port := range map[string]any{
		plugincaps.CapTaxCalculation: mockTaxPort{repo: repo},
		plugincaps.CapCatalogLookup:  plugincaps.NewCRUDCatalogLookup(repo),
		plugincaps.CapWorkflow:       mockWorkflowPort{},
	} {
		if !reg.Has(capability) {
			reg.Register(capability, port)
		}
	}
}

type mockTaxPort struct {
	repo plugincaps.CRUDPort
}

// rules are the active TaxRule rows: id, rate and product_category (the
// default zone's rules in the tax engine, none compound).
func (m mockTaxPort) rules(ctx context.Context) ([]map[string]any, error) {
	rows, _, err := m.repo.List(ctx, "TaxRule", map[string]any{"status": "active"}, 100, 0)
	return rows, err
}

// rulesFor mirrors the tax engine: the general rules and the category's own.
func mockRulesFor(rules []map[string]any, category string) (float64, []plugincaps.LineTaxRule) {
	var rate float64
	var out []plugincaps.LineTaxRule
	for _, r := range rules {
		c, _ := r["product_category"].(string)
		if c != "" && c != category {
			continue
		}
		rr, _ := r["rate"].(float64)
		id, _ := r["id"].(string)
		rate += rr
		out = append(out, plugincaps.LineTaxRule{RuleID: id, Rate: rr})
	}
	return rate, out
}

func (mockTaxPort) PastLineTaxes(_ context.Context, _ []plugincaps.LineTaxInput, _, _ time.Time) ([]plugincaps.PastLineTaxes, error) {
	return nil, nil
}

func (m mockTaxPort) LineTaxes(ctx context.Context, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	rules, err := m.rules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]plugincaps.LineTax, len(lines))
	for i, line := range lines {
		if line.TaxCategory == plugincaps.TaxCategoryExempt {
			continue
		}
		base := func(rate float64) float64 {
			if line.PriceIncludesTax {
				return 100 + rate
			}
			return 100
		}
		if line.TaxRate != nil {
			if *line.TaxRate > 0 {
				out[i] = plugincaps.LineTax{Tax: line.Net * *line.TaxRate / base(*line.TaxRate), Rate: *line.TaxRate}
			}
			continue
		}
		rate, applied := mockRulesFor(rules, line.TaxCategory)
		for j := range applied {
			applied[j].Tax = line.Net * applied[j].Rate / base(rate)
		}
		out[i] = plugincaps.LineTax{Tax: line.Net * rate / base(rate), Rate: rate, Rules: applied}
	}
	return out, nil
}

func (m mockTaxPort) TaxRates(ctx context.Context) (plugincaps.TaxRateTable, error) {
	rules, err := m.rules(ctx)
	if err != nil {
		return plugincaps.TaxRateTable{}, err
	}
	table := plugincaps.TaxRateTable{CategoryRates: map[string]float64{}}
	table.DefaultRate, _ = mockRulesFor(rules, "")
	for _, r := range rules {
		if c, _ := r["product_category"].(string); c != "" {
			table.CategoryRates[c], _ = mockRulesFor(rules, c)
		}
	}
	return table, nil
}
func (m mockTaxPort) EvaluateDocumentLines(ctx context.Context, input map[string]any) (map[string]any, error) {
	return nil, nil
}
func (m mockTaxPort) FinalizeDocumentTax(ctx context.Context, input map[string]any) (map[string]any, error) {
	return input, nil
}
func (m mockTaxPort) PersistTaxEntriesForOrder(_ context.Context, _, _ string, _ []map[string]any) error {
	return nil
}

func (m mockTaxPort) VoidTaxEntriesForEntity(_ context.Context, _, _, _ string) error {
	return nil
}

type mockWorkflowPort struct{}

func (m mockWorkflowPort) ExecuteByTrigger(ctx context.Context, req plugincaps.WorkflowExecutionRequest) (plugincaps.WorkflowExecutionResult, error) {
	return plugincaps.WorkflowExecutionResult{ExecutionID: "123", Queued: true}, nil
}
func (m mockWorkflowPort) GetExecutionStatus(ctx context.Context, executionID string) (map[string]any, error) {
	return nil, nil
}

func taxSaleReq(id string, tax float64) types.ProcessSaleRequest {
	return types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items: []types.ProcessSaleItem{
			{
				ProductID: "prod-tax",
				Quantity:  1.0,
				UnitPrice: decimal.NewFromFloat(100.0),
				LineTotal: decimal.NewFromFloat(100.0),
			},
		},
		Subtotal:      decimal.NewFromFloat(100.0),
		Tax:           decimal.NewFromFloat(tax),
		Total:         decimal.NewFromFloat(100.0 + tax),
		PaymentMethod: "cash",
		WarehouseID:   "wh-tax",
	}
}

// TestProcessSaleTaxValidation verifies B-009: a sale whose client-supplied tax
// does not match the company's configured exclusive rate (10% of a 100 subtotal
// = 10.00) is rejected, while a matching tax is accepted.
func TestProcessSaleTaxValidation(t *testing.T) {
	t.Run("mismatched tax is rejected", func(t *testing.T) {
		// The product has no rate of its own, so it is taxed at the company
		// default rate: exactly 10.00, neither more nor less (not 0).
		for _, tax := range []float64{11, 0, 9.5} {
			svc, ctx := taxTestService(t)
			_, err := svc.ProcessSaleTransaction(ctx, taxSaleReq("sale-tax-bad", tax))
			if err == nil {
				t.Fatalf("tax %.2f: expected mismatched tax to be rejected, got nil error", tax)
			}
			if apperr.HTTPStatus(err) != 422 {
				t.Fatalf("tax %.2f: HTTPStatus = %d, want 422; err=%v", tax, apperr.HTTPStatus(err), err)
			}
		}
	})

	t.Run("matching tax is accepted", func(t *testing.T) {
		svc, ctx := taxTestService(t)
		if _, err := svc.ProcessSaleTransaction(ctx, taxSaleReq("sale-tax-ok", 10.0)); err != nil {
			t.Fatalf("expected correct tax to be accepted, got error: %v", err)
		}
	})

	t.Run("negative tax is rejected", func(t *testing.T) {
		svc, ctx := taxTestService(t)
		_, err := svc.ProcessSaleTransaction(ctx, taxSaleReq("sale-tax-neg", -1.0))
		if err == nil {
			t.Fatal("expected negative tax to be rejected, got nil error")
		}
	})
}

// GetSaleTaxRates hands the POS the rate checkout taxes a line with no rate of
// its own at: the default, and one per category with rules of its own.
func TestGetSaleTaxRates(t *testing.T) {
	svc, ctx := taxTestService(t)
	out, err := svc.GetSaleTaxRates(ctx, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	if out["default_rate"] != 10.0 || len(out["category_rates"].(map[string]float64)) != 0 {
		t.Fatalf("single rule: %+v", out)
	}
	if out["prices_include_tax"] != false || out["currency"] != "USD" {
		t.Fatalf("pricing settings: %+v", out)
	}

	mock := testutil.NewMockEntityRepository()
	seedTestSession(mock, "tenant-test", "company-test")
	for _, r := range []map[string]any{
		{"id": "std", "rate": 14.0, "status": "active"},
		{"id": "lux", "rate": 5.0, "status": "active", "product_category": "luxury"},
	} {
		r["tenant_id"], r["company_id"] = "tenant-test", "company-test"
		mock.Seed("TaxRule", r)
	}
	svc.deps.Registry.Deregister(plugincaps.CapTaxCalculation)
	svc.deps.Registry.Register(plugincaps.CapTaxCalculation, mockTaxPort{repo: crud.NewCRUDPort(mock)})
	out, err = svc.GetSaleTaxRates(ctx, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	if cats := out["category_rates"].(map[string]float64); out["default_rate"] != 14.0 || len(cats) != 1 || cats["luxury"] != 19.0 {
		t.Fatalf("category rule: %+v", out)
	}
}

// A retry with the same idempotency key is answered with the booked sale; the
// same key with a different request is a conflict, never the old sale.
func TestProcessSaleIdempotencyKeyBindsTheRequest(t *testing.T) {
	svc, ctx := taxTestService(t)
	req := taxSaleReq("sale-idem", 10.0)
	first, err := svc.ProcessSaleTransaction(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := svc.ProcessSaleTransaction(ctx, req)
	if err != nil || !replay.WasIdempotent || replay.SaleID != first.SaleID {
		t.Fatalf("replay = %+v, %v", replay, err)
	}
	changed := req
	changed.Notes = "another sale"
	if _, err := svc.ProcessSaleTransaction(ctx, changed); !apperr.IsConflict(err) {
		t.Fatalf("changed request under the same key: err = %v, want conflict", err)
	}
}
