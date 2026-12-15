package sales

import (
	"testing"
)

func entityLifecycleByName(name string) (allowed []string, defaultStatus string, required []string, ok bool) {
	for _, e := range salesManifest.Entities {
		if e.Name == name {
			return e.AllowedStatuses, e.DefaultStatus, e.RequiredFields, true
		}
	}
	return nil, "", nil, false
}

func TestSalesManifestEntityLifecycle(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		wantDefault  string
		wantStatuses []string
		wantRequired []string
	}{
		{
			name:         "salesorder",
			wantDefault:  "pending",
			wantStatuses: []string{"pending", "pending_approval", "confirmed", "processing", "invoiced", "cancelled"},
			wantRequired: []string{"customer_id"},
		},
		{
			name:         "quotation",
			wantDefault:  "draft",
			wantStatuses: []string{"draft", "sent", "accepted", "rejected", "expired", "converted", "cancelled"},
			wantRequired: []string{"customer_id"},
		},
		{
			name:         "sale",
			wantDefault:  "pending",
			wantStatuses: []string{"pending", "completed", "cancelled", "voided", "refunded", "partially_refunded"},
			wantRequired: []string{"sale_date", "customer_id", "total", "items"},
		},
		{
			name:         "return",
			wantDefault:  "completed",
			wantStatuses: []string{"completed"},
			wantRequired: []string{"sale_id"},
		},
		{
			name:         "coupon",
			wantDefault:  "active",
			wantStatuses: []string{"active", "inactive"},
			wantRequired: []string{"code"},
		},
		{
			name:         "pricelist",
			wantDefault:  "active",
			wantStatuses: []string{"active", "inactive"},
			wantRequired: []string{"name"},
		},
		{
			name:         "parkedorder",
			wantDefault:  "parked",
			wantStatuses: []string{"parked", "retrieved", "voided"},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			allowed, def, required, ok := entityLifecycleByName(tc.name)
			if !ok {
				t.Fatalf("entity %q missing from sales manifest", tc.name)
			}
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

func TestSalesManifestReturnIsReadOnly(t *testing.T) {
	found := map[string]bool{"return": false, "saleitem": false, "salepromotionclaim": false, "couponredemption": false, "receipt": false}
	for _, entity := range salesManifest.Entities {
		if _, ok := found[entity.Name]; !ok {
			continue
		}
		if !entity.ReadOnly {
			t.Fatalf("%s must refuse generic writes", entity.Name)
		}
		found[entity.Name] = true
	}
	for name, ok := range found {
		if !ok {
			t.Fatalf("%s entity missing from sales manifest", name)
		}
	}
}
