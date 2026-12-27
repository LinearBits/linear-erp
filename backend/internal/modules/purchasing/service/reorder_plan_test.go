package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestQuantityToOrder(t *testing.T) {
	for name, tc := range map[string]struct {
		onHand, threshold, onOrder, suggested, reorder, maximum, want float64
	}{
		"to twice the level":                     {onHand: 3, threshold: 10, want: 17},
		"to the maximum":                         {onHand: 3, threshold: 10, maximum: 50, want: 47},
		"the reorder quantity":                   {onHand: 3, threshold: 10, reorder: 24, maximum: 50, want: 24},
		"at least back to the level":             {onHand: -30, threshold: 10, reorder: 24, want: 40},
		"less what is coming":                    {onHand: 3, threshold: 10, onOrder: 10, want: 7},
		"nothing when enough is coming":          {onHand: 3, threshold: 10, onOrder: 40, want: 0},
		"whole units":                            {onHand: 2.5, threshold: 3, want: 4},
		"one when the level is zero and it is 0": {want: 1},
		"what the company's rule suggests":       {onHand: 3, threshold: 10, suggested: 5.5, reorder: 24, maximum: 50, want: 6},
		"the rule's less what is coming":         {onHand: 3, threshold: 10, onOrder: 4, suggested: 12, want: 8},
	} {
		if got := quantityToOrder(tc.onHand, tc.threshold, tc.onOrder, tc.suggested, tc.reorder, tc.maximum); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

func low(id string, onHand, threshold float64) plugincaps.ReorderWarehouse {
	return plugincaps.ReorderWarehouse{WarehouseID: id, OnHand: onHand, Available: onHand, Threshold: threshold}
}

func TestPlanReorder(t *testing.T) {
	cola := plannedItem{productID: "cola"}
	products := map[plannedItem]reorderProduct{cola: {supplierID: "mill", cost: 2, leadTimeDays: 5}}
	item := func(onHand, threshold float64, warehouses ...plugincaps.ReorderWarehouse) []plugincaps.ReorderItem {
		return []plugincaps.ReorderItem{{ProductID: "cola", Name: "Cola", OnHand: onHand, Threshold: threshold, Warehouses: warehouses}}
	}
	onOrder := func(warehouse string, quantity float64) map[types.OpenOrderKey]float64 {
		return map[types.OpenOrderKey]float64{{ProductID: "cola", WarehouseID: warehouse}: quantity}
	}
	type move struct {
		from, to string
		quantity float64
	}
	type buy struct {
		warehouse string
		quantity  float64
	}
	full := plugincaps.ReorderWarehouse{WarehouseID: "north", OnHand: 100, Available: 60, Threshold: 10, MaxStock: 50}
	incoming := low("shop", 2, 10)
	incoming.Incoming = 18
	ruled := low("shop", 5, 7)
	ruled.SuggestedQuantity, ruled.Priority = 30, "urgent"
	heldBack := low("north", 30, 40)
	heldBack.HeldBack = true
	suggested := item(3, 10)
	suggested[0].SuggestedQuantity, suggested[0].Priority = 25, "urgent"
	notWanted := item(3, 10)
	notWanted[0].HeldBack = true
	for name, tc := range map[string]struct {
		items   []plugincaps.ReorderItem
		onOrder map[types.OpenOrderKey]float64
		moves   []move
		buys    []buy
	}{
		"what another warehouse can spare moves":       {items: item(102, 0, full, low("shop", 5, 7)), moves: []move{{"north", "shop", 9}}},
		"what is held for others is not spared":        {items: item(102, 0, plugincaps.ReorderWarehouse{WarehouseID: "north", OnHand: 100, Available: 12, Threshold: 10}, low("shop", 2, 10)), buys: []buy{{"shop", 18}}},
		"the fullest gives first, the rest is bought":  {items: item(200, 0, low("shop", 0, 50), low("east", 40, 10), low("west", 60, 10)), moves: []move{{"west", "shop", 40}, {"east", "shop", 20}}, buys: []buy{{"shop", 40}}},
		"two low warehouses share one surplus":         {items: item(40, 0, low("a", 0, 10), low("b", 0, 10), low("c", 40, 5)), moves: []move{{"c", "a", 20}, {"c", "b", 10}}, buys: []buy{{"b", 10}}},
		"a transfer on its way counts":                 {items: item(2, 0, incoming), buys: []buy{{"shop", 0}}},
		"an order for the warehouse counts":            {items: item(2, 0, low("shop", 2, 10)), onOrder: onOrder("shop", 8), buys: []buy{{"shop", 10}}},
		"an order for no warehouse counts once":        {items: item(4, 0, low("a", 2, 10), low("b", 2, 10)), onOrder: onOrder("", 18), buys: []buy{{"a", 0}, {"b", 18}}},
		"an order for another warehouse does not":      {items: item(2, 0, low("shop", 2, 10)), onOrder: onOrder("north", 50), buys: []buy{{"shop", 18}}},
		"the company's own level is bought for none":   {items: item(3, 10), buys: []buy{{"", 17}}},
		"what a warehouse buys counts for the company": {items: item(3, 10, low("shop", 3, 5)), buys: []buy{{"shop", 7}, {"", 10}}},
		"every order counts for the company":           {items: item(3, 10), onOrder: onOrder("north", 17), buys: []buy{{"", 0}}},
		"a rule's quantity moves, then is bought":      {items: item(102, 0, full, ruled), moves: []move{{"north", "shop", 10}}, buys: []buy{{"shop", 20}}},
		"a rule's quantity is bought":                  {items: suggested, onOrder: onOrder("", 5), buys: []buy{{"", 20}}},
		"what the rule holds back is not bought":       {items: notWanted},
		"a warehouse held back keeps its stock":        {items: item(35, 0, heldBack, low("shop", 5, 7)), buys: []buy{{"shop", 9}}},
	} {
		plan := planReorder(tc.items, products, tc.onOrder)
		if len(plan.Transfers) != len(tc.moves) || len(plan.Purchases) != len(tc.buys) {
			t.Errorf("%s: got %d moves and %d purchases: %+v", name, len(plan.Transfers), len(plan.Purchases), plan)
			continue
		}
		for i, want := range tc.moves {
			if got := plan.Transfers[i]; got.FromWarehouseID != want.from || got.ToWarehouseID != want.to || got.Quantity != want.quantity {
				t.Errorf("%s: move %d = %+v, want %+v", name, i, got, want)
			}
		}
		for i, want := range tc.buys {
			if got := plan.Purchases[i]; got.WarehouseID != want.warehouse || got.Quantity != want.quantity || got.SupplierID != "mill" {
				t.Errorf("%s: purchase %d = %+v, want %+v", name, i, got, want)
			}
			if got := plan.Purchases[i].Priority; (got == "urgent") != strings.HasPrefix(name, "a rule's") {
				t.Errorf("%s: purchase %d has the priority %q", name, i, got)
			}
		}
	}
}

func TestInWholePacks(t *testing.T) {
	s := inWholePacks(types.PurchaseSuggestion{Quantity: 17, UnitCost: 9, LeadTimeDays: 5},
		plugincaps.SupplierPrice{UnitPrice: 2.0833, Unit: "Case", UnitsPerPack: 12, PackPrice: 25})
	if s.PackQuantity != 2 || s.Quantity != 24 || s.PackPrice != 25 || !s.Listed || s.LeadTimeDays != 5 {
		t.Fatalf("17 pieces in cases of 12: %+v", s)
	}
	if exact := inWholePacks(types.PurchaseSuggestion{Quantity: 24}, plugincaps.SupplierPrice{Unit: "Case", UnitsPerPack: 12}); exact.PackQuantity != 2 {
		t.Fatalf("24 pieces in cases of 12: %+v", exact)
	}
	if loose := inWholePacks(types.PurchaseSuggestion{Quantity: 17}, plugincaps.SupplierPrice{UnitPrice: 2, LeadTimeDays: 3}); loose.PackQuantity != 0 || loose.Quantity != 17 || loose.UnitCost != 2 || loose.LeadTimeDays != 3 {
		t.Fatalf("a price for one unit: %+v", loose)
	}
}

func TestRequestOrderLines(t *testing.T) {
	lines := []types.RequestLine{{ProductID: "a", Quantity: 5}, {ProductID: "b", Quantity: 2, PurchaseOrderID: "po", OrderNumber: "PO-1"}, {ProductID: "c", Quantity: 1}}
	groups, suppliers, err := requestOrderLines([]types.OrderRequestLine{{Line: 0, SupplierID: "x"}, {Line: 2, SupplierID: "y", Quantity: 3}}, lines)
	if err != nil || len(suppliers) != 2 || groups["x"][0].Quantity != 5 || groups["y"][0].Quantity != 3 {
		t.Fatalf("groups = %+v %v %v", groups, suppliers, err)
	}
	if _, suppliers, err = requestOrderLines([]types.OrderRequestLine{{Line: 1, SupplierID: "x"}}, lines); err != nil || suppliers != nil {
		t.Fatalf("a repeat of an ordered line: %v %v", suppliers, err)
	}
	for name, wanted := range map[string][]types.OrderRequestLine{
		"a line not on the request": {{Line: 3, SupplierID: "x"}},
		"the same line twice":       {{Line: 0, SupplierID: "x"}, {Line: 0, SupplierID: "x"}},
		"one of them ordered":       {{Line: 0, SupplierID: "x"}, {Line: 1, SupplierID: "x"}},
		"no supplier":               {{Line: 0}},
		"a negative quantity":       {{Line: 0, SupplierID: "x", Quantity: -1}},
	} {
		if _, _, err := requestOrderLines(wanted, lines); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
