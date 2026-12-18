package types

import "testing"

func TestPinRecord_IsAllowedOn(t *testing.T) {
	cases := []struct {
		name        string
		rec         PinRecord
		warehouseID string
		registerID  string
		want        bool
	}{
		{
			name:        "unrestricted cashier allowed anywhere",
			rec:         PinRecord{},
			warehouseID: "wh-downtown",
			registerID:  "reg-1",
			want:        true,
		},
		{
			name:        "warehouse-scoped cashier allowed on matching warehouse",
			rec:         PinRecord{AllowedWarehouseIDs: []string{"wh-downtown", "wh-airport"}},
			warehouseID: "wh-downtown",
			registerID:  "reg-1",
			want:        true,
		},
		{
			name:        "warehouse-scoped cashier denied on other warehouse",
			rec:         PinRecord{AllowedWarehouseIDs: []string{"wh-downtown"}},
			warehouseID: "wh-mall",
			registerID:  "reg-2",
			want:        false,
		},
		{
			name:        "warehouse-scoped cashier denied when register has no warehouse",
			rec:         PinRecord{AllowedWarehouseIDs: []string{"wh-downtown"}},
			warehouseID: "",
			registerID:  "reg-1",
			want:        false,
		},
		{
			name:        "register-scoped cashier allowed on matching register",
			rec:         PinRecord{AllowedRegisterIDs: []string{"reg-1", "reg-3"}},
			warehouseID: "wh-downtown",
			registerID:  "reg-3",
			want:        true,
		},
		{
			name:        "register-scoped cashier denied on other register",
			rec:         PinRecord{AllowedRegisterIDs: []string{"reg-1"}},
			warehouseID: "wh-downtown",
			registerID:  "reg-2",
			want:        false,
		},
		{
			name: "combined warehouse and register restrictions require both to match",
			rec: PinRecord{
				AllowedWarehouseIDs: []string{"wh-downtown"},
				AllowedRegisterIDs:  []string{"reg-1"},
			},
			warehouseID: "wh-downtown",
			registerID:  "reg-2",
			want:        false,
		},
		{
			name: "combined warehouse and register restrictions pass when both match",
			rec: PinRecord{
				AllowedWarehouseIDs: []string{"wh-downtown"},
				AllowedRegisterIDs:  []string{"reg-1"},
			},
			warehouseID: "wh-downtown",
			registerID:  "reg-1",
			want:        true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.rec.IsAllowedOn(tc.warehouseID, tc.registerID); got != tc.want {
				t.Fatalf("IsAllowedOn(%q, %q) = %t, want %t", tc.warehouseID, tc.registerID, got, tc.want)
			}
		})
	}
}
