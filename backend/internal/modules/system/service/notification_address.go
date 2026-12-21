package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	// erpAppPath is where the ERP web app is mounted. A notification's link is
	// a path of the whole site: the header bell lists every product's
	// notifications and opens the link as it is.
	erpAppPath = "/erp"
	// notificationEventType names ERP's notifications in the shared inbox.
	notificationEventType = "erp.activity"
)

// addressNotification puts an ERP notification in the recipient's LinearBits
// inbox: the header bell lists rows by profile, while ERP names its recipient
// by ERP account. An account no LinearBits member has opened yet keeps the row in
// ERP's own Notifications page only.
func addressNotification(ctx context.Context, deps pluginkit.ServiceDeps, data map[string]any) {
	data["action_url"] = siteLink(conv.AsString(data["action_url"]))
	if data["action_url"] == "" {
		delete(data, "action_url")
	}
	data["event_type"] = notificationEventType
	userID := strings.TrimSpace(conv.AsString(data["auth_user_id"]))
	if deps.DB == nil || userID == "" {
		return
	}
	var profileID string
	err := deps.DB.QueryRow(ctx, `SELECT pad_profile_id::text FROM users
		WHERE id::text = $1 AND deleted_at IS NULL AND pad_profile_id IS NOT NULL`, userID).Scan(&profileID)
	switch {
	case err == nil:
		data["profile_id"] = profileID
	case !errors.Is(err, pgx.ErrNoRows):
		// The notification is still written: ERP's own page shows it.
		logging.InfraEvent(ctx, slog.LevelWarn, "notification.profile_lookup_failed", logging.ErrorAttr(err))
	}
}

// siteLink is the site path of a page of the ERP app.
func siteLink(link string) string {
	link = strings.TrimSpace(link)
	if !strings.HasPrefix(link, "/") || strings.HasPrefix(link, "//") || isSiteLink(link) {
		return link
	}
	return erpAppPath + link
}

// appLink is a notification's path inside the ERP app, for an address that
// already ends at the app.
func appLink(link string) string {
	link = strings.TrimSpace(link)
	if isSiteLink(link) {
		return strings.TrimPrefix(link, erpAppPath)
	}
	return link
}

func isSiteLink(link string) bool {
	rest, ok := strings.CutPrefix(link, erpAppPath)
	return ok && (rest == "" || strings.ContainsRune("/?#", rune(rest[0])))
}
