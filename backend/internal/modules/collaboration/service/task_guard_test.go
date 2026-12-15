package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestTaskStatusStaysOnTheTaskListOrHelpDesk(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole", map[string]any{"id": "role-1", "auth_user_id": "user-1"})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	tasks := NewTaskService(deps)
	ctx := context.Background()

	if _, err := tasks.Create(ctx, map[string]any{"title": "Planted", "status": "cancelled"}); err == nil {
		t.Fatal("an unknown status must be refused")
	}
	created, err := tasks.Create(ctx, map[string]any{"title": "Follow up"})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if created["status"] != "todo" {
		t.Fatalf("status = %#v, want todo", created["status"])
	}
	if _, err := tasks.Update(ctx, convID(created["id"]), map[string]any{"status": "todo"}); err != nil {
		t.Fatalf("set todo: %v", err)
	}
	ticket, err := tasks.Create(ctx, map[string]any{"title": "Printer", "status": "OPEN", "assigned_to": "user-1"})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}
	if ticket["status"] != "OPEN" {
		t.Fatalf("status = %#v, want OPEN", ticket["status"])
	}
	if ticket["assigned_to"] != "user-1" {
		t.Fatalf("assignee = %#v", ticket["assigned_to"])
	}
	if _, err := tasks.Update(ctx, convID(ticket["id"]), map[string]any{"status": "RESOLVED"}); err != nil {
		t.Fatalf("resolve ticket: %v", err)
	}
}

// A task is assigned to a user who holds a role in this company, never to an
// id from another workspace.
func TestTaskAssigneeIsAUserOfTheCompany(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole", map[string]any{"id": "role-1", "tenant_id": "t1", "company_id": "c1", "auth_user_id": "colleague"})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	tasks := NewTaskService(deps)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "colleague", TenantID: "t1", CompanyID: "c1"})

	if _, err := tasks.Create(ctx, map[string]any{"title": "Count stock", "assigned_to": "stranger"}); err == nil {
		t.Fatal("a task must not be assigned to someone outside the company")
	}
	task, err := tasks.Create(ctx, map[string]any{"title": "Count stock", "assigned_to": "colleague"})
	if err != nil {
		t.Fatalf("assign to a colleague: %v", err)
	}
	if _, err := tasks.Update(ctx, convID(task["id"]), map[string]any{"assigned_to": "stranger"}); err == nil {
		t.Fatal("a task must not be reassigned to someone outside the company")
	}
	if _, err := tasks.Update(ctx, convID(task["id"]), map[string]any{"title": "Count the stock", "assigned_to": "colleague"}); err != nil {
		t.Fatalf("save keeping the assignee: %v", err)
	}
}
