package inventorysettings

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

type rows []map[string]any

func (r rows) List(_ context.Context, _ string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	var out []map[string]any
	for _, row := range r {
		if row["category"] == filters["category"] {
			out = append(out, row)
		}
	}
	return out, int64(len(out)), nil
}

func setting(category, key string, value any) map[string]any {
	return map[string]any{"category": category, "setting_key": key, "setting_value": value}
}

// A company that never saved anything keeps today's behaviour.
func TestDefaultsWhenNothingSaved(t *testing.T) {
	inv, err := ReadInventory(context.Background(), rows{}, "t1", "c1")
	if err != nil || !reflect.DeepEqual(inv, DefaultInventory) {
		t.Fatalf("inventory = %+v, %v; want defaults", inv, err)
	}
	if !inv.NegativeStock || inv.ReservationMinutes != 15 || inv.WeightedBarcodePrefix != "2" {
		t.Fatalf("defaults changed: %+v", inv)
	}
	pur, err := ReadPurchasing(context.Background(), rows{}, "t1", "c1")
	if err != nil || !pur.AutoBillOnReceipt || pur.AutoDraftOrders {
		t.Fatalf("purchasing = %+v, %v; want a draft bill per receipt and no orders drafted by itself", pur, err)
	}
}

// Values saved from the page (JSON text) and stored natively both read.
func TestReadsSavedValues(t *testing.T) {
	saved := rows{
		setting("inventory", KeyNegativeStock, "false"),
		setting("inventory", KeyDefaultReorderLevel, json.RawMessage(`"5"`)),
		setting("inventory", KeyReservationMinutes, 45.0),
		setting("inventory", KeyAdjustmentApprovalQty, "250"),
		setting("inventory", KeyBarcodePrefix, json.RawMessage(`"\"622\""`)),
		setting("inventory", KeyWeightedBarcodePrefix, json.RawMessage(`"\"21\""`)),
		setting("purchasing", KeyAutoBillOnReceipt, json.RawMessage(`false`)),
		setting("purchasing", KeyOverReceiptPct, "5"),
	}
	inv, err := ReadInventory(context.Background(), saved, "t1", "c1")
	if err != nil {
		t.Fatal(err)
	}
	want := Inventory{NegativeStock: false, DefaultReorderLevel: 5, ReservationMinutes: 45,
		AdjustmentApprovalQty: 250, BarcodePrefix: "622", WeightedBarcodePrefix: "21"}
	if !reflect.DeepEqual(inv, want) {
		t.Fatalf("inventory = %+v, want %+v", inv, want)
	}
	pur, _ := ReadPurchasing(context.Background(), saved, "t1", "c1")
	if pur.AutoBillOnReceipt || pur.OverReceiptPct != 5 {
		t.Fatalf("purchasing = %+v, want no auto bill and 5%% over-receipt", pur)
	}
}

// Garbage in the table never breaks a reader: the default applies.
func TestGarbageKeepsDefault(t *testing.T) {
	saved := rows{
		setting("inventory", KeyNegativeStock, "maybe"),
		setting("inventory", KeyReservationMinutes, "-3"),
		setting("inventory", KeyDefaultReorderLevel, "lots"),
		setting("inventory", KeyWeightedBarcodePrefix, "abc"),
	}
	inv, err := ReadInventory(context.Background(), saved, "t1", "c1")
	if err != nil || !reflect.DeepEqual(inv, DefaultInventory) {
		t.Fatalf("inventory = %+v, %v; want defaults", inv, err)
	}
}

