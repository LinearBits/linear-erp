package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// recordingOrders is purchasing.commitments recording what it is asked for.
type recordingOrders struct {
	plugincaps.PurchasingCommitmentsPort
	products []string
	scopes   []plugincaps.OpenOrderScope
	asked    []string
	unlinked bool
}

func (r *recordingOrders) OpenOrderProductIDs(_ context.Context, s plugincaps.OpenOrderScope) ([]string, error) {
	r.scopes = append(r.scopes, s)
	return r.products, nil
}

func (r *recordingOrders) OpenOrderCommitment(_ context.Context, s plugincaps.OpenOrderScope, ids []string, unlinked bool) (plugincaps.OpenOrderCommitment, error) {
	r.scopes = append(r.scopes, s)
	r.asked, r.unlinked = ids, unlinked
	return plugincaps.OpenOrderCommitment{Value: float64(len(ids)) * 10}, nil
}

func unavailable[T any](context.Context) (T, error) {
	var zero T
	return zero, plugincaps.ErrCapabilityUnavailable
}

// Budgeting counts the lines of the products carried in the checked
// inventory class (the catalog's), lines without a product as inventory, and
// leaves out the purchase order being checked.
func TestOpenPurchaseOrders_SelectsTheClassesProducts(t *testing.T) {
	orders := &recordingOrders{products: []string{"wood", "mug", "gone"}}
	classes := productClassesFake{"wood": plugincaps.RawMaterialsInventoryAccount, "mug": plugincaps.InventoryAccount}
	store := &postgresBudgetStore{commitments: orders.resolve, products: classes.resolve}
	start, end := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	scope := spendScope{TenantID: "t1", CompanyID: "c1", Start: &start, End: &end,
		ExcludeType: plugincaps.BudgetDocPurchaseOrder, ExcludeID: "po-9", InventoryClass: plugincaps.InventoryAccount}

	got, err := store.OpenPurchaseOrders(context.Background(), scope)
	if err != nil || got != 20 {
		t.Fatalf("inventory = %v, %v; want the mug and the unknown product (20)", got, err)
	}
	if !reflect.DeepEqual(orders.asked, []string{"mug", "gone"}) || !orders.unlinked {
		t.Fatalf("asked for %v unlinked=%v, want mug and gone with unlinked lines", orders.asked, orders.unlinked)
	}
	want := plugincaps.OpenOrderScope{TenantID: "t1", CompanyID: "c1", From: &start, To: &end, ExcludeOrderID: "po-9"}
	for _, s := range orders.scopes {
		if !reflect.DeepEqual(s, want) {
			t.Fatalf("order scope = %+v, want %+v", s, want)
		}
	}

	scope.InventoryClass = plugincaps.RawMaterialsInventoryAccount
	scope.ExcludeType = plugincaps.BudgetDocExpense
	if got, err := store.OpenPurchaseOrders(context.Background(), scope); err != nil || got != 10 {
		t.Fatalf("raw materials = %v, %v; want the wood (10)", got, err)
	}
	if !reflect.DeepEqual(orders.asked, []string{"wood"}) || orders.unlinked {
		t.Fatalf("asked for %v unlinked=%v, want only wood", orders.asked, orders.unlinked)
	}
	if last := orders.scopes[len(orders.scopes)-1]; last.ExcludeOrderID != "" {
		t.Fatalf("an expense check excluded order %q", last.ExcludeOrderID)
	}
}

func TestOpenPurchaseOrders_DegradesWithoutPurchasingOrCatalog(t *testing.T) {
	ctx := context.Background()
	scope := spendScope{TenantID: "t1", CompanyID: "c1", InventoryClass: plugincaps.InventoryAccount}
	noPurchasing := &postgresBudgetStore{commitments: unavailable[plugincaps.PurchasingCommitmentsPort]}
	if got, err := noPurchasing.OpenPurchaseOrders(ctx, scope); err != nil || got != 0 {
		t.Fatalf("without purchasing = %v, %v; want nothing committed", got, err)
	}
	if got, err := (&postgresBudgetStore{}).OpenPurchaseOrders(ctx, scope); err != nil || got != 0 {
		t.Fatalf("unwired = %v, %v; want nothing committed", got, err)
	}
	// Without the catalog every product is carried in inventory.
	orders := &recordingOrders{products: []string{"wood", "mug"}}
	noCatalog := &postgresBudgetStore{commitments: orders.resolve, products: unavailable[plugincaps.CatalogProductReadsPort]}
	if got, err := noCatalog.OpenPurchaseOrders(ctx, scope); err != nil || got != 20 {
		t.Fatalf("without catalog = %v, %v; want both products as inventory", got, err)
	}
	scope.InventoryClass = plugincaps.RawMaterialsInventoryAccount
	if got, err := noCatalog.OpenPurchaseOrders(ctx, scope); err != nil || got != 0 {
		t.Fatalf("raw materials without catalog = %v, %v; want none", got, err)
	}
	failing := &postgresBudgetStore{commitments: func(context.Context) (plugincaps.PurchasingCommitmentsPort, error) {
		return nil, errors.New("boom")
	}}
	if _, err := failing.OpenPurchaseOrders(ctx, scope); err == nil {
		t.Fatal("a resolve failure must surface")
	}
}

func (r *recordingOrders) resolve(context.Context) (plugincaps.PurchasingCommitmentsPort, error) {
	return r, nil
}

// productClassesFake is catalog.product_reads over fixed inventory accounts.
type productClassesFake map[string]string

func (f productClassesFake) resolve(context.Context) (plugincaps.CatalogProductReadsPort, error) {
	return f, nil
}

func (f productClassesFake) ProductInCompany(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func (f productClassesFake) ProductInventoryClasses(_ context.Context, _, _ string, ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	for _, id := range ids {
		out[id] = plugincaps.InventoryAccount
		if c, ok := f[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

func (f productClassesFake) ProductSupplyFacts(context.Context, string, string, []string) (map[string]plugincaps.ProductSupplyFacts, error) {
	return map[string]plugincaps.ProductSupplyFacts{}, nil
}

func (f productClassesFake) ProductIDsInScope(context.Context, string, string, plugincaps.RowScope) ([]string, error) {
	return nil, nil
}
