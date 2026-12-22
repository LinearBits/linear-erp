package service

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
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

// lockingPromoRepo wraps the in-memory mock so ListForUpdate on types.Promotion blocks
// on a shared mutex held until the surrounding transaction ends, mirroring a real
// SELECT ... FOR UPDATE row lock. This lets a Go concurrency test exercise the
// atomic max-use claim added for B-003 (claimAppliedPromotions). It reuses the
// txLockHolder / lockingTxManager defined in service_sale_oversell_test.go.
type lockingPromoRepo struct {
	*testutil.MockEntityRepository
	// Distinct mutexes per row type. A single sale tx FOR UPDATE-locks the stock
	// row (Items stage) and then the promotion row (claim stage); sharing one
	// mutex across both would self-deadlock the same tx, so each gets its own.
	// Both are always acquired stock-before-promotion, so there is no cross-tx
	// lock-ordering deadlock either.
	stockMu *sync.Mutex
	promoMu *sync.Mutex
}

func (r *lockingPromoRepo) ListForUpdate(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	// Serialize the row read-modify-write for the contended promotion row (the
	// claim under test) and the stock row touched earlier in the same tx, holding
	// each lock until the tx ends — faithfully reproducing Postgres FOR UPDATE.
	var rowMu *sync.Mutex
	switch entity {
	case "Promotion", "promotion":
		rowMu = r.promoMu
	case "StockLevel", "stock_level":
		rowMu = r.stockMu
	}
	if rowMu != nil {
		rowMu.Lock()
		if holder, ok := ctx.Value(txLockKey).(*txLockHolder); ok {
			holder.add(rowMu.Unlock)
		} else {
			defer rowMu.Unlock()
		}
	}
	return r.MockEntityRepository.List(ctx, entity, filters, limit, offset)
}

// TestProcessSaleTransaction_PromotionMaxUseEnforcedConcurrently verifies B-003:
// many concurrent checkouts that all apply a single-use promotion can only claim
// it once. claimSalePromotionUse locks the promotion row FOR UPDATE inside the
// sale tx, so exactly one sale increments current_uses to MaxUses and the rest
// are rejected (4xx) without exceeding MaxUses.
func TestProcessSaleTransaction_PromotionMaxUseEnforcedConcurrently(t *testing.T) {
	const concurrency = 100

	mock := testutil.NewMockEntityRepository()
	seedTestSession(mock, "tenant-test", "company-test")
	mock.Seed("Product", map[string]any{
		"id": "prod-promo", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Promo Item", "price": 10.0, "sku": "PR1", "allow_negative_stock": true,
	})
	mock.Seed("Warehouse", map[string]any{
		"id": "wh-promo", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})
	// Plenty of stock so the Items stage never becomes the limiting factor: the
	// only contended resource is the single-use promotion.
	mock.Seed("StockLevel", map[string]any{
		"id": "sl-promo", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "prod-promo", "warehouse_id": "wh-promo",
		"quantity_on_hand": float64(concurrency), "quantity_available": float64(concurrency), "quantity_reserved": 0.0,
	})
	mock.Seed("Promotion", map[string]any{
		"id": "promo-once", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "One Shot", "status": "active", "promotion_type": "fixed_amount", "applies_to": "all", "discount_value": 1.0,
		"max_uses": 1.0, "current_uses": 0.0,
	})

	repo := &lockingPromoRepo{MockEntityRepository: mock, stockMu: &sync.Mutex{}, promoMu: &sync.Mutex{}}
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: func() pluginkit.ServiceRegistry {
			r := salesTestRegistry(crud.NewCRUDPort(repo))
			return r
		}(),
		EventBus: events.NewBus(),
		TxMgr:    lockingTxManager{},
	}), newMockSaleStore(repo.MockEntityRepository))

	AppliedPromos, err := json.Marshal([]map[string]any{
		{"promotion_id": "promo-once", "promotion_name": "One Shot", "type": "fixed", "Discount": 1.0},
	})
	if err != nil {
		t.Fatal(err)
	}

	newCtx := func() context.Context {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
		})
		return ctx
	}
	svc.(*DefaultService).deps.Registry.Register(plugincaps.CapTaxCalculation, mockZeroTaxPort{})
	svc.(*DefaultService).deps.Registry.Register(plugincaps.CapWorkflow, mockWorkflowPort{})

	saleReq := func(id string) types.ProcessSaleRequest {
		return types.ProcessSaleRequest{
			SessionID:      testSessionID,
			IdempotencyKey: testSaleKey(),
			Items: []types.ProcessSaleItem{
				{ProductID: "prod-promo", Quantity: 1.0, UnitPrice: decimal.NewFromFloat(10.0)},
			},
			Subtotal:      decimal.NewFromFloat(10.0),
			Discount:      decimal.NewFromFloat(1.0),
			Total:         decimal.NewFromFloat(9.0),
			PaymentMethod: "cash",
			WarehouseID:   "wh-promo",
			AppliedPromos: json.RawMessage(AppliedPromos),
		}
	}

	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		successes int
		rejected  int
		otherErr  error
	)
	start := make(chan struct{})
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			_, err := svc.ProcessSaleTransaction(newCtx(), saleReq("sale-promo-"+strconv.Itoa(idx)))
			mu.Lock()
			defer mu.Unlock()
			st := apperr.HTTPStatus(err)
			switch {
			case err == nil:
				successes++
			case st >= 400 && st < 500:
				t.Logf("Rejected 4xx: %v", err)
				rejected++
			default:
				t.Logf("Other error: %v", err)
				otherErr = err
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if otherErr != nil {
		t.Fatalf("unexpected non-4xx error (want success or 4xx max-use rejection): %v", otherErr)
	}
	if successes+rejected != concurrency || successes < 1 {
		t.Fatalf("successes=%d rejected=%d, want every sale to succeed or get a 4xx and at least one success", successes, rejected)
	}
	// A sale that verified the promotion before it was exhausted loses the
	// row-locked claim race with a 409; a sale that verified it afterwards is
	// refused with a 409 at verification. Either way the promotion is claimed
	// exactly once.
	claims, _, cerr := mock.List(newCtx(), salePromotionClaimEntity, map[string]any{"promotion_id": "promo-once"}, 0, 0)
	if cerr != nil {
		t.Fatal(cerr)
	}
	if len(claims) != 1 {
		t.Fatalf("promotion claims = %d, want exactly 1", len(claims))
	}

	// current_uses must land at exactly max_uses (1) and never exceed it.
	promos, _, lerr := mock.List(newCtx(), "Promotion", map[string]any{"id": "promo-once"}, 1, 0)
	if lerr != nil {
		t.Fatal(lerr)
	}
	if got := numericValue(t, promos[0]["current_uses"]); got != 1 {
		t.Fatalf("final current_uses = %v, want 1 (max-use must not be exceeded)", got)
	}
}

