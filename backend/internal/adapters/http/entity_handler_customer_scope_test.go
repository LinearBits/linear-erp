package http

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestEntityCustomerScopeBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, entity, customerID string
		write, allowed           bool
	}{
		{name: "linked sales", entity: "Sale", customerID: "customer-1", allowed: true},
		{name: "unlinked sales", entity: "Sale"},
		{name: "unsupported entity", entity: "Product", customerID: "customer-1"},
		{name: "write", entity: "Sale", customerID: "customer-1", write: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := tenant.WithScope(t.Context(), tenant.Scope{
				Role: "customer", TenantID: "tenant-1", CompanyID: "company-1", CustomerID: tc.customerID,
			})
			if err := validateEntityScope(ctx, tc.entity, tc.write); (err == nil) != tc.allowed {
				t.Fatalf("allowed=%v error=%v", tc.allowed, err)
			}
		})
	}
}
