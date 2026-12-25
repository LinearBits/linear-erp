//go:build integration

package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPrivateWorkflowVisibility_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	base, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, tenant.BypassContext(base))
	var tenantID, companyID string
	if err := pool.QueryRow(tenant.BypassContext(base), `SELECT tenant_id::text, id FROM companies LIMIT 1`).Scan(&tenantID, &companyID); err != nil {
		t.Skipf("no company in integration DB: %v", err)
	}
	owner, other, collab := uuid.NewString(), uuid.NewString(), uuid.NewString()
	collabEmail := "wf-collab-" + collab + "@test.local"
	as := func(user string) context.Context {
		return tenant.WithScope(tenant.BypassContext(base), tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: user, Role: "manager"})
	}
	store := NewWorkflowStore(pool)
	now := time.Now()
	ownerless := &wftypes.Workflow{ID: uuid.NewString(), Name: "ownerless-test", Trigger: "manual", Enabled: true,
		TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now}
	if err := store.CreateWorkflow(as(owner), ownerless); err == nil {
		_, _ = pool.Exec(tenant.BypassContext(base), `DELETE FROM workflows WHERE id = $1`, ownerless.ID)
		t.Fatal("a workflow without created_by must be rejected")
	}
	wf := &wftypes.Workflow{ID: uuid.NewString(), Name: "private-test", Trigger: "manual", Enabled: true,
		TenantID: tenantID, CompanyID: companyID, CreatedBy: owner, CreatedAt: now, UpdatedAt: now}
	if err := store.CreateWorkflow(as(owner), wf); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(c, `DELETE FROM workflow_collaborators WHERE workflow_id = $1`, wf.ID)
		_, _ = pool.Exec(c, `DELETE FROM workflow_shares WHERE workflow_id = $1`, wf.ID)
		_, _ = pool.Exec(c, `DELETE FROM workflows WHERE id = $1`, wf.ID)
		_, _ = pool.Exec(c, `DELETE FROM workspace_members WHERE id = $1`, collab)
	})
	if got, err := store.GetWorkflow(as(owner), wf.ID); err != nil || got.CreatedBy != owner {
		t.Fatalf("new workflow: owner=%v err=%v", got, err)
	}

	visible := func(ctx context.Context) bool {
		t.Helper()
		_, err := store.GetWorkflow(ctx, wf.ID)
		if err != nil && !errors.Is(err, NotFound()) {
			t.Fatalf("get: %v", err)
		}
		return err == nil
	}
	system := tenant.WithScope(tenant.BypassContext(base), tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	if !visible(as(owner)) || !visible(system) {
		t.Fatal("owner and system runs must see a private workflow")
	}
	if visible(as(other)) {
		t.Fatal("another user must not see a private workflow")
	}
	if n, err := store.CountWorkflows(as(other)); err != nil {
		t.Fatal(err)
	} else if list, _, err := store.ListWorkflowDocuments(as(other), DocumentFilter{}); err != nil {
		t.Fatal(err)
	} else {
		for _, doc := range list {
			if doc.Workflow.ID == wf.ID {
				t.Fatalf("private workflow listed for another user (count %d)", n)
			}
		}
	}

	if _, err := pool.Exec(tenant.BypassContext(base), `INSERT INTO workspace_members (id, email, password_hash, tenant_id) VALUES ($1, $2, 'x', $3)`,
		collab, collabEmail, tenantID); err != nil {
		t.Fatalf("seed collaborator: %v", err)
	}
	if err := store.UpsertCollaborator(as(owner), uuid.NewString(), wf.ID, collab, collabEmail, "viewer"); err != nil {
		t.Fatal(err)
	}
	if !visible(as(collab)) {
		t.Fatal("a collaborator must see the private workflow")
	}

	SetVisibilityBypass(func(ctx context.Context) bool { return tenant.FromContext(ctx).UserID == other })
	t.Cleanup(func() { SetVisibilityBypass(nil) })
	if !visible(as(other)) {
		t.Fatal("an admin must see every workflow")
	}
	SetVisibilityBypass(nil)

	if err := store.UpsertShare(as(owner), uuid.NewString(), wf.ID, "team", false, ""); err != nil {
		t.Fatal(err)
	}
	if !visible(as(other)) {
		t.Fatal("a team-visible workflow must be visible to the company")
	}
}
