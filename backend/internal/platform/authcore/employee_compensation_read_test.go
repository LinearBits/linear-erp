package authcore

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestStripReadRestrictedFields_EmployeeCompensation(t *testing.T) {
	row := map[string]any{"id": "emp-2", "user_id": "u-2", "full_name": "Bea", "salary": 9000.0, "bank_account_number": "EG12", "social_security_number": "29801", "tax_id": "T1"}
	read := func(role, userID, employeeID string) map[string]any {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c", UserID: userID, EmployeeID: employeeID, Role: role})
		return StripReadRestrictedFields(ctx, "Employee", row)
	}
	if got := read("sales_rep", "u-1", "emp-1"); got["salary"] != nil || got["bank_account_number"] != nil || got["social_security_number"] != nil || got["full_name"] != "Bea" {
		t.Fatalf("colleague with employee:view saw pay/bank fields: %v", got)
	}
	if got := read("sales_rep", "u-2", "emp-2"); got["salary"] != 9000.0 {
		t.Fatalf("employee cannot see own salary: %v", got)
	}
	if got := read("manager", "u-1", "emp-1"); got["salary"] != 9000.0 {
		t.Fatalf("HR editor cannot see salary: %v", got)
	}
	if row["salary"] != 9000.0 {
		t.Fatal("input row was mutated")
	}
}

// The JSON copy of a record (raw_payload, metadata) must not give back a
// field the role may not read.
func TestStripReadRestrictedFields_HidesFieldsInsideRawPayload(t *testing.T) {
	payload := map[string]any{"full_name": "Bea", "salary": 9000.0, "bank_account_number": "EG12"}
	row := map[string]any{"id": "emp-2", "user_id": "u-2", "salary": 9000.0, "raw_payload": payload, "metadata": map[string]any{"salary": 1.0}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c", UserID: "u-1", EmployeeID: "emp-1", Role: "sales_rep"})
	got := StripReadRestrictedFields(ctx, "Employee", row)
	raw, _ := got["raw_payload"].(map[string]any)
	if raw == nil || raw["salary"] != nil || raw["bank_account_number"] != nil || raw["full_name"] != "Bea" {
		t.Fatalf("raw_payload kept hidden pay fields: %v", got["raw_payload"])
	}
	if meta, _ := got["metadata"].(map[string]any); meta["salary"] != nil {
		t.Fatalf("metadata kept salary: %v", meta)
	}
	if payload["salary"] != 9000.0 {
		t.Fatal("input raw_payload was mutated")
	}
}

func TestStripNestedFields_LeavesCleanCopiesAlone(t *testing.T) {
	nested := map[string]any{"a": 1}
	out := map[string]any{"raw_payload": nested, "metadata": "not-a-map"}
	stripNestedFields(out, func(f string) bool { return f == "b" })
	if out["raw_payload"].(map[string]any)["a"] != 1 || out["metadata"] != "not-a-map" {
		t.Fatalf("unexpected change: %v", out)
	}
}
