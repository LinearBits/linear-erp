//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Two saves that introduce the same new tag at the same time must both
// succeed. The second insert used to fail on the unique tag name once the
// first save committed, and took its whole workflow save down with it.
func TestSyncWorkflowTagMappings_ConcurrentNewTag_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	base, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	bypass := tenant.BypassContext(base)
	pool := testutil.OpenIntegrationPool(t, bypass)
	var tenantID, companyID string
	if err := pool.QueryRow(bypass, `SELECT tenant_id::text, id FROM companies LIMIT 1`).Scan(&tenantID, &companyID); err != nil {
		t.Skipf("no company in integration DB: %v", err)
	}
	ctx := tenant.WithScope(bypass, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: uuid.NewString(), Role: "manager"})
	store := NewWorkflowStore(pool)

	now := time.Now().UTC().Truncate(time.Microsecond)
	wf := &wftypes.Workflow{
		ID: uuid.NewString(), Name: "tag race", Trigger: wftypes.TriggerManual, Kind: "automation",
		Nodes: []wftypes.Node{}, Edges: []wftypes.Edge{},
		TenantID: tenantID, CompanyID: companyID, CreatedBy: uuid.NewString(),
		CreatedAt: now, UpdatedAt: now,
	}
	tagName := "it-" + uuid.NewString()
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(c, `DELETE FROM workflows_tags_mapping WHERE workflow_id = $1`, wf.ID)
		_, _ = pool.Exec(c, `DELETE FROM workflow_shares WHERE workflow_id = $1`, wf.ID)
		_, _ = pool.Exec(c, `DELETE FROM workflows WHERE id = $1`, wf.ID)
		_, _ = pool.Exec(c, `DELETE FROM workflow_tags WHERE tenant_id = $1 AND company_id = $2 AND name = $3`, tenantID, companyID, tagName)
	})
	if err := store.CreateWorkflow(ctx, wf); err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	// The other save: it has inserted the tag and not committed yet.
	other, err := pool.Begin(bypass)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = other.Rollback(bypass) }()
	winnerID := uuid.NewString()
	if _, err := other.Exec(bypass, `INSERT INTO workflow_tags (id, tenant_id, company_id, name, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NOW(), NOW())`, winnerID, tenantID, companyID, tagName); err != nil {
		t.Fatalf("insert tag in the other save: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- store.SyncWorkflowTagMappings(ctx, wf.ID, tenantID, companyID, []string{tagName}) }()
	select {
	case err := <-done:
		t.Fatalf("the save did not wait for the other save's tag (err %v)", err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := other.Commit(bypass); err != nil {
		t.Fatalf("commit the other save: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("save with a tag another save just created: %v", err)
	}

	var mapped string
	if err := pool.QueryRow(bypass, `SELECT tag_id FROM workflows_tags_mapping WHERE workflow_id = $1`, wf.ID).Scan(&mapped); err != nil {
		t.Fatalf("read the tag mapping: %v", err)
	}
	if mapped != winnerID {
		t.Fatalf("workflow mapped to tag %s, want the tag the other save created (%s)", mapped, winnerID)
	}
}
