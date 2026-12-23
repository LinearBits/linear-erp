package authcore

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestStripReadRestrictedFields_VendorBankDetails(t *testing.T) {
	row := map[string]any{
		"id": "v-1", "name": "Acme", "tax_id": "T1", "iban": "EG12", "bank_account_number": "12", "bank_name": "NBE", "swift": "NBEGEGCX",
		"raw_payload": map[string]any{"iban": "EG12", "name": "Acme"},
	}
	read := func(role string) map[string]any {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c", UserID: "u", Role: role})
		return StripReadRestrictedFields(ctx, "Vendor", row)
	}
	for _, role := range []string{"inventory_manager", "inventory_staff", "sales_rep", "viewer"} {
		got := read(role)
		for _, field := range []string{"iban", "bank_account_number", "bank_name", "swift"} {
			if _, seen := got[field]; seen {
				t.Errorf("%s reads %s", role, field)
			}
		}
		if got["name"] != "Acme" || got["tax_id"] != "T1" {
			t.Errorf("%s lost the rest of the supplier: %v", role, got)
		}
		if raw, _ := got["raw_payload"].(map[string]any); raw["iban"] != nil {
			t.Errorf("%s reads the IBAN in raw_payload", role)
		}
	}
	for _, role := range []string{"accountant", "manager", "company_admin", "tenant_admin"} {
		if read(role)["iban"] != "EG12" {
			t.Errorf("%s cannot read the account it pays", role)
		}
	}
	if row["iban"] != "EG12" {
		t.Error("the input row was mutated")
	}
}
