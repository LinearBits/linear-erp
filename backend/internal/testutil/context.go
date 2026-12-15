package testutil

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func defaultScope() tenant.Scope {
	return tenant.Scope{
		TenantID:     "tenant-test",
		CompanyID:    "company-test",
		UserID:       "user-test",
		Role:         "admin",
		BaseRoleType: "tenant_admin",
	}
}

// AdminContext returns a context with an admin-scoped tenant for test use.
func AdminContext(tb testing.TB) context.Context {
	tb.Helper()
	return tenant.WithScope(context.Background(), defaultScope())
}

// ScopedContext returns a context with the given scope values.
func ScopedContext(tb testing.TB, tenantID, companyID, userID, role string) context.Context {
	tb.Helper()
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  tenantID,
		CompanyID: companyID,
		UserID:    userID,
		Role:      role,
	})
}

// RefundScope returns a tenant scope with refund-capable admin limits for return tests.
func RefundScope() tenant.Scope {
	return tenant.Scope{
		TenantID:     "t1",
		CompanyID:    "c1",
		UserID:       "u1",
		Role:         "admin",
		BaseRoleType: "tenant_admin",
	}
}