// numericValue coerces a stored numeric cell (int32 from Update, float64 from a
// JSON-style seed) to int64 for assertions.
func numericValue(t *testing.T, v any) int64 {
	t.Helper()
	switch n := v.(type) {
	case int64:
		return n
	case int32:
		return int64(n)
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		t.Fatalf("unexpected numeric type %T for value %v", v, v)
		return 0
	}
}

// TestClaimAppliedPromotions_SkipsWhenNoPromos verifies that the claim stage is a
// no-op (and never touches the repo) when a sale carries no applied promotions,
// so non-promotional checkouts are unaffected.
func TestClaimAppliedPromotions_SkipsWhenNoPromos(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedTestSession(mock, "tenant-test", "company-test")
	svc, ok := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock),
		Registry: func() pluginkit.ServiceRegistry {
			r := salesTestRegistry(crud.NewCRUDPort(mock))
			return r
		}(), EventBus: events.NewBus(), TxMgr: testutil.NoOpTxManager{},
	}), newMockSaleStore(mock)).(*DefaultService)
	if !ok {
		t.Fatal("NewService did not return *DefaultService")
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})
	svc.deps.Registry.Register(plugincaps.CapTaxCalculation, mockZeroTaxPort{})
	svc.deps.Registry.Register(plugincaps.CapWorkflow, mockWorkflowPort{})

	for _, promos := range [][]byte{nil, []byte("null"), []byte("[]"), []byte(`[{"promotion_name":"x"}]`)} {
		if err := svc.claimAppliedPromotions(ctx, crud.NewCRUDPort(mock), saleParams{AppliedPromos: promos}); err != nil {
			t.Fatalf("claimAppliedPromotions(%q) = %v, want nil", string(promos), err)
		}
	}
}

type mockZeroTaxPort struct{}

func (mockZeroTaxPort) PastLineTaxes(_ context.Context, _ []plugincaps.LineTaxInput, _, _ time.Time) ([]plugincaps.PastLineTaxes, error) {
	return nil, nil
}

func (m mockZeroTaxPort) LineTaxes(_ context.Context, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	return make([]plugincaps.LineTax, len(lines)), nil
}
func (m mockZeroTaxPort) TaxRates(context.Context) (plugincaps.TaxRateTable, error) {
	return plugincaps.TaxRateTable{}, nil
}
func (m mockZeroTaxPort) EvaluateDocumentLines(ctx context.Context, input map[string]any) (map[string]any, error) {
	return nil, nil
}
func (m mockZeroTaxPort) FinalizeDocumentTax(ctx context.Context, input map[string]any) (map[string]any, error) {
	return input, nil
}
func (m mockZeroTaxPort) PersistTaxEntriesForOrder(_ context.Context, _, _ string, _ []map[string]any) error {
	return nil
}

func (m mockZeroTaxPort) VoidTaxEntriesForEntity(_ context.Context, _, _, _ string) error {
	return nil
}
