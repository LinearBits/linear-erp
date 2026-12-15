package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// taskStatuses are the task list and the help desk. The stored spelling is kept.
var taskStatuses = map[string]struct{}{
	"todo": {}, "in_progress": {}, "review": {}, "completed": {},
	"open": {}, "resolved": {}, "closed": {},
}

// NewTaskService is the Task service the entities API serves: its assignee is
// told when a task is handed to them.
func NewTaskService(deps pluginkit.ServiceDeps) crud.Service {
	tasks := &taskService{
		Service: newTaskCRUD(deps), deps: deps, notes: registeredNotifications,
		authz: pluginkit.AuthorizationFromRegistry(deps.Registry), records: deps.CRUD,
	}
	if deps.ReadPool != nil || deps.DB != nil {
		tasks.assignees = NewMemberDirectory(deps)
	}
	return tasks
}

func newTaskCRUD(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("Task", "collaboration")
	cfg.EventCreated = events.TaskCreated
	cfg.StatusEvents = map[string]events.Type{"completed": events.TaskCompleted}
	cfg.NormalizeCreate = func(_ context.Context, data map[string]any) error {
		return normalizeTaskStatus(data, true)
	}
	cfg.NormalizeUpdate = func(_ context.Context, _ string, data map[string]any) error {
		return normalizeTaskStatus(data, false)
	}
	// The assignee is a user of this company: an id typed by hand or taken from
	// another workspace would hand the task to someone who cannot see it.
	entityplugin.WithPartyRefs(deps.CRUD, "Task",
		entityplugin.PartyRef{Field: "assigned_to", Kind: entityplugin.PartyUser, Label: "assignee"},
	)(&cfg)
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

func normalizeTaskStatus(data map[string]any, create bool) error {
	raw, ok := data["status"]
	if !ok || strings.TrimSpace(conv.AsString(raw)) == "" {
		if create || ok {
			data["status"] = "todo"
		}
		return nil
	}
	status := strings.TrimSpace(conv.AsString(raw))
	if _, known := taskStatuses[strings.ToLower(status)]; !known {
		return apperr.Validation("a task status must be todo, in progress, review, completed, open, resolved, or closed")
	}
	return nil
}
