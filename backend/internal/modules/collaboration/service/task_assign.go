package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A task created with an assignee, or handed to someone else, tells that
// person, unless they assigned it to themselves or may not view the task (no
// task view right, or outside their data scope): the notification carries
// the task's title. The assignment itself stands either way.

type taskService struct {
	crud.Service
	deps    pluginkit.ServiceDeps
	notes   func() notificationWriter
	authz   plugincaps.AuthorizationPort
	records RecordReader
	// assignees, when set, holds a new assignee to the people the assignee
	// picker offers and names them on the task.
	assignees taskAssignees
}

// Config keeps the wrapped service's entity config visible to the registry
// and the entities API (archivable/voidable checks).
func (t *taskService) Config() crud.EntityConfig {
	if cfg, ok := t.Service.(interface{ Config() crud.EntityConfig }); ok {
		return cfg.Config()
	}
	return crud.EntityConfig{}
}

func (t *taskService) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	created, err := t.Service.Create(ctx, data)
	if err == nil {
		t.notifyAssignee(ctx, created, "")
	}
	return created, err
}

func (t *taskService) BatchCreate(ctx context.Context, items []map[string]any) ([]map[string]any, error) {
	created, err := t.Service.BatchCreate(ctx, items)
	if err == nil {
		for _, row := range created {
			t.notifyAssignee(ctx, row, "")
		}
	}
	return created, err
}

// handover is what a save that names an assignee, the caller's or the one of a
// rule of the company, leaves for the notice: who held the task before.
type handover struct {
	named bool
	from  string
}

type handoverKey struct{}

func (t *taskService) Update(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	var hands handover
	updated, err := t.Service.Update(context.WithValue(ctx, handoverKey{}, &hands), id, data)
	if err == nil && hands.named {
		t.notifyAssignee(ctx, updated, hands.from)
	}
	return updated, err
}

// nameNextAssignee is nameAssignee for a patch of a stored task.
func (t *taskService) nameNextAssignee(ctx context.Context, id string, data map[string]any) error {
	previous := ""
	if _, assigns := data["assigned_to"]; assigns {
		if before, err := t.Get(ctx, id); err == nil && before != nil {
			previous = strings.TrimSpace(conv.AsString(before["assigned_to"]))
			if hands, ok := ctx.Value(handoverKey{}).(*handover); ok {
				*hands = handover{named: true, from: previous}
			}
		}
	}
	return t.nameAssignee(ctx, data, previous)
}

// nameAssignee holds a new assignee (one other than previous) to the active
// members of the company, the people the assignee picker offers, and stores
// their name as the server reads it, never as the client sent it. A task kept
// with the person it already had keeps its stored name, even after they left.
func (t *taskService) nameAssignee(ctx context.Context, data map[string]any, previous string) error {
	if data == nil {
		return nil
	}
	raw, assigns := data["assigned_to"]
	if !assigns {
		delete(data, "assigned_to_name")
		return nil
	}
	assignee := strings.TrimSpace(conv.AsString(raw))
	if raw == nil || assignee == "" {
		data["assigned_to"] = nil
		data["assigned_to_name"] = nil
		return nil
	}
	data["assigned_to"] = assignee
	if t.assignees == nil {
		return nil
	}
	if assignee == previous {
		delete(data, "assigned_to_name")
		return nil
	}
	names, err := t.assignees.AssigneeNames(ctx, []string{assignee})
	if err != nil {
		return err
	}
	name, ok := names[assignee]
	if !ok {
		return apperr.Validation("A task can only be assigned to an active member of this company. Pick someone from the assignee list.")
	}
	data["assigned_to_name"] = name
	return nil
}

// notifyAssignee tells the task's assignee it is theirs, when they are not
// previous (who held it before) and not the person who saved it.
func (t *taskService) notifyAssignee(ctx context.Context, row map[string]any, previous string) {
	if row == nil {
		return
	}
	assignee := strings.TrimSpace(conv.AsString(row["assigned_to"]))
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	id := strings.TrimSpace(conv.AsString(row["id"]))
	if assignee == "" || assignee == previous || assignee == caller ||
		!userMayReadRecord(ctx, t.authz, t.records, assignee, "task", id) {
		return
	}
	title := strings.TrimSpace(conv.AsString(row["title"]))
	heading := "Task assigned to you"
	if title != "" {
		heading += ": " + title
	}
	message := "It was assigned to you."
	var actor string
	if caller != "" {
		actor = accountName(ctx, t.deps, caller)
	}
	if actor != "" {
		message = actor + " assigned it to you."
	}
	data := map[string]any{
		"auth_user_id": assignee,
		"type":         taskAssignedNotificationType,
		"priority":     taskNotificationPriority(row["priority"]),
		"title":        heading,
		"message":      message,
		"entity_type":  "task",
		"entity_id":    id,
		"action_url":   taskLink(id),
		"metadata":     map[string]any{"task_id": id},
	}
	if title != "" {
		data["entity_name"] = title
	}
	if actor != "" {
		data["actor_name"] = actor
	}
	notify(ctx, t.notes, data)
}

// taskNotificationPriority carries an urgent or high task's priority to its
// notification, so the inbox marks it.
func taskNotificationPriority(raw any) string {
	switch p := strings.ToLower(strings.TrimSpace(conv.AsString(raw))); p {
	case "urgent", "high":
		return p
	default:
		return "normal"
	}
}

var _ crud.Service = (*taskService)(nil)
