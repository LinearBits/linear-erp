package service

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestProcessSaleTransaction_CurrencyMinorUnits(t *testing.T) {
	for _, tc := range []struct {
		currency, price, received, change string
	}{
		{"JPY", "123", "200", "77"},
		{"EGP", "1.23", "2", "0.77"},
		{"KWD", "1.234", "2", "0.766"},
	} {
		t.Run(tc.currency, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedTestSession(repo, "tenant-test", "company-test")
			repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "currency": tc.currency})
			repo.Seed("Product", map[string]any{
				"id": "currency-product", "tenant_id": "tenant-test", "company_id": "company-test",
				"name": "Currency product", "price": decimal.RequireFromString(tc.price).InexactFloat64(),
				"tax_rate": 0.0, "allow_negative_stock": true,
			})
			repo.Seed("Warehouse", map[string]any{
				"id": "currency-warehouse", "tenant_id": "tenant-test", "company_id": "company-test", "status": "active",
			})
			port := crud.NewCRUDPort(repo)
			svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{
				CRUD: port, Registry: salesTestRegistry(port), TxMgr: testutil.NoOpTxManager{},
			}), newMockSaleStore(repo))
			ctx := tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
			})
			registerSaleTaxCaps(svc, port)
			price := decimal.RequireFromString(tc.price)
			res, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
				SessionID: testSessionID, IdempotencyKey: testSaleKey(), Currency: tc.currency,
				Items:    []types.ProcessSaleItem{{ProductID: "currency-product", Quantity: 1, UnitPrice: price}},
				Subtotal: price, Total: price, PaymentMethod: "cash",
				AmountReceived: decimal.RequireFromString(tc.received), WarehouseID: "currency-warehouse",
			})
			if err != nil {
				t.Fatal(err)
			}
			if res.Sale == nil || res.Sale.Currency != tc.currency || !decimal.NewFromFloat(res.Sale.Total).Equal(price) || !decimal.NewFromFloat(res.Sale.ChangeGiven).Equal(decimal.RequireFromString(tc.change)) {
				t.Fatalf("sale lost %s precision: %+v", tc.currency, res.Sale)
			}
			payments, _, err := repo.List(ctx, "Payment", map[string]any{"reference_id": res.SaleID}, 10, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(payments) != 1 || payments[0]["currency"] != tc.currency || payments[0]["amount"] != price.InexactFloat64() {
				t.Fatalf("payment lost %s precision: %+v", tc.currency, payments)
			}
		})
	}
}

func TestResolveSaleTenders_ThreeDecimalCashCoverage(t *testing.T) {
	p := saleParams{Currency: "KWD", Total: decimal.RequireFromString("1.234"), PaymentMethod: "cash", AmountReceived: decimal.RequireFromString("1.235")}
	got, err := resolveSaleTenders(p, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !got.ChangeGiven.Equal(decimal.RequireFromString("0.001")) || !got.CashNet.Equal(p.Total) || len(got.Tenders) != 1 || !got.Tenders[0].Amount.Equal(p.Total) {
		t.Fatalf("three-decimal tender lost a minor unit: %+v", got)
	}
	p.AmountReceived = decimal.RequireFromString("1.233")
	if _, err := resolveSaleTenders(p, 0); err == nil {
		t.Fatal("cash short by one KWD minor unit must be rejected")
	}
}
