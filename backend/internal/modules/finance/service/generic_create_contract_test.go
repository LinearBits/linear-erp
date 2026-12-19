package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository/repomock"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestFinanceGenericCreateContracts(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "company-1", "tenant_id": "tenant-1", "currency": "USD"})
	port := crud.NewCRUDPort(repo)
	registry := pluginkit.NewServiceRegistry()
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: registry}), repomock.NoOp{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "actor-1",
	})

	tests := []struct {
		name    string
		service crud.Service
		data    map[string]any
	}{
		{"budget", svc.Budgets(), map[string]any{"name": "Operations", "fiscal_year": "2026"}},
		{"budget_numeric_year", svc.Budgets(), map[string]any{"name": "Numeric FY", "fiscal_year": float64(2026)}},
		{"currency", svc.Currencies(), map[string]any{"code": "USD", "name": "US Dollar"}},
		{"invoice", svc.Invoices(), map[string]any{"invoice_number": "INV-1", "total": 100.0, "customer_id": "customer-1"}},
		{"payment", svc.Payments(), map[string]any{"amount": 100.0, "status": "pending", "reference_id": "invoice-1", "paid_at": "2026-09-08T10:00:00Z", "payment_type": "receipt", "customer_id": "customer-1", "currency": "EGP"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			created, err := tt.service.Create(ctx, tt.data)
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			id, _ := created["id"].(string)
			if id == "" {
				t.Fatal("expected persisted id")
			}
			fetched, err := tt.service.Get(ctx, id)
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if fetched["id"] != id {
				t.Fatalf("fetched id = %v, want %s", fetched["id"], id)
			}
			if tt.name == "budget_numeric_year" && fetched["fiscal_year"] != "2026" {
				t.Fatalf("budget fiscal_year = %#v, want \"2026\"", fetched["fiscal_year"])
			}
			if tt.name == "payment" {
				for _, field := range []string{"paid_at", "currency"} {
					if fetched[field] != tt.data[field] {
						t.Fatalf("payment %s = %v, want %v", field, fetched[field], tt.data[field])
					}
				}
				if fetched["direction"] != "in" {
					t.Fatalf("a receipt comes in, got direction %v", fetched["direction"])
				}
			}
		})
	}
}
