package authcore

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A company-scoped role whose session names no company used to list every
// company's rows while a get by id refused them.
func TestCompanyDataScopeWithoutCompanyMatchesNoRecords(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{Role: "viewer", TenantID: "t1", UserID: "u1"})
	filters := ApplyDataScopeToFilters(ctx, "Invoice", nil)
	if filters["id"] != noRecordID {
		t.Fatalf("company scope without a company must list nothing: %#v", filters)
	}
	if PassesDataScope(ctx, "Invoice", map[string]any{"company_id": "c1"}) {
		t.Fatal("company scope without a company cannot read a record")
	}
}

func TestParseRoleDataScope(t *testing.T) {
	for raw, want := range map[string]string{
		`{"type":"own"}`: "own",
		`own`:            "own",
		`"Company"`:      "company",
	} {
		got, err := parseRoleDataScope([]byte(raw))
		if err != nil || got["type"] != want {
			t.Errorf("parseRoleDataScope(%s) = %v, %v; want type %q", raw, got, err, want)
		}
	}
	if _, err := parseRoleDataScope([]byte(`[1]`)); err == nil {
		t.Error("an array is not a data scope")
	}
}
