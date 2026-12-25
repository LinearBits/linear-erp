//go:build integration

package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestAttachOwnerToTenantRejectsCrossTenantAndStaleDefaults(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	repo := NewRepository(pool)
	firstUserID := uuid.NewString()
	secondUserID := uuid.NewString()
	email := firstUserID + "@example.test"
	tenantID := uuid.NewString()

	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Owner attach safety test')`, tenantID); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM workspace_members WHERE id = ANY($1::uuid[])`, []string{firstUserID, secondUserID})
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	if _, err := pool.Exec(ctx, `INSERT INTO workspace_members (id, email, password_hash) VALUES ($1, $3, 'test-only'), ($2, $4, 'test-only')`, firstUserID, secondUserID, email, strings.ToUpper(email)); err != nil {
		t.Fatalf("insert admins: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workspace_members SET tenant_id = $2 WHERE id = $1`, firstUserID, tenantID); err != nil {
		t.Fatalf("assign first admin: %v", err)
	}
	staleTenantID := uuid.NewString()
	staleCompanyID := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Other owner tenant')`, staleTenantID); err != nil {
		t.Fatalf("insert other tenant: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Other owner company', 'EGP')`, staleCompanyID, staleTenantID); err != nil {
		t.Fatalf("insert other company: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM workspace_members WHERE id = $1`, secondUserID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM companies WHERE id = $1`, staleCompanyID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = $1`, staleTenantID)
	})
	if _, err := pool.Exec(ctx, `UPDATE workspace_members SET default_tenant_id = $2, default_company_id = $3 WHERE id = $1`, secondUserID, staleTenantID, staleCompanyID); err != nil {
		t.Fatalf("set stale admin defaults: %v", err)
	}
	if err := repo.AttachOwnerToTenant(ctx, secondUserID, uuid.NewString(), uuid.NewString()); !errors.Is(err, ErrOwnerTenantConflict) {
		t.Fatalf("stale-default attach error = %v", err)
	}
	var secondTenantID string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(tenant_id::text, '') FROM workspace_members WHERE id = $1`, secondUserID).Scan(&secondTenantID); err != nil {
		t.Fatalf("read stale-default admin tenant: %v", err)
	}
	if secondTenantID != "" {
		t.Fatalf("stale-default admin was attached to tenant %q", secondTenantID)
	}
	if err := repo.AttachOwnerToTenant(ctx, firstUserID, uuid.NewString(), uuid.NewString()); !errors.Is(err, ErrOwnerTenantConflict) {
		t.Fatalf("cross-tenant attach error = %v", err)
	}
}