func TestValidateRefusesWhatReadersCannotUse(t *testing.T) {
	bad := []struct{ category, key, value string }{
		{"inventory", KeyNegativeStock, `"yes"`},
		{"inventory", KeyDefaultReorderLevel, `-1`},
		{"inventory", KeyReservationMinutes, `0`},
		{"inventory", KeyReservationMinutes, `2.5`},
		{"inventory", KeyReservationMinutes, `100000`},
		{"inventory", KeyAdjustmentApprovalQty, `0`},
		{"inventory", KeyBarcodePrefix, `"62A"`},
		{"inventory", KeyWeightedBarcodePrefix, `"123"`},
		{"inventory", "sku_mode", `"sequence"`},
		{"purchasing", KeyAutoBillOnReceipt, `1`},
		{"purchasing", KeyAutoDraftOrders, `"daily"`},
		{"purchasing", "default_payment_terms", `"net_30"`},
		{"purchasing", KeyOverReceiptPct, `-1`},
		{"purchasing", KeyOverReceiptPct, `101`},
		{"purchasing", KeyOverReceiptPct, `2.555`},
	}
	for _, tc := range bad {
		if err := Validate(tc.category, tc.key, tc.value); err == nil {
			t.Errorf("%s.%s = %s was accepted", tc.category, tc.key, tc.value)
		}
	}
	good := []struct{ category, key, value string }{
		{"inventory", KeyNegativeStock, `false`},
		{"inventory", KeyDefaultReorderLevel, `0`},
		{"inventory", KeyDefaultReorderLevel, `2.5`},
		{"inventory", KeyReservationMinutes, `30`},
		{"inventory", KeyAdjustmentApprovalQty, `50`},
		{"inventory", KeyBarcodePrefix, `""`},
		{"inventory", KeyBarcodePrefix, `"622"`},
		{"inventory", KeyWeightedBarcodePrefix, `"20"`},
		{"purchasing", KeyAutoBillOnReceipt, `true`},
		{"purchasing", KeyAutoDraftOrders, `true`},
		{"purchasing", KeyOverReceiptPct, `0`},
		{"purchasing", KeyOverReceiptPct, `2.5`},
		{"pos", "anything", `1`},
	}
	for _, tc := range good {
		if err := Validate(tc.category, tc.key, tc.value); err != nil {
			t.Errorf("%s.%s = %s: %v", tc.category, tc.key, tc.value, err)
		}
	}
}

func TestReadsCountAlertAndWarehouseSettings(t *testing.T) {
	saved := rows{
		setting("inventory", KeyBlindCounts, "true"),
		setting("inventory", KeyLowStockAlertRoles, `["manager","inventory_staff","manager"]`),
		setting("purchasing", KeyDefaultWarehouse, `"9b2f6c1e-1d2a-4c3b-8e4f-5a6b7c8d9e0f"`),
	}
	inv, err := ReadInventory(context.Background(), saved, "t1", "c1")
	if err != nil || !inv.BlindCounts || !reflect.DeepEqual(inv.LowStockAlertRoles, []string{"manager", "inventory_staff"}) {
		t.Fatalf("inventory = %+v, %v", inv, err)
	}
	pur, _ := ReadPurchasing(context.Background(), saved, "t1", "c1")
	if pur.DefaultWarehouseID != "9b2f6c1e-1d2a-4c3b-8e4f-5a6b7c8d9e0f" {
		t.Fatalf("purchasing = %+v", pur)
	}
	for _, bad := range []struct{ category, key, value string }{
		{"inventory", KeyBlindCounts, `"on"`},
		{"inventory", KeyLowStockAlertRoles, `"manager"`},
		{"inventory", KeyLowStockAlertRoles, `["bad role!"]`},
		{"purchasing", KeyDefaultWarehouse, `"no spaces allowed"`},
	} {
		if err := Validate(bad.category, bad.key, bad.value); err == nil {
			t.Errorf("%s.%s = %s was accepted", bad.category, bad.key, bad.value)
		}
	}
	for _, good := range []struct{ category, key, value string }{
		{"inventory", KeyLowStockAlertRoles, `[]`},
		{"purchasing", KeyDefaultWarehouse, `""`},
	} {
		if err := Validate(good.category, good.key, good.value); err != nil {
			t.Errorf("%s.%s = %s: %v", good.category, good.key, good.value, err)
		}
	}
}

// The two prefixes are judged against each other, not against the default:
// a company whose scale prints 9… may print its own codes under 20….
func TestCheckBarcodePrefixes(t *testing.T) {
	for _, tc := range []struct {
		barcode, weighted string
		collide           bool
	}{
		{"21", "", true},     // the default weighed prefix is 2
		{"622", "", false},   //
		{"", "2", false},     // no in-store prefix collides with nothing
		{"20", "9", false},   // not the default any more
		{"91", "9", true},    // a printed code would read as a weighed item
		{"2", "21", true},    // and the other way round
		{"622", "21", false}, //
	} {
		err := CheckBarcodePrefixes(tc.barcode, tc.weighted)
		if (err != nil) != tc.collide {
			t.Errorf("barcode %q with weighed %q: err = %v, want collision %v", tc.barcode, tc.weighted, err, tc.collide)
		}
	}
}
