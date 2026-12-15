package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestApprovalRequestStartsPendingAndStaysDecided(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	requests := newApprovalWorkflowService(deps)
	ctx := context.Background()

	// A request is opened by submitting its record, never through the entity
	// API: a client would name its own approvers for any record.
	if _, err := requests.Create(ctx, map[string]any{"entity_type": "expense", "entity_id": "e-1"}); err == nil {
		t.Fatal("a request must not be created through the entity API")
	}
	created, err := deps.CRUD.Create(ctx, approvalWorkflowEntity, map[string]any{"entity_type": "expense", "entity_id": "e-1", "status": "pending"})
	if err != nil {
		t.Fatalf("open request: %v", err)
	}
	id := convID(created["id"])
	if _, err := requests.Update(ctx, id, map[string]any{"status": "approved"}); err != nil {
		t.Fatalf("decide request: %v", err)
	}
	if _, err := requests.Update(ctx, id, map[string]any{"status": "rejected"}); err == nil {
		t.Fatal("a decided request must stay decided")
	}
	pos, err := deps.CRUD.Create(ctx, approvalWorkflowEntity, map[string]any{"entity_type": "POSApproval", "entity_id": "r-1", "status": "pending"})
	if err != nil {
		t.Fatalf("create pos request: %v", err)
	}
	if _, err := requests.Update(ctx, convID(pos["id"]), map[string]any{"status": "cancelled"}); err != nil {
		t.Fatalf("cancel pos request: %v", err)
	}
}
