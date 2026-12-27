package service

import (
	"net/http"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestReplenishmentRequestSettings(t *testing.T) {
	got, err := ReplenishmentRequest{}.settings()
	if err != nil || got != (planSettings{serviceLevel: 95, reviewDays: 7, cycleDays: 30}) {
		t.Fatalf("defaults = %+v, %v", got, err)
	}
	got, err = ReplenishmentRequest{ServiceLevel: 99.5, ReviewDays: 1, CycleDays: 365}.settings()
	if err != nil || got != (planSettings{serviceLevel: 99.5, reviewDays: 1, cycleDays: 365}) {
		t.Fatalf("explicit = %+v, %v", got, err)
	}
	for name, req := range map[string]ReplenishmentRequest{
		"service level below half": {ServiceLevel: 49},
		"certain service":          {ServiceLevel: 100},
		"negative review":          {ReviewDays: -1},
		"review longer than 90":    {ReviewDays: 91},
		"cycle longer than a year": {CycleDays: 366},
	} {
		if _, err := req.settings(); err == nil || apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
			t.Errorf("%s: err = %v, want a validation error", name, err)
		}
	}
}

func TestAssemblePlan(t *testing.T) {
	today := date("2026-09-01")
	settings := planSettings{serviceLevel: 95, reviewDays: 7, cycleDays: 30}
	models := []planModel{
		{id: "m-rice", name: "Rice", productID: "rice", period: PeriodMonth, periods: steadyPeriods()},
		{id: "m-rice-north", name: "Rice north", productID: "rice", warehouseID: "north", period: PeriodMonth, periods: steadyPeriods()},
		{id: "m-oil", name: "Oil", productID: "oil", period: PeriodMonth, periods: steadyPeriods()},
		{id: "m-salt", name: "Salt", productID: "salt", period: PeriodMonth, periods: []PlanPeriod{
			{Start: date("2026-07-01"), End: date("2026-07-31"), Demand: 31},
		}},
		{id: "m-gone", name: "Gone", productID: "deleted", period: PeriodMonth, periods: steadyPeriods()},
	}
	stock := []stockRow{
		{productID: "rice", warehouseID: "north", onHand: 4, reserved: 1},
		{productID: "rice", warehouseID: "south", onHand: 6},
		{productID: "oil", warehouseID: "north", onHand: 500},
		{productID: "salt", warehouseID: "north", onHand: 2},
	}
	receipts := []receiptRow{{productID: "rice", Receipt: Receipt{Quantity: 3, Due: date("2026-09-02")}}}
	facts := map[string]plugincaps.ProductSupplyFacts{
		"rice": {Name: "Basmati rice", SKU: "R-1", SupplierID: "v1", LeadTimeDays: 5, UnitCost: 2.5},
		"oil":  {Name: "Olive oil", SKU: "O-1", LeadTimeDays: 5, UnitCost: 9},
		"salt": {Name: "Sea salt", SKU: "S-1", SupplierID: "v2", UnitCost: 1},
	}

	items := assemblePlan(models, stock, receipts, facts, nil, nil, settings, today)
	if len(items) != 4 {
		t.Fatalf("items = %d, want 4 (the deleted product's forecast is left out)", len(items))
	}
	byModel := map[string]ReplenishmentItem{}
	order := make([]string, 0, len(items))
	for _, item := range items {
		byModel[item.ModelID] = item
		order = append(order, item.ModelID)
	}

	// All warehouses: 10 on hand, 1 reserved, 3 arriving tomorrow.
	all := byModel["m-rice"]
	if all.OnHand != 10 || all.Reserved != 1 || all.Available != 9 || all.OnOrder != 3 || all.Position != 12 {
		t.Fatalf("rice (all warehouses) stock = %+v", all)
	}
	if all.ProductName != "Basmati rice" || all.SKU != "R-1" || all.SupplierID != "v1" || !all.LeadTimeSet || all.Stale {
		t.Fatalf("rice (all warehouses) facts = %+v", all)
	}
	// 12 units serve 12 days: order by day 7, the next review. 42 − 12 = 30 at 2.50.
	if all.Urgency != UrgencyOrderNow || all.SuggestedQuantity != 30 || all.SuggestedValue != 75 {
		t.Fatalf("rice (all warehouses) action = %s %v worth %v", all.Urgency, all.SuggestedQuantity, all.SuggestedValue)
	}
	if all.OrderBy == nil || *all.OrderBy != "2026-09-08" || len(all.Projection) != 2 || all.Projection[0].Label != "2026-09" {
		t.Fatalf("rice (all warehouses) dates = order by %v, projection %+v", all.OrderBy, all.Projection)
	}

	// One warehouse counts its own stock, and every open order of the product.
	north := byModel["m-rice-north"]
	if north.WarehouseID != "north" || north.OnHand != 4 || north.Available != 3 || north.OnOrder != 3 {
		t.Fatalf("rice (north) stock = %+v", north)
	}
	if north.Urgency != UrgencyOrderNow || north.SuggestedQuantity != 36 {
		t.Fatalf("rice (north) action = %s %v, want order_now 36", north.Urgency, north.SuggestedQuantity)
	}

	if oil := byModel["m-oil"]; oil.Urgency != UrgencyCovered || oil.SuggestedQuantity != 0 || oil.OrderBy != nil {
		t.Fatalf("oil = %+v, want covered", oil)
	}

	// A forecast that ended in July still plans, on its last rate, and says so;
	// a product without a lead time is protected over the review only.
	salt := byModel["m-salt"]
	if !salt.Stale || salt.LeadTimeSet || salt.LeadTimeDays != 0 || salt.DailyDemand != 1 {
		t.Fatalf("salt = %+v, want a stale forecast with no lead time at 1 a day", salt)
	}
	if salt.Urgency != UrgencyOrderNow || salt.ReorderPoint != 7 {
		t.Fatalf("salt action = %s, reorder point %v", salt.Urgency, salt.ReorderPoint)
	}

	// The company's own reorder rule, by forecast.
	for _, item := range assemblePlan(models, stock, receipts, facts, nil, map[string]plugincaps.ReorderAdvice{
		"m-oil": {Level: 600, SuggestedQuantity: 40, Priority: "urgent"}, "m-rice": {HeldBack: true},
	}, settings, today) {
		switch item.ModelID {
		case "m-oil":
			if item.Urgency != UrgencyOrderNow || item.SuggestedQuantity != 40 || item.SuggestedValue != 360 || item.RuleLevel != 600 || item.Priority != "urgent" {
				t.Fatalf("oil under the rule = %+v", item)
			}
		case "m-rice":
			if item.Urgency != UrgencyCovered || item.SuggestedQuantity != 0 || !item.HeldBack {
				t.Fatalf("rice under the rule = %+v", item)
			}
		case "m-rice-north":
			if item.SuggestedQuantity != 36 || item.HeldBack {
				t.Fatalf("rice (north) under the rule = %+v", item)
			}
		}
	}

	// Most urgent first, then the earlier day to order by (north: 2 September,
	// salt: the 3rd, all warehouses: the 8th); covered last.
	want := []string{"m-rice-north", "m-salt", "m-rice", "m-oil"}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v, want %v", order, want)
		}
	}
}

