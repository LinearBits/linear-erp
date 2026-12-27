//go:build integration

package erpsecurity_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSignInRulesInTheStore(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, otherID, companyID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "sign-in rules", "Shop")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, otherID, uuid.NewString(), "another workspace", "Shop")
	// alone holds the whole workspace; clerk only one company.
	alone, clerk := uuid.NewString(), uuid.NewString()
	for user, role := range map[string]string{alone: "tenant_admin", clerk: "company_admin"} {
		if _, err := admin.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, full_name, status) VALUES ($1, $2, $3, 'Someone', 'active')`,
			user, tenantID, user+"@example.test"); err != nil {
			t.Fatal(err)
		}
		if _, err := admin.Exec(ctx, `INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_active, status, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, true, 'active', now(), now())`,
			user, tenantID, map[string]any{"tenant_admin": nil, "company_admin": companyID}[role], role); err != nil {
			t.Fatal(err)
		}
	}

	store := erpsecurity.NewStore(testutil.OpenIntegrationRLSDBPool(t, ctx))
	now := time.Now()
	in := func(user, method string) erpsecurity.SignIn {
		return erpsecurity.SignIn{UserID: user, Method: method, At: now.Add(-time.Hour)}
	}
	owner := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: alone, Role: "tenant_admin"})
	save := func(rules erpsecurity.SignInRules) {
		t.Helper()
		if _, err := store.SaveSignInRules(owner, tenantID, func(r *erpsecurity.SignInRules) { *r = rules }); err != nil {
			t.Fatal(err)
		}
	}
	save(erpsecurity.SignInRules{Methods: []string{"google"}, MaxSessionHours: 8})

	// People who sign in to the ERP itself are not asked how they reached a host.
	if _, err := store.CheckSignIn(ctx, tenantID, in(clerk, ""), now); err != nil {
		t.Fatalf("without a host: %v", err)
	}

	offered := []string{"password", "google"}
	store.UseHostSignIn(func() []string { return offered })
	// The check runs before a request has a scope: a live connection has none.
	if _, err := store.CheckSignIn(ctx, tenantID, in(clerk, "password"), now); !apperr.IsForbidden(err) {
		t.Fatalf("another method: %v", err)
	}
	until, err := store.CheckSignIn(ctx, tenantID, in(clerk, "google"), now)
	if err != nil || !until.Equal(now.Add(7*time.Hour)) {
		t.Fatalf("an accepted sign-in counts until %v (%v)", until, err)
	}
	if _, err := store.CheckSignIn(ctx, tenantID, in(clerk, "google"), now.Add(7*time.Hour)); !apperr.IsForbidden(err) {
		t.Fatalf("at the limit: %v", err)
	}
	if _, err := store.CheckSignIn(ctx, tenantID, erpsecurity.SignIn{UserID: clerk, Method: "google"}, now); !apperr.IsForbidden(err) {
		t.Fatalf("a sign-in at an unknown time: %v", err)
	}
	if _, err := store.CheckSignIn(ctx, otherID, in(clerk, "password"), now); err != nil {
		t.Fatalf("another workspace has no rule: %v", err)
	}
	if _, err := store.CheckSignIn(ctx, tenantID, in(alone, "password"), now); err != nil {
		t.Fatalf("the only owner: %v", err)
	}
	if _, err := store.CheckSignIn(ctx, tenantID, in(alone, "password"), now.Add(8*time.Hour)); !apperr.IsForbidden(err) {
		t.Fatalf("the only owner signs in again like everybody: %v", err)
	}

	// LinearBits stops offering the only accepted method: the rule waits instead
	// of shutting the workspace.
	offered = []string{"password"}
	if _, err := store.CheckSignIn(ctx, tenantID, in(clerk, "password"), now); err != nil {
		t.Fatalf("no accepted method is offered: %v", err)
	}
	offered = []string{"password", "google"}

	save(erpsecurity.SignInRules{})
	if until, err := store.CheckSignIn(ctx, tenantID, in(clerk, "password"), now.Add(1000*time.Hour)); err != nil || !until.IsZero() {
		t.Fatalf("without rules: %v, %v", until, err)
	}

	// Changing the allowlist leaves the sign-in rules alone, and the reverse.
	save(erpsecurity.SignInRules{MaxSessionHours: 24})
	if err := store.Upsert(owner, erpsecurity.Settings{TenantID: tenantID, AllowedCIDRs: []string{"203.0.113.0/24"}, EnforceOnWeb: true}); err != nil {
		t.Fatal(err)
	}
	save(erpsecurity.SignInRules{MaxSessionHours: 12})
	got, err := store.Get(ctx, tenantID)
	if err != nil || got.SignIn.MaxSessionHours != 12 || len(got.AllowedCIDRs) != 1 || !got.EnforceOnWeb {
		t.Fatalf("settings = %+v (%v)", got, err)
	}
	var entries int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE tenant_id = $1 AND entity_type = 'SignInRules' AND user_id = $2`, tenantID, alone).Scan(&entries); err != nil || entries != 4 {
		t.Fatalf("%d changes in the log (%v)", entries, err)
	}
}
