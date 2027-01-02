package service

import (
	"context"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestTaskAssigneeIsToldUnlessTheyAssignedThemselves(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for _, id := range []string{"lead", "omar", "nadia"} {
		repo.Seed("UserRole", map[string]any{"id": "role-" + id, "tenant_id": "t1", "company_id": "c1", "member_id": id})
	}
	repo.Seed("User", map[string]any{"id": "lead", "tenant_id": "t1", "full_name": "Amira Hassan"})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	notes := &notesRecorder{}
	tasks := NewTaskService(deps).(*taskService)
	tasks.notes = notes.writer
	everyone := map[string]bool{"lead": true, "omar": true, "nadia": true}
	tasks.authz = memberReaders{members: everyone, viewers: everyone}
	lead := tenant.WithScope(context.Background(), tenant.Scope{UserID: "lead", TenantID: "t1", CompanyID: "c1"})
	omar := tenant.WithScope(context.Background(), tenant.Scope{UserID: "omar", TenantID: "t1", CompanyID: "c1"})

	task, err := tasks.Create(lead, map[string]any{"title": "Count stock", "assigned_to": "omar", "priority": "urgent"})
	if err != nil {
		t.Fatalf("create assigned task: %v", err)
	}
	id := convID(task["id"])
	if len(notes.rows) != 1 {
		t.Fatalf("creating an assigned task notified %d people, want the assignee", len(notes.rows))
	}
	note := notes.rows[0]
	if note["type"] != "task_assigned" || note["auth_user_id"] != "omar" ||
		note["title"] != "Task assigned to you: Count stock" || note["message"] != "Amira Hassan assigned it to you." ||
		note["actor_name"] != "Amira Hassan" || note["priority"] != "urgent" ||
		note["entity_type"] != "task" || note["entity_id"] != id || note["entity_name"] != "Count stock" ||
		note["action_url"] != "/collaboration/tasks?record="+id {
		t.Fatalf("assignment notification = %#v", note)
	}
	notes.take()

	steps := []struct {
		name  string
		ctx   context.Context
		patch map[string]any
		want  []string
	}{
		{"a save keeping the assignee", lead, map[string]any{"title": "Count the stock", "assigned_to": "omar"}, nil},
		{"a save not naming the assignee", lead, map[string]any{"status": "in_progress"}, nil},
		{"handing it to someone else", lead, map[string]any{"assigned_to": "nadia"}, []string{"nadia"}},
		{"taking it for oneself", omar, map[string]any{"assigned_to": "omar"}, nil},
		{"unassigning it", omar, map[string]any{"assigned_to": nil}, nil},
		{"giving it back", lead, map[string]any{"assigned_to": "omar"}, []string{"omar"}},
	}
	for _, step := range steps {
		if _, err := tasks.Update(step.ctx, id, step.patch); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if got := notes.take(); !slices.Equal(got, step.want) {
			t.Errorf("%s notified %v, want %v", step.name, got, step.want)
		}
	}

	if _, err := tasks.Create(omar, map[string]any{"title": "My own", "assigned_to": "omar"}); err != nil {
		t.Fatalf("create self-assigned task: %v", err)
	}
	if _, err := tasks.Create(lead, map[string]any{"title": "Nobody's yet"}); err != nil {
		t.Fatalf("create unassigned task: %v", err)
	}
	if got := notes.take(); len(got) != 0 {
		t.Fatalf("a self-assigned or unassigned task notified %v", got)
	}

	system := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := tasks.Create(system, map[string]any{"title": "From a workflow", "assigned_to": "nadia"}); err != nil {
		t.Fatalf("create task without a signed-in user: %v", err)
	}
	if len(notes.rows) != 1 || notes.rows[0]["message"] != "It was assigned to you." || notes.rows[0]["actor_name"] != nil {
		t.Fatalf("a task a workflow assigned = %#v", notes.rows)
	}
	if cfg := tasks.Config(); cfg.EntityName != "Task" {
		t.Fatalf("Config() = %#v, want the task service's", cfg)
	}
}

// The notification names the task: someone who may not view it (no task view
// right, or the task outside their data scope) is not told, and the task is
// assigned to them all the same.
func TestTaskAssigneeWhoMayNotViewTheTaskIsNotTold(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for _, id := range []string{"lead", "omar", "nadia", "karim"} {
		repo.Seed("UserRole", map[string]any{"id": "role-" + id, "tenant_id": "t1", "company_id": "c1", "member_id": id})
	}
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	notes := &notesRecorder{}
	tasks := NewTaskService(deps).(*taskService)
	tasks.notes = notes.writer
	tasks.authz = memberReaders{
		members: map[string]bool{"lead": true, "omar": true, "nadia": true, "karim": true},
		// Karim holds a role but no task view right.
		viewers: map[string]bool{"lead": true, "omar": true, "nadia": true},
	}
	lead := tenant.WithScope(context.Background(), tenant.Scope{UserID: "lead", TenantID: "t1", CompanyID: "c1"})

	task, err := tasks.Create(lead, map[string]any{"title": "Payroll review", "assigned_to": "karim"})
	if err != nil {
		t.Fatalf("assign to someone without task view: %v", err)
	}
	if task["assigned_to"] != "karim" {
		t.Fatalf("assigned_to = %#v, want the assignment kept", task["assigned_to"])
	}
	if got := notes.take(); len(got) != 0 {
		t.Fatalf("someone who may not view tasks was told: %v", got)
	}

	// Nadia may view tasks, but this one sits outside her data scope.
	hidden, err := tasks.Create(lead, map[string]any{"title": "Salary letters", "hidden_from": "nadia"})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	id := convID(hidden["id"])
	updated, err := tasks.Update(lead, id, map[string]any{"assigned_to": "nadia"})
	if err != nil {
		t.Fatalf("assign a task outside the assignee's scope: %v", err)
	}
	if updated["assigned_to"] != "nadia" {
		t.Fatalf("assigned_to = %#v, want the assignment kept", updated["assigned_to"])
	}
	if got := notes.take(); len(got) != 0 {
		t.Fatalf("an assignee outside the task's data scope was told: %v", got)
	}

	if _, err := tasks.Update(lead, id, map[string]any{"assigned_to": "omar"}); err != nil {
		t.Fatalf("hand it to Omar: %v", err)
	}
	if got := notes.take(); !slices.Equal(got, []string{"omar"}) {
		t.Fatalf("handing it to Omar notified %v, want Omar", got)
	}

	unassigned, err := tasks.Update(lead, id, map[string]any{"assigned_to": "   "})
	if err != nil {
		t.Fatalf("unassign with blank string: %v", err)
	}
	if unassigned["assigned_to"] != nil || unassigned["assigned_to_name"] != nil {
		t.Fatalf("blank unassign left assigned_to=%#v assigned_to_name=%#v, want nil", unassigned["assigned_to"], unassigned["assigned_to_name"])
	}
}
