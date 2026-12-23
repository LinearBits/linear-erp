// Package assignmentnotice tells a person in the app that a record was given
// to them: when it is created with them on it, or handed to them later. Nobody
// is told of what they gave themselves, or of a record they may not open. The
// notice is written in the transaction that saves the record, so it is told
// exactly when the assignment stands, and once.
package assignmentnotice

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Type is the notification type, and the key of its switch on the
// notification preferences page.
const Type = "ticket_assigned"

const assigneeField = "assigned_to_id"

// Notifier tells the assignees of one entity.
type Notifier struct {
	Deps   pluginkit.ServiceDeps
	Entity string
	// Noun names the record in a sentence: "Ticket", "Case".
	Noun        string
	NumberField string
	// Link is the record's page inside the ERP app; the id is added to it.
	Link string
}

// Created is the entity's AfterCreate hook.
func (n Notifier) Created(ctx context.Context, row map[string]any) error {
	return n.tell(ctx, row, "")
}

// Updating is for the entity's BeforeUpdate hook, which gets the row as it
// will be saved: it compares that with the stored one.
func (n Notifier) Updating(ctx context.Context, id string, row map[string]any) error {
	if text(row, assigneeField) == "" {
		return nil
	}
	stored, err := n.Deps.CRUD.Get(ctx, n.Entity, id)
	if err != nil {
		return err
	}
	return n.tell(ctx, row, text(stored, assigneeField))
}

func (n Notifier) tell(ctx context.Context, row map[string]any, previous string) error {
	assignee, id := text(row, assigneeField), text(row, "id")
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if assignee == "" || assignee == previous || assignee == caller || id == "" || !n.mayOpen(ctx, assignee, row) {
		return nil
	}
	notes := crud.Get("Notification")
	if notes == nil {
		return nil
	}
	actor := n.accountName(ctx, caller)
	message := "It was given to you."
	if actor != "" {
		message = actor + " gave it to you."
	}
	name := strings.TrimSpace(text(row, n.NumberField) + " " + text(row, "subject"))
	data := map[string]any{
		"auth_user_id": assignee,
		"type":         Type,
		"priority":     priority(text(row, "priority")),
		"title":        n.Noun + " for you: " + name,
		"message":      message,
		"entity_type":  n.Entity,
		"entity_id":    id,
		"entity_name":  name,
		"action_url":   n.Link + url.QueryEscape(id),
		"metadata":     map[string]any{"record_id": id},
	}
	if actor != "" {
		data["actor_name"] = actor
	}
	if _, err := notes.Create(ctx, data); err != nil {
		return fmt.Errorf("tell %s about %s %s: %w", assignee, n.Entity, id, err)
	}
	return nil
}

// mayOpen reports whether the assignee's own roles show them this record.
func (n Notifier) mayOpen(ctx context.Context, userID string, row map[string]any) bool {
	scope := tenant.FromContext(ctx)
	authz := pluginkit.AuthorizationFromRegistry(n.Deps.Registry)
	userCtx, err := plugincaps.ContextForUser(ctx, authz, plugincaps.AuthorizeRequest{
		UserID: userID, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
	})
	if err != nil || userCtx == nil {
		return false
	}
	return plugincaps.CheckEntityPermission(plugincaps.WithSilentPermissionCheck(userCtx), authz, n.Entity, plugincaps.ActionView) == nil &&
		authz.PassesDataScope(userCtx, n.Entity, row)
}

func (n Notifier) accountName(ctx context.Context, userID string) string {
	if userID == "" {
		return ""
	}
	user, err := n.Deps.CRUD.Get(ctx, "User", userID)
	if err != nil {
		return ""
	}
	if name := text(user, "full_name"); name != "" {
		return name
	}
	return text(user, "email")
}

func priority(p string) string {
	switch p = strings.ToLower(p); p {
	case "urgent", "high":
		return p
	}
	return "normal"
}

func text(row map[string]any, field string) string {
	return strings.TrimSpace(conv.AsString(row[field]))
}
