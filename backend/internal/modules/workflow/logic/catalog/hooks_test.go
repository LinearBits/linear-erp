package catalog

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

const orderCreated = "record.salesorder.create"

// atPlaces answers where a hook stands for the length of a test.
func atPlaces(t *testing.T, find func(rulehooks.Hook) (Place, bool)) {
	t.Helper()
	previous := places.Load()
	UsePlaces(find)
	t.Cleanup(func() { places.Store(previous) })
}

func shop(hook rulehooks.Hook) (Place, bool) {
	switch {
	case hook.Entity == "salesorder":
		return Place{Entity: "SalesOrder", Module: "sales"}, true
	case hook.Function == "voidSale":
		return Place{Entity: "Sale", Module: "pos"}, true
	}
	return Place{}, false
}

func TestAHookEntryNamesThePlaceOfTheRule(t *testing.T) {
	atPlaces(t, shop)

	order := HookEntryForKey(orderCreated, " Orders on hold ", "")
	if order == nil || order.Title != "Orders on hold" || order.Description != hookDescription || order.Module != "sales" {
		t.Fatalf("entry = %+v, want the company's title, the standard description and the module", order)
	}
	if want := (Hook{When: "When a sales order is created", Entity: "SalesOrder", Moment: "create"}); *order.Hook != want {
		t.Fatalf("hook = %+v, want %+v", *order.Hook, want)
	}
	void := HookEntryForKey("action.voidSale", "", " Managers alone ")
	if void == nil || void.Title != void.Hook.When || void.Description != "Managers alone" || void.Module != "pos" {
		t.Fatalf("entry = %+v, want a rule without a name called by its place", void)
	}
	if void.Hook.Function != "voidSale" || void.Hook.Entity != "Sale" || void.Hook.Moment != "" {
		t.Fatalf("hook = %+v, want the action and the record it is about", *void.Hook)
	}
}

// A rule stored for a record type or an action that is gone is not in the
// catalog, so it is neither listed, edited nor run.
func TestAHookEntryNeedsAPlaceTheERPHas(t *testing.T) {
	atPlaces(t, shop)
	for _, key := range []string{
		"record.spaceship.create", "action.launchRocket", "record.salesorder.exploded", "record.salesorder", "action.",
		"custom.shipping", "sales.credit_check", "",
	} {
		if entry := HookEntryForKey(key, "Mine", ""); entry != nil {
			t.Errorf("%q has the entry %+v, want none", key, entry)
		}
	}
}

func TestCompanyRulesAreCustomTablesAndHooks(t *testing.T) {
	atPlaces(t, shop)
	for key, before := range map[string]bool{orderCreated: true, "action.voidSale": true, "custom.shipping": false} {
		entry := EntryOrCustomByKey(key)
		if entry == nil || entry.StandsBeforeAChange() != before || entry.Source != "company" || !IsCompanyLogicKey(key) {
			t.Errorf("%q: entry = %+v, want a rule of the company that stands before a change: %v", key, entry, before)
		}
	}
	for _, key := range []string{"sales.credit_check", "no.such.rule", "record.spaceship.create"} {
		if entry := CompanyEntryForKey(key, "", ""); entry != nil {
			t.Errorf("%q is taken for a rule the company made: %+v", key, entry)
		}
	}
	if IsCompanyLogicKey("sales.credit_check") {
		t.Error("a rule of the catalogue is taken for one the company made")
	}
	if none := (*Entry)(nil); none.StandsBeforeAChange() {
		t.Error("a rule that does not exist stands before a change")
	}
}

// Before the server says what it has, a hook is taken as it is written: tools
// that read rules without the ERP around them keep working.
func TestHooksAreTakenAsWrittenWithoutPlaces(t *testing.T) {
	previous := places.Load()
	places.Store(nil)
	t.Cleanup(func() { places.Store(previous) })
	if entry := HookEntryForKey(orderCreated, "", ""); entry == nil || entry.Hook.Entity != "salesorder" {
		t.Fatalf("entry = %+v, want the hook as written", entry)
	}
}