// An order that names a warehouse is coming to that one alone; one that names
// none is shared among the warehouses that forecast the product.
func TestAssemblePlanCountsAnOrderForItsWarehouse(t *testing.T) {
	models := []planModel{
		{id: "all", productID: "rice", period: PeriodMonth, periods: steadyPeriods()},
		{id: "north", productID: "rice", warehouseID: "north", period: PeriodMonth, periods: steadyPeriods()},
		{id: "south", productID: "rice", warehouseID: "south", period: PeriodMonth, periods: steadyPeriods()},
	}
	receipts := []receiptRow{
		{productID: "rice", warehouseID: "south", Receipt: Receipt{Quantity: 60, Due: date("2026-09-02")}},
		{productID: "rice", Receipt: Receipt{Quantity: 10, Due: date("2026-09-02")}},
	}
	items := assemblePlan(models, nil, receipts, map[string]plugincaps.ProductSupplyFacts{"rice": {Name: "Rice"}},
		map[string]float64{"north": 0.5, "south": 0.5}, nil, planSettings{serviceLevel: 95, reviewDays: 7, cycleDays: 30}, date("2026-09-01"))
	want := map[string]float64{"all": 70, "north": 5, "south": 65}
	for _, item := range items {
		if item.OnOrder != want[item.ModelID] {
			t.Errorf("%s: on order = %v, want %v", item.ModelID, item.OnOrder, want[item.ModelID])
		}
	}
}
