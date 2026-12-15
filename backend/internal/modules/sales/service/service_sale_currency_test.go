package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// currencyTestService seeds a product, a warehouse and the company's supported
// company base currency (USD) so ProcessSaleTransaction exercises the B-023
// server-side currency guard.
func currencyTestService(t *testing.T) (*DefaultService, context.Context) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	seedTestSession(mock, "tenant-test", "company-test")
	mock.Seed("Product", map[string]any{
		"id": "prod-cur", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Item", "price": 100.0, "sku": "CUR1", "allow_negative_stock": true,
		"track_inventory": false,
	})
	mock.Seed("Warehouse", map[string]any{
		"id": "wh-cur", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})

	svc, ok := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock),
		Registry: func() pluginkit.ServiceRegistry {
			r := salesTestRegistry(crud.NewCRUDPort(mock))
			return r
		}(),
		EventBus: events.NewBus(),
		TxMgr:    testutil.NoOpTxManager{},
	}), newMockSaleStore(mock)).(*DefaultService)
	if !ok {
		t.Fatal("NewService did not return *DefaultService")
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})
	registerSaleTaxCaps(svc, crud.NewCRUDPort(mock))
	return svc, ctx
}

func currencySaleReq(id, currency string) types.ProcessSaleRequest {
	return types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items: []types.ProcessSaleItem{
			{
				ProductID: "prod-cur",
				Quantity:  1.0,
				UnitPrice: decimal.NewFromFloat(100.0),
				LineTotal: decimal.NewFromFloat(100.0),
			},
		},
		Subtotal:      decimal.NewFromFloat(100.0),
		Total:         decimal.NewFromFloat(100.0),
		PaymentMethod: "cash",
		WarehouseID:   "wh-cur",
		Currency:      currency,
	}
}

// TestProcessSaleCurrencyIsBase: checkout prices from the catalog (base
// currency), so a sale is labelled with the company base currency and a
// different client label is refused.
func TestProcessSaleCurrencyIsBase(t *testing.T) {
	cases := []struct {
		name, client, want string
	}{
		{"absent label is the base currency", "", "USD"},
		{"base label is kept", "usd", "USD"},
		{"catalog foreign label is refused", "EUR", ""},
		{"unknown label is refused", "XYZ", ""},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, ctx := currencyTestService(t)
			id := fmt.Sprintf("sale-c7e7b15ff-0167-5b1b-9a40-6be6b44c8cb%03d", i)
			res, err := svc.ProcessSaleTransaction(ctx, currencySaleReq(id, c.client))
			if c.want == "" {
				if apperr.HTTPStatus(err) != 422 {
					t.Fatalf("want 422, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("sale refused: %v", err)
			}
			if res.Sale == nil || res.Sale.Currency != c.want {
				t.Fatalf("currency = %+v, want %s", res.Sale, c.want)
			}
		})
	}
}
