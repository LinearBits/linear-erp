package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// notificationReadFields are the only fields a recipient may change.
// A workflow or a mention creates the row; a later save cannot rewrite it.
var notificationReadFields = map[string]struct{}{
	"is_read": {}, "read_at": {}, "metadata": {},
}

func newNotificationService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("Notification", "system")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if err := normalizeNotificationCreate(data); err != nil {
			return err
		}
		// The sender is whoever is signed in; a client cannot write a
		// notification in someone else's name.
		if caller := strings.TrimSpace(tenant.FromContext(ctx).UserID); caller != "" {
			// A type that emails its recipient without their opting in is
			// written by the system only: a signed-in user could otherwise
			// send any colleague a branded email with a text of their own.
			if emailByDefault[strings.ToLower(strings.TrimSpace(conv.AsString(data["type"])))] {
				return apperr.Forbidden("this notification type is sent by the system")
			}
			data["actor_id"] = caller
		}
		return nil
	}
	cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
		addressNotification(ctx, deps, data)
		applyNotificationPreferences(ctx, deps, data)
		return nil
	}
	cfg.AfterCreate = func(ctx context.Context, row map[string]any) error {
		emailNotification(ctx, deps, row)
		return nil
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := notificationReadOnlyPatch(data); err != nil {
			return err
		}
		return notificationRecipient(ctx, deps, id)
	}
	cfg.BeforeDelete = func(ctx context.Context, id string) error {
		return notificationRecipient(ctx, deps, id)
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

func normalizeNotificationCreate(data map[string]any) error {
	title := strings.TrimSpace(conv.AsString(data["title"]))
	message := strings.TrimSpace(conv.AsString(data["message"]))
	if title == "" || message == "" {
		return apperr.Validation("a notification needs a title and a message")
	}
	data["title"] = title
	data["message"] = message
	if _, ok := data["status"]; ok {
		return apperr.Forbidden("a notification has no status to set")
	}
	if _, ok := data["is_system"]; ok && conv.ToBool(data["is_system"]) {
		return apperr.Forbidden("a notification cannot be marked system")
	}
	delete(data, "is_system")
	if _, ok := data["is_read"]; ok && conv.ToBool(data["is_read"]) {
		return apperr.Forbidden("a notification starts unread")
	}
	data["is_read"] = false
	// The server addresses the row (addressNotification).
	for _, key := range []string{"profile_id", "source_module", "event_type", "dedupe_key"} {
		delete(data, key)
	}
	delete(data, "read_at")
	delete(data, "created_at")
	delete(data, "updated_at")
	return nil
}

func notificationReadOnlyPatch(data map[string]any) error {
	for key := range data {
		if _, ok := notificationReadFields[key]; !ok {
			return apperr.Forbidden("a notification can only be marked read")
		}
	}
	return nil
}

func notificationRecipient(ctx context.Context, deps pluginkit.ServiceDeps, id string) error {
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if caller == "" || deps.CRUD == nil {
		return apperr.Forbidden("only the recipient can change a notification")
	}
	row, err := deps.CRUD.Get(ctx, "Notification", id)
	if err != nil {
		return err
	}
	owner := strings.TrimSpace(conv.AsString(row["auth_user_id"]))
	if owner == "" {
		owner = strings.TrimSpace(conv.AsString(row["user_id"]))
	}
	if owner == "" || owner != caller {
		return apperr.Forbidden("only the recipient can change a notification")
	}
	return nil
}
