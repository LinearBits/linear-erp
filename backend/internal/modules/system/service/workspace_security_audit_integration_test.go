//go:build integration

package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	postgresrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	systemrepo "github.com/LinearBits/linear-erp/internal/modules/system/repository"
	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Each change to how the workspace signs in, and to how long its log is kept, is
// in the log with what it was and what it became, and no secret.
func TestWorkspaceSecurityChangesAreAudited(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, userID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "workspace audit test", "Shop")
	if _, err := admin.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, full_name, password_hash) VALUES ($1, $2, $3, 'Mona Adel', 'x')`,
		userID, tenantID, userID+"@example.test"); err != nil {
		t.Fatal(err)
	}
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	cfg := testutil.Config()
	cfg.EncryptionKey = []byte(strings.Repeat("k", 32))
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), Config: cfg, DB: pool, TxMgr: postgresrepo.NewTxManager(pool),
	}), nil, systemrepo.NewRepository(pool))
	owner := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: userID, Role: "tenant_admin"})

	type entry struct{ entityType, action, changes, who string }
	entries := func() []entry {
		rows, err := admin.Query(ctx, `SELECT entity_type, action, changes::text, COALESCE(user_name, '') FROM audit_logs
			WHERE tenant_id = $1 AND company_id IS NULL AND severity = 'high' ORDER BY seq_id`, tenantID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []entry
		for rows.Next() {
			var e entry
			if err := rows.Scan(&e.entityType, &e.action, &e.changes, &e.who); err != nil {
				t.Fatal(err)
			}
			out = append(out, e)
		}
		return out
	}

	policies, err := svc.GetTenantWorkspacePolicies(owner, struct{}{})
	if err != nil || !policies.AuditRetentionIsStandard || policies.AuditRetentionDays != audit.DefaultRetentionDays || policies.AuditRetentionMinDays != audit.MinRetentionDays {
		t.Fatalf("policies of a new workspace: %+v, %v", policies, err)
	}
	all, tenYears, tooShort, tooLong, standard := "all", 3653, audit.MinRetentionDays-1, audit.MaxRetentionDays+1, 0
	if policies, err = svc.UpdateTenantWorkspacePolicies(owner, types.UpdateWorkspacePoliciesRequest{MfaEnforcement: &all}); err != nil || policies.MfaEnforcement != "all" || !policies.AuditRetentionIsStandard {
		t.Fatalf("require a second step: %+v, %v", policies, err)
	}
	if policies, err = svc.UpdateTenantWorkspacePolicies(owner, types.UpdateWorkspacePoliciesRequest{AuditRetentionDays: &tenYears}); err != nil || policies.AuditRetentionDays != tenYears || policies.AuditRetentionIsStandard || policies.MfaEnforcement != "all" {
		t.Fatalf("keep ten years: %+v, %v", policies, err)
	}
	for _, days := range []*int{&tooShort, &tooLong} {
		if _, err := svc.UpdateTenantWorkspacePolicies(owner, types.UpdateWorkspacePoliciesRequest{AuditRetentionDays: days}); apperr.HTTPStatus(err) != 422 && apperr.HTTPStatus(err) != 400 {
			t.Fatalf("%d days: %v, want it refused", *days, err)
		}
	}
	companyAdmin := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: userID, Role: "company_admin"})
	if _, err := svc.UpdateTenantWorkspacePolicies(companyAdmin, types.UpdateWorkspacePoliciesRequest{AuditRetentionDays: &tenYears}); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("one company's admin changed the workspace: %v", err)
	}
	// The same values again change nothing and leave no entry.
	if _, err := svc.UpdateTenantWorkspacePolicies(owner, types.UpdateWorkspacePoliciesRequest{MfaEnforcement: &all, AuditRetentionDays: &tenYears}); err != nil {
		t.Fatal(err)
	}
	if policies, err = svc.UpdateTenantWorkspacePolicies(owner, types.UpdateWorkspacePoliciesRequest{AuditRetentionDays: &standard}); err != nil || !policies.AuditRetentionIsStandard {
		t.Fatalf("back to the standard period: %+v, %v", policies, err)
	}

	label, clientID, secret := "Company login", "client-42", "s3cr3t-value-nobody-may-read"
	if _, err := svc.UpdateTenantSsoConfig(owner, types.UpdateTenantSsoConfigRequest{ProviderLabel: &label, ClientID: &clientID, ClientSecret: &secret, DomainAllowlist: []string{"example.test"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateTenantSsoConfig(owner, types.UpdateTenantSsoConfigRequest{ClientSecret: &secret}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeleteTenantSsoConfig(owner, struct{}{}); err != nil {
		t.Fatal(err)
	}

	want := []struct {
		entityType, action string
		mentions           []string
	}{
		{"WorkspacePolicy", "update", []string{`"mfa_enforcement"`, `"off"`, `"all"`}},
		{"WorkspacePolicy", "update", []string{`"audit_retention_days"`, `"standard"`, `3653`}},
		{"WorkspacePolicy", "update", []string{`"audit_retention_days"`, `3653`, `"standard"`}},
		{"SingleSignOn", "update", []string{`"client-42"`, `"example.test"`, `"Company login"`, `"added"`}},
		{"SingleSignOn", "update", []string{`"replaced"`}},
		{"SingleSignOn", "delete", []string{`"client-42"`, `"Company login"`}},
	}
	got := entries()
	if len(got) != len(want) {
		t.Fatalf("%d entries, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.entityType != w.entityType || g.action != w.action || g.who != "Mona Adel" {
			t.Errorf("entry %d is %s %s by %q, want %s %s by Mona Adel", i, g.action, g.entityType, g.who, w.action, w.entityType)
		}
		for _, text := range w.mentions {
			if !strings.Contains(g.changes, text) {
				t.Errorf("entry %d does not mention %s: %s", i, text, g.changes)
			}
		}
		if strings.Contains(g.changes, secret) {
			t.Errorf("entry %d holds the client secret", i)
		}
	}
}
