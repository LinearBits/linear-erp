package authcore

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestRoleRulesReachCustomFields(t *testing.T) {
	grants := map[string]map[string]bool{"customer": {"view": true, "edit": true, "create": true}}
	useRoles(t, fakeRoleDB{
		"some": {grants: grants, fields: map[string]map[string]bool{
			"customer": {"custom_fields.risk": false}, "customer:edit": {"custom_fields.area": false},
		}},
		"none": {grants: grants, fields: map[string]map[string]bool{"customer": {"custom_fields": false}}},
		"all":  {grants: grants},
	})
	record := func() map[string]any {
		return map[string]any{"id": "c1", "full_name": "Amal", "custom_fields": map[string]any{"risk": "late", "area": "North", "floor": 3.0}}
	}
	some, none := withRoles(customGrant("some", "employee")), withRoles(customGrant("none", "employee"))
	stored := record()
	if got := StripReadRestrictedFields(some, "Customer", stored); !reflect.DeepEqual(got["custom_fields"], map[string]any{"area": "North", "floor": 3.0}) {
		t.Errorf("reading: %v", got)
	}
	if !reflect.DeepEqual(stored, record()) {
		t.Errorf("reading changed the record itself: %v", stored)
	}
	if got := StripUnpermittedFields(some, "Customer", record(), ActionEdit); !reflect.DeepEqual(got["custom_fields"], map[string]any{"floor": 3.0}) {
		t.Errorf("writing: %v", got)
	}
	if got := StripReadRestrictedFields(none, "Customer", record()); got["custom_fields"] != nil || got["full_name"] != "Amal" {
		t.Errorf("reading with every own field hidden: %v", got)
	}
	// A filter or a list column names the field with its path.
	if got := StripReadRestrictedFields(some, "Customer", map[string]any{"custom_fields.risk": true, "custom_fields.floor": true}); len(got) != 1 || got["custom_fields.floor"] != true {
		t.Errorf("names: %v", got)
	}
	if got := StripReadRestrictedFields(none, "Customer", map[string]any{"custom_fields.floor": true}); len(got) != 0 {
		t.Errorf("names with every own field hidden: %v", got)
	}
	for name, may := range map[string]bool{
		"some risk": MayWriteField(some, "Customer", "custom_fields.risk", ActionCreate), "some area": MayWriteField(some, "Customer", "custom_fields.area", ActionEdit),
		"none floor": MayWriteField(none, "Customer", "custom_fields.floor", ActionCreate),
	} {
		if may {
			t.Errorf("%s may be written", name)
		}
	}
	// Another role that shows the field shows it.
	if got := StripReadRestrictedFields(withRoles(customGrant("some", "employee"), customGrant("all", "employee")), "Customer", record()); !reflect.DeepEqual(got, record()) {
		t.Errorf("with a second role: %v", got)
	}
}

func TestAPortalCustomerSeesNoCustomFields(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c", UserID: "u", Role: "customer", CustomerID: "c1"})
	record := map[string]any{"id": "c1", "full_name": "Amal", "custom_fields": map[string]any{"risk": "late"}}
	if got := StripReadRestrictedFields(ctx, "Customer", record); got["custom_fields"] != nil || got["full_name"] != "Amal" {
		t.Errorf("reading: %v", got)
	}
	if got := StripUnpermittedFields(ctx, "Customer", record, ActionEdit); got["custom_fields"] != nil {
		t.Errorf("writing: %v", got)
	}
}
