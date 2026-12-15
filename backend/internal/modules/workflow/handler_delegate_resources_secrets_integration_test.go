//go:build integration

package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The secret service over the real store and the real unique index: a name in
// use is a conflict on create and on rename, and the stored value survives.
// Create used to upsert, replacing the value under the name.
func TestSecrets_ANameInUseIsNeverOverwritten_Integration(t *testing.T) {
	base, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	pool := testutil.OpenIntegrationPool(t, tenant.BypassContext(base))
	tenantID, companyID, otherCompanyID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(c, `DELETE FROM workflow_secrets WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(c, `DELETE FROM companies WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(c, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	company := func(id string) context.Context {
		return tenant.WithScope(tenant.BypassContext(base), tenant.Scope{TenantID: tenantID, CompanyID: id})
	}
	ctx := company(companyID)
	// A secret belongs to a company of its tenant (foreign key).
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Secrets integration tenant')`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $3, 'Secrets company', 'EGP'), ($2, $3, 'Other secrets company', 'EGP')`,
		companyID, otherCompanyID, tenantID); err != nil {
		t.Fatal(err)
	}
	crypto := NewSecretCrypto(testAppKey)
	repo := NewRepository(pool)
	svc := workflowsvc.New(workflowsvc.Config{Repo: newWorkflowRepoAdapter(repo, crypto), Crypto: crypto, NotFound: errNotFound})

	first, err := svc.CreateSecret(ctx, "api_key", "first-value")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateSecret(ctx, "api_key", "second-value"); !apperr.IsConflict(err) {
		t.Fatalf("creating a second secret under the name must be a conflict, got %v", err)
	}
	other, err := svc.CreateSecret(ctx, "webhook_key", "other-value")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateSecret(ctx, other.ID, "api_key", ""); !apperr.IsConflict(err) {
		t.Fatalf("renaming onto the name must be a conflict, got %v", err)
	}
	values, err := repo.SecretMap(ctx, crypto)
	if err != nil || values["api_key"] != "first-value" || values["webhook_key"] != "other-value" || len(values) != 2 {
		t.Fatalf("the stored secrets must be untouched: %d secrets, err=%v", len(values), err)
	}

	if _, err := svc.CreateSecret(company(otherCompanyID), "api_key", "their-value"); err != nil {
		t.Fatalf("another company may use the name: %v", err)
	}
	if err := svc.DeleteSecret(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateSecret(ctx, "api_key", "new-value"); err != nil {
		t.Fatalf("a deleted secret frees its name: %v", err)
	}
}
