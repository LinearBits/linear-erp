//go:build integration

package auth

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestTrackSessionAndLogoutAcrossCompaniesOnPostgres(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	rlsPool := testutil.OpenIntegrationRLSDBPool(t, ctx)

	tenantID := uuid.NewString()
	coA, coB := "co-a-"+uuid.NewString()[:8], "co-b-"+uuid.NewString()[:8]
	userID, empAID := uuid.NewString(), uuid.NewString()
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1::uuid, 'CrossCo Sessions')`, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM user_sessions WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = admin.Exec(bg, `UPDATE workspace_members SET employee_id = NULL WHERE id = $1::uuid`, userID)
		_, _ = admin.Exec(bg, `DELETE FROM employees WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = admin.Exec(bg, `DELETE FROM workspace_members WHERE id = $1::uuid`, userID)
		_, _ = admin.Exec(bg, `DELETE FROM companies WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id = $1::uuid`, tenantID)
	})
	for _, cid := range []string{coA, coB} {
		if _, err := admin.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, $1, 'EGP')`, cid, tenantID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := admin.Exec(ctx, `
		INSERT INTO workspace_members (id, tenant_id, email, password_hash, default_tenant_id, default_company_id, status, is_active)
		VALUES ($1::uuid, $2::uuid, $3, 'hash', $2::uuid, $4, 'active', true)`,
		userID, tenantID, userID+"@example.test", coA,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `
		INSERT INTO employees (id, tenant_id, company_id, user_id, full_name, employment_status)
		VALUES ($1, $2::uuid, $3, $4, 'Amina CoA', 'active')`,
		empAID, tenantID, coA, userID,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `UPDATE workspace_members SET employee_id = $1 WHERE id = $2::uuid`, empAID, userID); err != nil {
		t.Fatal(err)
	}

	entitywire.ManifestEntities([]pluginkit.Manifest{authManifest})
	entityRepo := repository.NewPostgresEntityRepository(rlsPool)
	userRepo := authrepo.NewUserRepository(rlsPool)
	deps := testDeps(crud.NewCRUDPort(entityRepo), userRepo, nil)
	deps.DB, deps.ReadPool, deps.TxMgr = rlsPool, rlsPool, postgres.NewTxManager(rlsPool)
	deps.Config.TrackSessionMinUpdateSec = 60

	refreshStore := platformauth.NewMemoryRefreshTokenStore()
	svc := NewServices(deps, userRepo, WithRefreshStore(refreshStore))

	// 1. Track heartbeat in company A (binds row to coA + empA).
	ctxA := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: coA, UserID: userID, Role: "company_admin"})
	if _, err := svc.Session.TrackSession(ctxA, types.TrackSessionRequest{
		SessionID: "sess-pg-1", Action: "heartbeat", UserAgent: "agent-1",
	}); err != nil {
		t.Fatalf("TrackSession in coA: %v", err)
	}

	// 2. Switch immediately to company B (no employee in coB) within the throttle window:
	// must NOT be throttled by coA's write and must atomically move company_id=coB, user_id=NULL.
	ctxB := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: coB, UserID: userID, Role: "company_admin"})
	if _, err := svc.Session.TrackSession(ctxB, types.TrackSessionRequest{
		SessionID: "sess-pg-1", Action: "heartbeat", UserAgent: "agent-2",
	}); err != nil {
		t.Fatalf("TrackSession switch to coB: %v", err)
	}

	var gotCo, gotEmp string
	if err := admin.QueryRow(ctx, `
		SELECT COALESCE(company_id, ''), COALESCE(user_id, '')
		  FROM user_sessions WHERE id = 'sess-pg-1' AND tenant_id = $1::uuid`, tenantID).Scan(&gotCo, &gotEmp); err != nil {
		t.Fatal(err)
	}
	if gotCo != coB || gotEmp != "" {
		t.Fatalf("after switch to coB: company_id=%q user_id=%q, want coB and empty user_id", gotCo, gotEmp)
	}

	// 3. Logout from coA while the tracked row now lives in coB must still close sess-pg-1.
	if err := svc.Session.Logout(ctxA, userID, "pg-1", ""); err != nil {
		t.Fatalf("Logout from coA while session lives in coB: %v", err)
	}
	var pg1Status string
	var pg1Active bool
	if err := admin.QueryRow(ctx, `
		SELECT status, is_active FROM user_sessions WHERE id = 'sess-pg-1' AND tenant_id = $1::uuid`, tenantID).Scan(&pg1Status, &pg1Active); err != nil {
		t.Fatal(err)
	}
	if pg1Status != "logged_out" || pg1Active {
		t.Fatalf("after Logout from coA: status=%q is_active=%v, want logged_out/false", pg1Status, pg1Active)
	}

	// 4. Logout via refresh token (empty CompanyID in context) must locate sess-fam-pg-1 in coB and close it.
	if err := refreshStore.Store(ctx, "rt-cross-co", platformauth.RefreshTokenRecord{
		FamilyID:        "fam-pg-1",
		UserID:          userID,
		TenantID:        tenantID,
		FamilyStartedAt: time.Now(),
		ExpiresAt:       time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	ctxFamB := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: coB, UserID: userID, Role: "company_admin"})
	if _, err := svc.Session.TrackSession(ctxFamB, types.TrackSessionRequest{
		SessionID: "sess-fam-pg-1", Action: "login", UserAgent: "agent-login",
	}); err != nil {
		t.Fatalf("TrackSession sess-fam-pg-1 in coB: %v", err)
	}
	if err := svc.Session.LogoutWithRefreshToken(ctx, "rt-cross-co"); err != nil {
		t.Fatalf("LogoutWithRefreshToken across companies: %v", err)
	}
	var status string
	var active bool
	if err := admin.QueryRow(ctx, `
		SELECT status, is_active FROM user_sessions WHERE id = 'sess-fam-pg-1' AND tenant_id = $1::uuid`, tenantID).Scan(&status, &active); err != nil {
		t.Fatal(err)
	}
	if status != "logged_out" || active {
		t.Fatalf("after LogoutWithRefreshToken: status=%q is_active=%v, want logged_out/false", status, active)
	}
}
