//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	systemrepo "github.com/LinearBits/linear-erp/internal/modules/system/repository"
	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A workspace a platform operator provisions belongs to the owner it names:
// a LinearBits member account for that email becomes its tenant admin. A
// double submit makes one workspace, and the owner cannot be given a second.
func TestProvisionTenantByAnOperatorCreatesOneOwnedWorkspace(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	svc := NewService(provisioningDeps(pool), nil, systemrepo.NewRepository(pool)).(*DefaultService)

	operatorID := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO workspace_members (id, email, password_hash, full_name, is_platform_operator) VALUES ($1, $2, 'x', 'Operator', true)`,
		operatorID, operatorID+"@example.test"); err != nil {
		t.Fatalf("insert operator: %v", err)
	}
	ownerEmail := "owner-" + uuid.NewString()[:8] + "@example.test"
	host := "operated-" + uuid.NewString()[:8]
	t.Cleanup(func() {
		c := context.Background()
		var tenantID string
		_ = pool.QueryRow(c, `SELECT COALESCE(id::text, '') FROM tenants WHERE lower(host) = $1`, host).Scan(&tenantID)
		_, _ = pool.Exec(c, `DELETE FROM user_roles WHERE member_id IN (SELECT id FROM workspace_members WHERE lower(email) = $1)`, ownerEmail)
		_, _ = pool.Exec(c, `UPDATE workspace_members SET employee_id = NULL WHERE lower(email) = $1`, ownerEmail)
		if tenantID != "" {
			for _, table := range []string{"employees", "registers", "warehouses", "tenant_modules"} {
				_, _ = pool.Exec(c, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
			}
		}
		_, _ = pool.Exec(c, `DELETE FROM workspace_members WHERE lower(email) = $1 OR id = $2`, ownerEmail, operatorID)
		if tenantID != "" {
			_, _ = pool.Exec(c, `DELETE FROM companies WHERE tenant_id = $1`, tenantID)
			_, _ = pool.Exec(c, `DELETE FROM tenants WHERE id = $1`, tenantID)
		}
	})
	opCtx := tenant.WithScope(ctx, tenant.Scope{UserID: operatorID, Role: "platform_admin"})
	req := types.ProvisionTenantRequest{StoreName: "Operated Shop", Host: host, Currency: "USD", OwnerEmail: ownerEmail}

	type result struct {
		res *types.ProvisionTenantResponse
		err error
	}
	done := make(chan result, 2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			<-start
			res, err := svc.ProvisionTenant(opCtx, req)
			done <- result{res, err}
		}()
	}
	close(start)
	var tenantIDs []string
	for range 2 {
		r := <-done
		if r.err != nil {
			t.Fatalf("operator provisioning: %v", r.err)
		}
		tenantIDs = append(tenantIDs, r.res.TenantID)
	}
	if tenantIDs[0] != tenantIDs[1] {
		t.Fatalf("a double submit created two workspaces: %v", tenantIDs)
	}

	var owners, tenants int
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM workspace_members u
		          JOIN user_roles ur ON ur.member_id = u.id AND ur.tenant_id = u.tenant_id AND ur.company_id IS NULL AND ur.role_type = 'tenant_admin'
		          JOIN tenants t ON t.id = u.tenant_id AND t.created_by_id = u.id::text
		         WHERE lower(u.email) = $1 AND u.linearbits_member AND u.tenant_id = $2::uuid),
		       (SELECT count(*) FROM tenants WHERE lower(host) = $3)`, ownerEmail, tenantIDs[0], host).Scan(&owners, &tenants); err != nil {
		t.Fatalf("load owner: %v", err)
	}
	if owners != 1 || tenants != 1 {
		t.Fatalf("owners = %d tenants = %d, want the named owner's one workspace", owners, tenants)
	}

	second := req
	second.Host = "second-" + uuid.NewString()[:8]
	if _, err := svc.ProvisionTenant(opCtx, second); apperr.HTTPStatus(err) != 409 {
		t.Fatalf("a second workspace for the same owner: err = %v, want 409", err)
	}

	if _, err := svc.ProvisionTenant(opCtx, types.ProvisionTenantRequest{StoreName: "Operated Shop", Host: "x-" + host, Currency: "USD", OwnerEmail: operatorID + "@example.test"}); apperr.HTTPStatus(err) != 409 {
		t.Fatalf("an operator named as owner: err = %v, want 409", err)
	}
	var duplicate bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM workspace_members
		 WHERE lower(email) = $1 AND deleted_at IS NULL AND NOT is_platform_operator
		UNION ALL SELECT 1 FROM tenants WHERE lower(host) = $2
	)`, operatorID+"@example.test", "x-"+host).Scan(&duplicate); err != nil {
		t.Fatal(err)
	}
	if duplicate {
		t.Fatal("refused provisioning created a workspace or a second account for the operator")
	}
}
