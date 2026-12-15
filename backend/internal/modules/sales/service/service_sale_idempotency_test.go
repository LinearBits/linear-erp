package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type leanSaleLookup struct{ plugincaps.CRUDPort }

func (p leanSaleLookup) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return []map[string]any{{"id": "sale-1", "sale_number": "INV-1", "total": 10.0}}, 1, nil
}

func TestLookupExistingSaleLoadsFieldsMissingFromListProjection(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "idempotency_key": "checkout-1",
		"request_hash": "hash-1", "sale_number": "INV-1", "total": 10.0, "currency": "USD",
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	existing, found, err := sale.LookupExistingSale(ctx, leanSaleLookup{crud.NewCRUDPort(repo)}, sale.Params{
		TenantID: "t1", CompanyID: "c1", IdempotencyKey: "checkout-1",
	})
	if err != nil || !found || existing.RequestHash != "hash-1" || existing.Currency != "USD" {
		t.Fatalf("existing sale = %+v, found=%v err=%v", existing, found, err)
	}
}

func TestSaleRequestHashIgnoresRawJSONObjectOrder(t *testing.T) {
	first := types.ProcessSaleRequest{
		IdempotencyKey: "checkout-1",
		SplitPayments:  json.RawMessage(`[{"method":"cash","amount":10}]`),
		AppliedPromos:  json.RawMessage(`[{"code":"SAVE","discount":2}]`),
		GiftCards:      json.RawMessage(`[{"card_id":"card-1","amount":100}]`),
	}
	retry := first
	retry.SplitPayments = json.RawMessage(`[{"amount":10,"method":"cash"}]`)
	retry.AppliedPromos = json.RawMessage(`[{"discount":2,"code":"SAVE"}]`)
	retry.GiftCards = json.RawMessage(`[{"amount":100,"card_id":"card-1"}]`)
	firstHash, err := sale.RequestHash(first)
	if err != nil {
		t.Fatal(err)
	}
	retryHash, err := sale.RequestHash(retry)
	if err != nil {
		t.Fatal(err)
	}
	if firstHash != retryHash {
		t.Fatal("equivalent tender and promotion JSON changed the idempotency hash")
	}
	retry.SplitPayments = json.RawMessage(`[{"amount":11,"method":"cash"}]`)
	changedHash, err := sale.RequestHash(retry)
	if err != nil {
		t.Fatal(err)
	}
	if firstHash == changedHash {
		t.Fatal("changed tender amount kept the idempotency hash")
	}
}

func TestSaleRequestHashNormalizesJSONNumbersWithoutLosingPrecision(t *testing.T) {
	first := types.ProcessSaleRequest{
		SplitPayments: json.RawMessage(`[{"method":"cash","amount":10.00}]`),
		AppliedPromos: json.RawMessage(`[{"discount":1e0}]`),
		GiftCards:     json.RawMessage(`[{"amount":1.200}]`),
	}
	retry := first
	retry.SplitPayments = json.RawMessage(`[{"method":"cash","amount":10}]`)
	retry.AppliedPromos = json.RawMessage(`[{"discount":1}]`)
	retry.GiftCards = json.RawMessage(`[{"amount":1.2}]`)
	firstHash, err := sale.RequestHash(first)
	if err != nil {
		t.Fatal(err)
	}
	retryHash, err := sale.RequestHash(retry)
	if err != nil {
		t.Fatal(err)
	}
	if firstHash != retryHash {
		t.Fatal("equivalent JSON numbers changed the checkout idempotency hash")
	}
	retry.SplitPayments = json.RawMessage(`[{"method":"cash","amount":9007199254740993}]`)
	first.SplitPayments = json.RawMessage(`[{"method":"cash","amount":9007199254740992}]`)
	firstHash, err = sale.RequestHash(first)
	if err != nil {
		t.Fatal(err)
	}
	retryHash, err = sale.RequestHash(retry)
	if err != nil {
		t.Fatal(err)
	}
	if firstHash == retryHash {
		t.Fatal("different large JSON numbers share an idempotency hash")
	}
}

func TestSaleRequestHashTreatsNullRawFieldsAsAbsent(t *testing.T) {
	omitted := types.ProcessSaleRequest{}
	explicitNull := types.ProcessSaleRequest{
		SplitPayments: json.RawMessage(`null`),
		AppliedPromos: json.RawMessage(`null`),
		GiftCards:     json.RawMessage(`null`),
	}
	omittedHash, err := sale.RequestHash(omitted)
	if err != nil {
		t.Fatal(err)
	}
	nullHash, err := sale.RequestHash(explicitNull)
	if err != nil {
		t.Fatal(err)
	}
	if omittedHash != nullHash {
		t.Fatal("null optional JSON fields changed the checkout idempotency hash")
	}
}

func TestProcessSaleTransaction_ReplayedKeyAppliesOnce(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	repo.Seed("Product", map[string]any{
		"id": "prod-1", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Widget", "price": 10.0, "sku": "W1",
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-1", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Main", "status": "active",
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl1", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "prod-1", "warehouse_id": "wh-1",
		"quantity_on_hand": 10.0, "quantity_available": 10.0,
	})
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: salesTestRegistry(crud.NewCRUDPort(repo)),
		TxMgr:    testutil.NoOpTxManager{},
	}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})
	registerSaleTaxCaps(svc, crud.NewCRUDPort(repo))
	req := types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: "checkout-1",
		Items:          []types.ProcessSaleItem{{ProductID: "prod-1", Quantity: 2, UnitPrice: decimal.NewFromInt(10)}},
		Subtotal:       decimal.NewFromInt(20),
		Total:          decimal.NewFromInt(20),
		PaymentMethod:  "cash",
		SplitPayments:  json.RawMessage(`[{"method":"cash","amount":20}]`),
		WarehouseID:    "wh-1",
	}

	first, err := svc.ProcessSaleTransaction(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	reordered := req
	reordered.SplitPayments = json.RawMessage(`[{"amount":20.0,"method":"cash"}]`)
	canonicalReplay, err := svc.ProcessSaleTransaction(ctx, reordered)
	if err != nil || canonicalReplay == nil || !canonicalReplay.WasIdempotent || canonicalReplay.SaleID != first.SaleID {
		t.Fatalf("reordered tender replay = %+v, err = %v", canonicalReplay, err)
	}
	second, err := svc.ProcessSaleTransaction(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if !second.WasIdempotent || second.SaleID != first.SaleID {
		t.Fatalf("replay = %+v, want the first sale %s", second, first.SaleID)
	}
	payments, _, _ := repo.List(ctx, "Payment", map[string]any{"reference_id": first.SaleID}, 10, 0)
	if len(payments) != 1 {
		t.Fatalf("payments after replay = %d, want 1", len(payments))
	}
	levels, _, _ := repo.List(ctx, "StockLevel", map[string]any{"id": "sl1"}, 1, 0)
	if got := levels[0]["quantity_on_hand"]; got != 8.0 {
		t.Fatalf("stock after replay = %v, want 8", got)
	}

	req.Total = decimal.NewFromInt(21)
	if _, err := svc.ProcessSaleTransaction(ctx, req); apperr.HTTPStatus(err) != 409 {
		t.Fatalf("changed checkout under the same key: err = %v, want conflict", err)
	}
	req.IdempotencyKey = " "
	if _, err := svc.ProcessSaleTransaction(ctx, req); apperr.HTTPStatus(err) != 400 && apperr.HTTPStatus(err) != 422 {
		t.Fatalf("missing key: err = %v, want a validation error", err)
	}
}
