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

// activeAssignees answers AssigneeNames from a fixed list of active members.
type activeAssignees map[string]string

func (a activeAssignees) AssigneeNames(_ context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if name, ok := a[id]; ok {
			out[id] = name
		}
	}
	return out, nil
}

// A new assignee is an active member of the company, named by the server;
// someone who has left (a role row remains) is refused, yet a task they
// already hold can still be edited.
func TestTaskAssigneeIsAnActiveMemberNamedByTheServer(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for _, id := range []string{"lead", "omar", "former"} {
		repo.Seed("UserRole", map[string]any{"id": "role-" + id, "tenant_id": "t1", "company_id": "c1", "auth_user_id": id})
	}
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	tasks := NewTaskService(deps).(*taskService)
	tasks.notes = (&notesRecorder{}).writer
	tasks.assignees = activeAssignees{"lead": "Lead Person", "omar": "Omar Said"}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "lead", TenantID: "t1", CompanyID: "c1"})

	if _, err := tasks.Create(ctx, map[string]any{"title": "Count stock", "assigned_to": "former"}); err == nil {
		t.Fatal("a task must not be handed to someone who is no longer an active member")
	}

	task, err := tasks.Create(ctx, map[string]any{"title": "Count stock", "assigned_to": "omar", "assigned_to_name": "The CEO"})
	if err != nil {
		t.Fatalf("assign to an active member: %v", err)
	}
	if task["assigned_to_name"] != "Omar Said" {
		t.Fatalf("assigned_to_name = %#v, want the server's name", task["assigned_to_name"])
	}
	id := convID(task["id"])

	if _, err := tasks.Update(ctx, id, map[string]any{"assigned_to_name": "Someone else"}); err != nil {
		t.Fatalf("edit the task: %v", err)
	}
	if got, _ := tasks.Get(ctx, id); got["assigned_to_name"] != "Omar Said" {
		t.Fatalf("assigned_to_name = %#v, a client must not rename the assignee", got["assigned_to_name"])
	}

	if _, err := tasks.Update(ctx, id, map[string]any{"assigned_to": "former"}); err == nil {
		t.Fatal("a task must not be handed over to someone who has left")
	}

	// Omar leaves: the task he holds can still be edited and kept with him.
	tasks.assignees = activeAssignees{"lead": "Lead Person"}
	if _, err := tasks.Update(ctx, id, map[string]any{"assigned_to": "omar", "title": "Count stock again"}); err != nil {
		t.Fatalf("keep the assignee who left: %v", err)
	}

	cleared, err := tasks.Update(ctx, id, map[string]any{"assigned_to": nil})
	if err != nil {
		t.Fatalf("unassign: %v", err)
	}
	if cleared["assigned_to_name"] != nil && cleared["assigned_to_name"] != "" {
		t.Fatalf("assigned_to_name = %#v after unassigning", cleared["assigned_to_name"])
	}
}
