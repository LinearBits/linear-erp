package possettings

import (
	"context"
	"maps"
	"slices"
	"testing"
)

func posRows(rows ...map[string]any) rowsLister {
	for _, row := range rows {
		row["category"], row["company_id"] = Category, "c1"
	}
	return rows
}

func TestKitchenPrinters(t *testing.T) {
	ctx := context.Background()
	got, err := Read(ctx, posRows(
		map[string]any{"setting_key": "kitchen_printer_kitchen", "setting_value": `"192.168.1.50:9101"`},
		map[string]any{"setting_key": "kitchen_printer_bar", "setting_value": `"TILL"`},
		map[string]any{"setting_key": "kitchen_printer_grill", "setting_value": `""`},
		map[string]any{"setting_key": "kitchen_printer_pastry", "setting_value": `"http://10.0.0.5"`},
		map[string]any{"setting_key": KeyKitchenPaperNarrow, "setting_value": "true"},
	), "t1", "c1")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"kitchen": "192.168.1.50:9101", "bar": KitchenPrinterTill}
	if !maps.Equal(got.KitchenPrinters.ByStation(), want) || !got.KitchenPaperNarrow {
		t.Fatalf("printers = %v narrow=%v, want %v on narrow paper", got.KitchenPrinters.ByStation(), got.KitchenPaperNarrow, want)
	}
	if printers := Defaults.KitchenPrinters.ByStation(); len(printers) != 0 {
		t.Fatalf("a company that set nothing prints no kitchen tickets, got %v", printers)
	}

	for _, ok := range []string{`""`, `"till"`, `"192.168.1.50"`, `"192.168.1.50:9100"`, `"kitchen-printer.local"`} {
		if err := ValidateRow("pos", "kitchen_printer_grill", ok); err != nil {
			t.Fatalf("%s refused: %v", ok, err)
		}
	}
	for _, bad := range []string{`"http://192.168.1.50"`, `"192.168.1.50:80"`, `"192.168.1.50:"`, `"two words"`, "true", "9100"} {
		if err := ValidateRow("pos", "kitchen_printer_grill", bad); err == nil {
			t.Fatalf("%s accepted", bad)
		}
	}
	if err := ValidateRow("pos", "kitchen_printer_sushi", `"till"`); err == nil {
		t.Fatal("a station that does not exist was accepted")
	}
}

func TestServiceCharge(t *testing.T) {
	ctx := context.Background()
	for _, orderType := range []string{"", OrderDineIn, OrderTakeaway, OrderDelivery} {
		if Defaults.ServiceCharge.AppliesTo(orderType) {
			t.Fatalf("a company that set nothing charges %q", orderType)
		}
	}
	got, err := Read(ctx, posRows(
		map[string]any{"setting_key": KeyServiceChargePct, "setting_value": "12.5"},
		map[string]any{"setting_key": KeyServiceChargeDelivery, "setting_value": "true"},
		map[string]any{"setting_key": KeyServiceChargeTaxed, "setting_value": "false"},
	), "t1", "c1")
	if err != nil {
		t.Fatal(err)
	}
	charge := got.ServiceCharge
	if charge.Pct != 12.5 || charge.Taxed || !slices.Equal(charge.OrderTypes(), []string{OrderDineIn, OrderDelivery}) {
		t.Fatalf("service charge = %+v", charge)
	}
	if charge.AppliesTo("") || charge.AppliesTo(OrderTakeaway) {
		t.Fatal("an order without a type, or a takeaway, was charged")
	}
	if out, _ := Read(ctx, posRows(map[string]any{"setting_key": KeyServiceChargePct, "setting_value": "140"}), "t1", "c1"); out != Defaults {
		t.Fatalf("a percentage over 100 was used: %+v", out.ServiceCharge)
	}
	for key, value := range map[string]string{KeyServiceChargePct: "101", KeyServiceChargeDineIn: "1", KeyServiceChargeTaxed: `"yes"`} {
		if err := ValidateRow("pos", key, value); err == nil {
			t.Fatalf("%s = %s accepted", key, value)
		}
	}
	for key, value := range map[string]string{KeyServiceChargePct: "10", KeyServiceChargeTakeaway: "true"} {
		if err := ValidateRow("pos", key, value); err != nil {
			t.Fatalf("%s = %s refused: %v", key, value, err)
		}
	}
}

func TestOrderType(t *testing.T) {
	for raw, want := range map[string]string{"": "", " Dine_In ": OrderDineIn, "takeaway": OrderTakeaway, "delivery": OrderDelivery} {
		if got, ok := OrderType(raw); !ok || got != want {
			t.Fatalf("OrderType(%q) = %q, %v", raw, got, ok)
		}
	}
	if _, ok := OrderType("drive_through"); ok {
		t.Fatal("an unknown order type was accepted")
	}
}
