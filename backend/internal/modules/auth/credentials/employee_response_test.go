package credentials

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestEmployeeResponse_OwnRecordKeepsCompensation(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "u1", EmployeeID: "e1", Role: "cashier",
	})
	out := employeeResponse(ctx, map[string]any{"id": "e1", "salary": 10, "pos_pin_hash": "x"})
	if out["salary"] != 10 {
		t.Errorf("own compensation must stay visible, got %#v", out)
	}
	if _, present := out["pos_pin_hash"]; present {
		t.Error("PIN hash must be stripped")
	}
	if employeeResponse(ctx, nil) != nil {
		t.Error("nil employee stays nil")
	}
}
