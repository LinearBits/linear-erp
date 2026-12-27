package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// A user chooses, per notification type, whether it reaches them in the app
// and by email (Settings → Notifications, stored on user_preferences as
// notification_preferences: {"inApp": {type: bool}, "email": {type: bool},
// "dnd": {"enabled": bool, "until": time}}). Every notification is created
// through the Notification service — a workflow step, a mention, an
// assignment — so this is the one place the choice is applied.
//
// In the app a type is on unless turned off; a muted one is still stored, as
// read, so it never rings the bell but stays in the history. By email a type is
// off unless turned on (emailByDefault types: on unless turned off), and Do not
// disturb holds every email back.

// notificationSettingsPath is the page where a user turns each type's email
// on or off (Collaboration → Notification preferences, on its email tab);
// every notification email links to it.
const notificationSettingsPath = "/collaboration/notification-preferences?channel=email"

// emailByDefault are the types that email unless turned off: a payslip being
// ready is news an employee without the app open still needs.
var emailByDefault = map[string]bool{payslipNotificationType: true}

type notificationChannels struct {
	inApp bool
	email bool
}

func channelsFor(raw []byte, notificationType string, now time.Time) notificationChannels {
	t := strings.ToLower(strings.TrimSpace(notificationType))
	out := notificationChannels{inApp: true, email: emailByDefault[t]}
	if len(raw) == 0 {
		return out
	}
	var prefs struct {
		InApp map[string]bool `json:"inApp"`
		Email map[string]bool `json:"email"`
		DND   struct {
			Enabled bool       `json:"enabled"`
			Until   *time.Time `json:"until"`
		} `json:"dnd"`
	}
	if json.Unmarshal(raw, &prefs) != nil {
		return out
	}
	if on, ok := prefs.InApp[t]; ok {
		out.inApp = on
	}
	if on, ok := prefs.Email[t]; ok {
		out.email = on
	}
	if prefs.DND.Enabled && (prefs.DND.Until == nil || prefs.DND.Until.After(now)) {
		out.email = false
	}
	return out
}

type recipientDelivery struct {
	email string
	prefs []byte
}

func loadNotificationRecipient(ctx context.Context, deps pluginkit.ServiceDeps, userID string) (recipientDelivery, bool) {
	if deps.DB == nil || userID == "" {
		return recipientDelivery{}, false
	}
	var r recipientDelivery
	err := deps.DB.QueryRow(ctx, `SELECT coalesce(u.email, ''), up.notification_preferences
		FROM workspace_members u LEFT JOIN user_preferences up ON up.user_id = u.id AND up.deleted_at IS NULL
		WHERE u.id::text = $1 LIMIT 1`, userID).Scan(&r.email, &r.prefs)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			logging.InfraEvent(ctx, slog.LevelWarn, "system.notification_recipient_read_failed", logging.ErrorAttr(err), slog.String("user_id", userID))
		}
		return recipientDelivery{}, false
	}
	return r, true
}

// applyNotificationPreferences stores a notification the recipient muted in
// the app as already read.
func applyNotificationPreferences(ctx context.Context, deps pluginkit.ServiceDeps, data map[string]any) {
	recipient, ok := loadNotificationRecipient(ctx, deps, strings.TrimSpace(conv.AsString(data["auth_user_id"])))
	if !ok {
		return
	}
	if !channelsFor(recipient.prefs, conv.AsString(data["type"]), time.Now()).inApp {
		data["is_read"] = true
		data["read_at"] = time.Now().UTC()
	}
}

// notificationLinkBase is where an emailed link opens: the workspace's own
// address (its users sign in there, not on the main site), else the app's.
func notificationLinkBase(ctx context.Context, deps pluginkit.ServiceDeps, tenantID string) string {
	var host string
	if deps.DB != nil && strings.TrimSpace(tenantID) != "" {
		_ = deps.DB.QueryRow(ctx, `SELECT coalesce(host, '') FROM tenants WHERE id::text = $1`, tenantID).Scan(&host)
	}
	if origin := platformhttp.WorkspaceOrigin(deps.Config.AppBaseURL, deps.Config.AppBaseDomain, host); origin != "" {
		return origin
	}
	return strings.TrimRight(strings.TrimSpace(deps.Config.AppBaseURL), "/")
}

// emailNotification sends the notification by email when the recipient turned
// email on for its type. It runs in the background: a slow mail server never
// holds the write, and a failed send is logged, not returned.
func emailNotification(ctx context.Context, deps pluginkit.ServiceDeps, row map[string]any) {
	if deps.EmailSvc == nil || !deps.EmailSvc.Available() || digestTypes[strings.ToLower(conv.AsString(row["type"]))] {
		return
	}
	recipient, ok := loadNotificationRecipient(ctx, deps, strings.TrimSpace(conv.AsString(row["auth_user_id"])))
	if !ok || recipient.email == "" || !channelsFor(recipient.prefs, conv.AsString(row["type"]), time.Now()).email {
		return
	}
	data := email.NotificationData{
		Title:   conv.AsString(row["title"]),
		Message: conv.AsString(row["message"]),
	}
	if base := notificationLinkBase(ctx, deps, conv.AsString(row["tenant_id"])); base != "" {
		if link := appLink(conv.AsString(row["action_url"])); strings.HasPrefix(link, "/") && !strings.HasPrefix(link, "//") {
			data.ActionURL, data.ActionText = base+link, "Open"
		}
		data.ManageURL = base + notificationSettingsPath
	}
	send := func() {
		backgroundEmails.Go(func() {
			base := context.WithoutCancel(ctx)
			defer logging.Recover(base, "system.notification_email")
			// A payroll run or a broadcast notifies many people at once: the
			// sends queue here instead of opening a mail connection each. The
			// wait for a turn and the send have separate limits: with one
			// two-minute limit over both, a large run dropped every email
			// still waiting when it ran out.
			waitCtx, stopWaiting := context.WithTimeout(base, notificationEmailQueueWait)
			select {
			case notificationEmailSlots <- struct{}{}:
				stopWaiting()
				defer func() { <-notificationEmailSlots }()
			case <-waitCtx.Done():
				stopWaiting()
				logging.InfraEvent(base, slog.LevelWarn, "notification.email.failed",
					logging.ErrorAttr(waitCtx.Err()), slog.String("reason", "queue_wait_exceeded"))
				return
			}
			sendCtx, cancel := context.WithTimeout(base, notificationEmailSendTimeout)
			defer cancel()
			if err := deps.EmailSvc.SendNotification(sendCtx, recipient.email, data); err != nil {
				logging.InfraEvent(sendCtx, slog.LevelWarn, "notification.email.failed", logging.ErrorAttr(err))
			}
		})
	}
	// Inside a transaction the email waits for the commit: a rolled-back
	// notification is never announced.
	if !db.AfterCommit(ctx, send) {
		send()
	}
}

// backgroundEmails are the notification and welcome emails still being sent.
var backgroundEmails pluginkit.BackgroundTasks

// DrainBackgroundEmails waits for the module's emails still being sent.
func DrainBackgroundEmails(ctx context.Context) error { return backgroundEmails.Drain(ctx) }

// notificationEmailSlots bounds how many notification emails are sent at once.
var notificationEmailSlots = make(chan struct{}, 8)

// A notification email may wait notificationEmailQueueWait for its turn (a
// payroll run for a few thousand staff clears well inside it) and then has
// notificationEmailSendTimeout to be handed to the mail server.
const (
	notificationEmailQueueWait   = time.Hour
	notificationEmailSendTimeout = 2 * time.Minute
)
