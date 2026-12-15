package service

import (
	"context"
	"log/slog"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Mentions and task assignments reach people through the Notification service
// the system module registers, which applies each recipient's in-app and email
// choices (Settings → Notifications). The types are the preference keys the
// web offers (collaboration lib/notificationPrefs.ts).
const (
	mentionNotificationType      = "mention"
	taskAssignedNotificationType = "task_assigned"
)

// notificationWriter writes one notification.
type notificationWriter interface {
	Create(ctx context.Context, data map[string]any) (map[string]any, error)
}

// registeredNotifications is the Notification service, looked up on each use:
// the system module registers it after this one is built.
func registeredNotifications() notificationWriter {
	if svc := crud.Get("Notification"); svc != nil {
		return svc
	}
	return nil
}

// notify writes a notification. A failure is logged, not returned: the comment
// or task it is about is already saved.
func notify(ctx context.Context, writer func() notificationWriter, data map[string]any) {
	if writer == nil {
		return
	}
	notes := writer()
	if notes == nil {
		return
	}
	if _, err := notes.Create(ctx, data); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "collaboration.notification.failed",
			logging.ErrorAttr(err),
			slog.String("type", conv.AsString(data["type"])),
			slog.String("entity_id", conv.AsString(data["entity_id"])),
		)
	}
}

// userMayReadRecord reports whether userID, with their own role in the
// caller's company, may view the record: someone with no role there, or
// without the record's view right or data scope, is not told about it (a
// notification carries the record's name and an excerpt).
func userMayReadRecord(ctx context.Context, authz plugincaps.AuthorizationPort, records RecordReader, userID, entityType, entityID string) bool {
	if authz == nil {
		return false
	}
	scope := tenant.FromContext(ctx)
	userCtx, err := plugincaps.ContextForUser(ctx, authz, plugincaps.AuthorizeRequest{
		UserID: userID, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
	})
	if err != nil || userCtx == nil {
		return false
	}
	return mayReadRecord(userCtx, authz, records, entityType, entityID)
}

// recordLabel is the name a record goes by in a notification.
func recordLabel(row map[string]any) string {
	for _, key := range []string{"title", "name", "display_name", "reference", "number", "code"} {
		if v := strings.TrimSpace(conv.AsString(row[key])); v != "" {
			return v
		}
	}
	return ""
}

// excerpt is text cut to at most limit characters, ending in "…" when cut.
func excerpt(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return strings.TrimSpace(string(runes[:limit-1])) + "…"
}

// Links are paths inside the ERP app (the inbox prefixes /erp; an email
// prefixes the workspace's address).

func taskLink(taskID string) string {
	return "/collaboration/tasks?record=" + url.QueryEscape(taskID)
}

// commentLink opens the discussion the comment is in, scrolled to it: a
// task's on the work board, a project's on its page. Other records have no
// discussion screen to open.
func commentLink(entityType, entityID, commentID string) string {
	comment := "&comment=" + url.QueryEscape(commentID)
	switch strings.ToLower(strings.TrimSpace(entityType)) {
	case "task":
		return "/collaboration/board?task=" + url.QueryEscape(entityID) + comment
	case "project":
		return "/collaboration/project?id=" + url.QueryEscape(entityID) + comment
	default:
		return ""
	}
}
