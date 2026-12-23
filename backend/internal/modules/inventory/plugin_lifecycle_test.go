package inventory

import (
	"slices"
	"testing"
)

func entityLifecycleByName(name string) (allowed []string, defaultStatus string, required []string, ok bool) {
	for _, e := range inventoryManifest.Entities {
		if e.Name == name {
			return e.AllowedStatuses, e.DefaultStatus, e.RequiredFields, true
		}
	}
	return nil, "", nil, false
}

func TestInventoryManifestEntityLifecycle(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		wantDefault   string
		wantStatuses  []string
		wantRequired  []string
		requireStatus bool
	}{
		{name: "warehouse", wantRequired: []string{"name", "code"}},
		{name: "stocklevel", wantRequired: []string{"product_id", "warehouse_id", "quantity_on_hand"}},
		{name: "stockmovement", wantRequired: []string{"warehouse_id", "quantity"}},
		{name: "stockadjustment", wantRequired: []string{"adjustment_number", "warehouse_id"}},
		{name: "stockreservation", wantDefault: "active", wantStatuses: []string{"active", "released", "fulfilled", "expired"}, wantRequired: []string{"product_id", "warehouse_id"}, requireStatus: true},
		{name: "stocktransfer", wantDefault: "draft", wantStatuses: []string{"draft", "in_transit", "received", "cancelled"}, wantRequired: []string{"from_warehouse_id", "to_warehouse_id"}, requireStatus: true},
		{name: "stockcount", wantDefault: "draft", wantStatuses: []string{"draft", "in_progress", "completed", "approved", "cancelled"}, wantRequired: []string{"warehouse_id"}, requireStatus: true},
		{name: "goodsreceipt", wantDefault: "draft", wantStatuses: []string{"draft", "received"}, wantRequired: []string{"receipt_number", "warehouse_id"}, requireStatus: true},
		{name: "batch", wantDefault: "active", wantStatuses: []string{"active", "depleted", "on_hold"}, wantRequired: []string{"product_id"}, requireStatus: true},
		{name: "serialnumber", wantDefault: "available", wantStatuses: []string{"available", "reserved", "sold", "returned", "in_repair", "retired", "in_transit", "written_off"}, wantRequired: []string{"product_id"}, requireStatus: true},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			allowed, def, required, ok := entityLifecycleByName(tc.name)
			if !ok {
				t.Fatalf("entity %q missing from inventory manifest", tc.name)
			}
			if tc.requireStatus {
				if def != tc.wantDefault {
					t.Fatalf("DefaultStatus = %q, want %q", def, tc.wantDefault)
				}
				if len(allowed) != len(tc.wantStatuses) {
					t.Fatalf("AllowedStatuses = %#v, want %#v", allowed, tc.wantStatuses)
				}
				for i, s := range tc.wantStatuses {
					if allowed[i] != s {
						t.Fatalf("AllowedStatuses[%d] = %q, want %q", i, allowed[i], s)
					}
				}
			}
			for _, want := range tc.wantRequired {
				foundRequired := false
				for _, field := range required {
					if field == want {
						foundRequired = true
						break
					}
				}
				if !foundRequired {
					t.Fatalf("RequiredFields = %#v, want to include %q", required, want)
				}
			}
		})
	}
}

// The till looks a scanned serial up by its value; without the filter the
// request is refused and only the first page of a product's serials matches.
func TestSerialNumbersCanBeFilteredBySerial(t *testing.T) {
	for _, e := range inventoryManifest.Entities {
		if e.Name != "serialnumber" {
			continue
		}
		for _, field := range e.AllowedFilterFields {
			if field == "serial" {
				return
			}
		}
		t.Fatalf("serial number filters = %v, want serial", e.AllowedFilterFields)
	}
	t.Fatal("serialnumber entity not declared")
}

// A stock form offers the serials of the warehouse stock leaves; without the
// filter it reads the product's serials of every warehouse and misses the
// ones past its first page.
func TestSerialNumbersCanBeFilteredByWarehouse(t *testing.T) {
	for _, e := range inventoryManifest.Entities {
		if e.Name != "serialnumber" {
			continue
		}
		if !slices.Contains(e.AllowedFilterFields, "warehouse_id") {
			t.Fatalf("serial number filters = %v, want warehouse_id", e.AllowedFilterFields)
		}
		return
	}
	t.Fatal("serialnumber entity not declared")
}

// The transfer and count detail screens list the lines of one document; without
// the parent filter the request is refused and the screen shows no lines.
func TestDocumentLinesCanBeFilteredByTheirParent(t *testing.T) {
	want := map[string]string{"stocktransferitem": "stock_transfer_id", "stockcountitem": "stock_count_id"}
	for _, e := range inventoryManifest.Entities {
		parent, ok := want[e.Name]
		if !ok {
			continue
		}
		delete(want, e.Name)
		if !slices.Contains(e.AllowedFilterFields, parent) {
			t.Errorf("%s filters = %v, want %s", e.Name, e.AllowedFilterFields, parent)
		}
	}
	if len(want) != 0 {
		t.Fatalf("entities not declared: %v", want)
	}
}

// The catalog reads stock levels of many products sorted by product, so a read
// cut short knows which products it covered whole.
func TestInventoryListsSortTheWayThePagesAsk(t *testing.T) {
	want := map[string][]string{
		"stocklevel": {"product_id", "quantity_available"},
		"batch":      {"expiry_date"},
	}
	for _, e := range inventoryManifest.Entities {
		fields, ok := want[e.Name]
		if !ok {
			continue
		}
		for _, f := range fields {
			if !slices.Contains(e.AllowedSortFields, f) {
				t.Errorf("%s sorts = %v, want %s", e.Name, e.AllowedSortFields, f)
			}
		}
		delete(want, e.Name)
	}
	for name := range want {
		t.Errorf("%s entity not declared", name)
	}
}
