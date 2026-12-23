package service

import (
	"context"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func bankGuardService(t *testing.T) *Service {
	t.Helper()
	deps, _ := depstest.Stored(t, "Vendor", map[string]any{"id": "v-1", "name": "Acme", "status": "active"})
	deps.Registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return New(deps)
}

func as(role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c", UserID: "u", Role: role})
}

// Bank details decide where a payment goes: only vendorbank:edit sets them,
// and a role that may edit suppliers without it is refused on every field.
func TestVendorBankDetails_NeedTheirOwnRight(t *testing.T) {
	svc := bankGuardService(t)
	for _, field := range []string{"bank_name", "bank_account_number", "iban", "swift"} {
		if err := svc.NormalizeUpdate(as("inventory_manager"), "v-1", map[string]any{field: "x"}); !apperr.IsForbidden(err) {
			t.Errorf("inventory manager setting %s: err = %v, want forbidden", field, err)
		}
	}
	if err := svc.NormalizeUpdate(as("inventory_manager"), "v-1", map[string]any{"iban": nil}); !apperr.IsForbidden(err) {
		t.Errorf("clearing an IBAN without the right: err = %v, want forbidden", err)
	}
	if err := svc.NormalizeUpdate(as("inventory_manager"), "v-1", map[string]any{"phone": "123", "tax_id": "100 200"}); err != nil {
		t.Errorf("the rest of the supplier stays editable: %v", err)
	}
	if err := svc.NormalizeCreate(as("inventory_manager"), map[string]any{"name": "New", "currency": "EGP", "iban": "", "swift": nil}); err != nil {
		t.Errorf("a new supplier with blank bank fields: %v", err)
	}
	if err := svc.NormalizeUpdate(as("manager"), "v-1", map[string]any{"bank_name": " NBE "}); err != nil {
		t.Errorf("a manager sets bank details: %v", err)
	}
}

func TestNormalizeBankDetails(t *testing.T) {
	data := map[string]any{"iban": "eg38 0019 0005 0000 0000 2631 8000 2", "swift": "nbegegcx", "bank_account_number": " 12-34 ", "bank_name": " "}
	if err := normalizeBankDetails(data); err != nil {
		t.Fatal(err)
	}
	if data["iban"] != "EG380019000500000000263180002" || data["swift"] != "NBEGEGCX" || data["bank_account_number"] != "12-34" || data["bank_name"] != nil {
		t.Fatalf("normalized = %#v", data)
	}
	for _, bad := range []map[string]any{
		{"iban": "EG380019000500000000263180020"}, // two digits swapped
		{"iban": "1234"},
		{"swift": "NBE"},
	} {
		if err := normalizeBankDetails(bad); err == nil {
			t.Errorf("%v: err = %v, want it refused", bad, err)
		}
	}
}

func TestNormalizeVendor_TaxTreatmentAndNumbers(t *testing.T) {
	ctx := context.Background()
	created := map[string]any{"name": "Acme", "currency": "EGP", "tax_id": " 123 456 789 ", "registration_number": " ", "city": " Cairo "}
	if err := NormalizeVendorCreate(ctx, created); err != nil {
		t.Fatal(err)
	}
	if created["tax_treatment"] != "standard" || created["tax_id"] != "123 456 789" || created["registration_number"] != nil || created["city"] != "Cairo" {
		t.Fatalf("created = %#v", created)
	}
	patch := map[string]any{"phone": "1"}
	if err := NormalizeVendorUpdate(ctx, patch); err != nil {
		t.Fatal(err)
	}
	if _, set := patch["tax_treatment"]; set {
		t.Fatal("an unrelated update resets the tax treatment")
	}
	cleared := map[string]any{"tax_id": "", "tax_treatment": "Exempt"}
	if err := NormalizeVendorUpdate(ctx, cleared); err != nil || cleared["tax_id"] != nil || cleared["tax_treatment"] != "exempt" {
		t.Fatalf("cleared = %#v, %v", cleared, err)
	}
	if err := NormalizeVendorUpdate(ctx, map[string]any{"tax_treatment": "none"}); err == nil || !strings.Contains(err.Error(), "tax_treatment") {
		t.Fatalf("unknown treatment: err = %v", err)
	}
}
