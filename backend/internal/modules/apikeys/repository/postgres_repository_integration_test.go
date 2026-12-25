//go:build integration

package repository_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/apikeys/repository"
	"github.com/LinearBits/linear-erp/internal/modules/apikeys/service"
	"github.com/LinearBits/linear-erp/internal/modules/apikeys/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestAPIKeyLifecycle runs the key lifecycle as the RLS-bound role. Verify
// runs with no tenant on the context, as APIKeyMiddleware calls it.
func TestAPIKeyLifecycle(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)

	tenantID, companyID, userID := uuid.NewString(), "apikey-co-"+uuid.NewString(), uuid.NewString()
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO tenants (id, name) VALUES ($1, 'api key test')`, []any{tenantID}},
		{`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'api key co', 'USD')`, []any{companyID, tenantID}},
		{`INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1::uuid, $2, $1 || '@example.com', 'x')`, []any{userID, tenantID}},
	} {
		if _, err := admin.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM company_api_keys WHERE tenant_id = $1`, tenantID)
		_, _ = admin.Exec(bg, `DELETE FROM workspace_members WHERE id = $1`, userID)
		_, _ = admin.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	repo := repository.NewRepository(testutil.OpenIntegrationRLSDBPool(t, ctx))
	svc := service.NewService(repo)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: userID, Role: "company_admin"})
	anon := context.Background()

	key := &types.APIKey{CompanyID: companyID, Name: "integration", Scopes: []string{types.ScopeReadSales}, CreatedBy: userID}
	raw, err := svc.Create(scoped, key)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	verified, err := svc.Verify(anon, raw)
	if err != nil || verified == nil || verified.TenantID != tenantID || verified.CompanyID != companyID {
		t.Fatalf("verify: key=%+v err=%v", verified, err)
	}

	// A key stops working with its creator's account.
	for _, status := range []string{"suspended", "inactive"} {
		if _, err := admin.Exec(ctx, `UPDATE workspace_members SET status = $2 WHERE id = $1`, userID, status); err != nil {
			t.Fatal(err)
		}
		if got, err := svc.Verify(anon, raw); err != nil || got != nil {
			t.Fatalf("creator %s: key still verifies (%+v, %v)", status, got, err)
		}
	}
	for _, scenario := range []struct {
		name, disable, restore, id string
	}{
		{
			name: "creator disabled", id: userID,
			disable: `UPDATE workspace_members SET status = 'active', is_active = false WHERE id = $1`,
			restore: `UPDATE workspace_members SET is_active = true WHERE id = $1`,
		},
		{
			name: "company disabled", id: companyID,
			disable: `UPDATE companies SET is_active = false WHERE id = $1`,
			restore: `UPDATE companies SET is_active = true WHERE id = $1`,
		},
		{
			name: "tenant disabled", id: tenantID,
			disable: `UPDATE tenants SET is_active = false WHERE id = $1`,
			restore: `UPDATE tenants SET is_active = true WHERE id = $1`,
		},
		{
			name: "company deleted", id: companyID,
			disable: `UPDATE companies SET deleted_at = now() WHERE id = $1`,
			restore: `UPDATE companies SET deleted_at = NULL WHERE id = $1`,
		},
		{
			name: "tenant deleted", id: tenantID,
			disable: `UPDATE tenants SET deleted_at = now() WHERE id = $1`,
			restore: `UPDATE tenants SET deleted_at = NULL WHERE id = $1`,
		},
	} {
		if _, err := admin.Exec(ctx, scenario.disable, scenario.id); err != nil {
			t.Fatal(err)
		}
		if got, err := svc.Verify(anon, raw); err != nil || got != nil {
			t.Fatalf("%s: key still verifies (%+v, %v)", scenario.name, got, err)
		}
		if _, err := admin.Exec(ctx, scenario.restore, scenario.id); err != nil {
			t.Fatal(err)
		}
		if got, err := svc.Verify(anon, raw); err != nil || got == nil {
			t.Fatalf("%s: key did not recover after reactivation (%+v, %v)", scenario.name, got, err)
		}
	}
	if _, err := admin.Exec(ctx, `UPDATE workspace_members SET status = 'active', deleted_at = now() WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Verify(anon, raw); got != nil {
		t.Fatal("creator deleted: key still verifies")
	}
	if _, err := admin.Exec(ctx, `UPDATE workspace_members SET deleted_at = NULL WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}

	rolled, err := svc.Roll(scoped, key.ID, companyID)
	if err != nil {
		t.Fatalf("roll: %v", err)
	}
	if got, _ := svc.Verify(anon, raw); got != nil {
		t.Fatal("the rotated-out key still verifies")
	}
	if got, err := svc.Verify(anon, rolled); err != nil || got == nil {
		t.Fatalf("rolled key: %+v %v", got, err)
	}

	listed, err := svc.ListByCompany(scoped, companyID)
	if err != nil || len(listed) != 1 || listed[0].KeyHash != "" {
		t.Fatalf("list: %+v %v", listed, err)
	}

	t.Run("paged registry", func(t *testing.T) {
		otherCompany := "apikey-co-" + uuid.NewString()
		if _, err := admin.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'other API key company', 'USD')`, otherCompany, tenantID); err != nil {
			t.Fatal(err)
		}
		defer func() {
			_, _ = admin.Exec(ctx, `DELETE FROM company_api_keys WHERE company_id = $1`, otherCompany)
			_, _ = admin.Exec(ctx, `DELETE FROM companies WHERE id = $1`, otherCompany)
		}()

		expired := &types.APIKey{CompanyID: companyID, Name: "Integration archival key", Scopes: []string{types.ScopeReadSales}, CreatedBy: userID}
		if _, err := svc.Create(scoped, expired); err != nil {
			t.Fatal(err)
		}
		if _, err := admin.Exec(ctx, `UPDATE company_api_keys SET expires_at = NOW() - INTERVAL '1 hour' WHERE id = $1`, expired.ID); err != nil {
			t.Fatal(err)
		}
		otherScope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: otherCompany, UserID: userID, Role: "company_admin"})
		other := &types.APIKey{CompanyID: otherCompany, Name: "Integration other company", Scopes: []string{types.ScopeReadSales}, CreatedBy: userID}
		if _, err := svc.Create(otherScope, other); err != nil {
			t.Fatal(err)
		}

		for _, scenario := range []struct {
			name   string
			filter types.ListFilter
			wantID string
			more   bool
		}{
			{"first page", types.ListFilter{Query: "INTEGRATION", Size: 1}, expired.ID, true},
			{"second page", types.ListFilter{Query: "integration", Size: 1, Offset: 1}, key.ID, false},
			{"active prefix search", types.ListFilter{Query: rolled[:11], Status: "active", Size: 25}, key.ID, false},
			{"expired", types.ListFilter{Status: "expired", Size: 25}, expired.ID, false},
			{"foreign name excluded", types.ListFilter{Query: "other company", Size: 25}, "", false},
			{"past last page", types.ListFilter{Query: "integration", Size: 1, Offset: 2}, "", false},
		} {
			t.Run(scenario.name, func(t *testing.T) {
				page, err := svc.ListPage(scoped, companyID, scenario.filter)
				if err != nil || page.HasMore != scenario.more || page.Items == nil {
					t.Fatalf("page: %+v, %v", page, err)
				}
				if scenario.wantID == "" {
					if len(page.Items) != 0 {
						t.Fatalf("unexpected keys: %+v", page.Items)
					}
					return
				}
				if len(page.Items) != 1 || page.Items[0].ID != scenario.wantID || page.Items[0].KeyHash != "" {
					t.Fatalf("unexpected keys: %+v", page.Items)
				}
			})
		}
		if _, err := svc.Roll(scoped, expired.ID, companyID); err == nil {
			t.Fatal("expired key rotation succeeded")
		}
		if err := svc.Delete(scoped, expired.ID, companyID); err != nil {
			t.Fatal(err)
		}
		page, err := svc.ListPage(scoped, companyID, types.ListFilter{Status: "expired", Size: 25})
		if err != nil || len(page.Items) != 0 {
			t.Fatalf("revoked key in directory: %+v, %v", page, err)
		}
	})

	if err := svc.Delete(scoped, key.ID, companyID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got, _ := svc.Verify(anon, rolled); got != nil {
		t.Fatal("a deleted key still verifies")
	}

	// The audit log tells the key's whole life and who did each step, without the
	// key or its hash.
	rows, err := admin.Query(ctx, `SELECT action, actor_id, user_email, entity_name, row_to_json(a)::text
		FROM audit_logs a WHERE tenant_id = $1 AND entity_id = $2 ORDER BY seq_id`, tenantID, key.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var actions []string
	for rows.Next() {
		var action, actor, email, name, whole string
		if err := rows.Scan(&action, &actor, &email, &name, &whole); err != nil {
			t.Fatal(err)
		}
		actions = append(actions, action)
		if actor != userID || email != userID+"@example.com" || name != "integration" {
			t.Errorf("%s: by %s (%s) on %q", action, actor, email, name)
		}
		for _, secret := range []string{raw, rolled, types.HashKey(raw), types.HashKey(rolled)} {
			if strings.Contains(whole, secret) {
				t.Errorf("the %s entry holds a key or its hash", action)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(actions, []string{"create", "roll", "delete"}) {
		t.Errorf("audit log says %v", actions)
	}
}

// A key whose audit entry cannot be written is not made.
func TestNoKeyWithoutItsAuditEntry(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), "apikey-co-"+uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "api key audit test", "api key co")
	userID := uuid.NewString()
	if _, err := admin.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1::uuid, $2, $1 || '@example.com', 'x')`, userID, tenantID); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewRepository(testutil.OpenIntegrationRLSDBPool(t, ctx))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: userID, Role: "company_admin"})
	key := &types.APIKey{
		ID: uuid.NewString(), CompanyID: companyID, TenantID: tenantID, Name: "unrecorded", KeyHash: uuid.NewString(),
		KeyPrefix: "lb_x", Scopes: []string{types.ScopeReadSales}, CreatedBy: userID, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	err := repo.WithAudit(scoped, func(ctx context.Context) (*audit.Entry, error) {
		if err := repo.Insert(ctx, key); err != nil {
			t.Fatal(err)
		}
		entry := audit.NewEntry(ctx, "ApiKey", key.ID, "create")
		entry.CompanyID = "no-such-company"
		return &entry, nil
	})
	if err == nil {
		t.Fatal("the change was kept without its entry")
	}
	var kept bool
	if err := admin.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_api_keys WHERE id = $1)`, key.ID).Scan(&kept); err != nil || kept {
		t.Fatalf("key kept: %v, %v", kept, err)
	}
}
