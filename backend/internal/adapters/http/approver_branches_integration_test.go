//go:build integration

package http_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	authcapabilities "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The branches a stored role is limited to reach the check of an approver who
// is not the caller: at a till of another branch their role does not count.
func TestApproverLimitedToAnotherBranchDoesNotCountAtATill(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	userID := uuid.NewString()
	b.exec(b.ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status) VALUES ($1, $2, $3, 'x', 'Branch Manager', 'active')`,
		userID, b.tenantID, userID+"@example.test")
	b.exec(b.ctx, `INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, warehouse_ids, is_active) VALUES ($1, $2, $3, $4, 'manager', $5, true)`,
		uuid.NewString(), userID, b.tenantID, b.companyID, []string{b.warehouse("Other branch")})
	authz := authcapabilities.NewAuthorizationPort(b.crud, authcapabilities.NewAuthcorePermissionEngine())
	ask := plugincaps.AuthorizeRequest{UserID: userID, TenantID: b.tenantID, CompanyID: b.companyID, Resource: "sale", Action: "view"}
	caller := tenant.Scope{TenantID: b.tenantID, CompanyID: b.companyID, UserID: "it-cashier", Role: "cashier"}
	require.True(t, authz.Authorize(tenant.WithScope(b.ctx, caller), ask).Allowed)
	caller.TillRegisterID = b.create("Register", map[string]any{"name": "Till", "code": "T-" + userID[:8], "warehouse_id": b.warehouse("This branch"), "status": "active"})
	require.False(t, authz.Authorize(tenant.WithScope(b.ctx, caller), ask).Allowed)
}
