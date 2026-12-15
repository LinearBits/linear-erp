package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestCustomerBalanceOwnershipBeforeLookup(t *testing.T) {
	svc := &DefaultService{}
	for _, customerID := range []string{"other", ""} {
		ctx := tenant.WithScope(t.Context(), tenant.Scope{Role: "customer", TenantID: "tenant-1", CustomerID: customerID})
		if _, err := svc.GetBalance(ctx, "tenant-1", "customer-1"); err == nil {
			t.Fatal("foreign or unlinked customer must be denied before repository lookup")
		}
	}
}
