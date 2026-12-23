package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Notices the ERP sends by itself (a late ticket, an overdue invoice, a
// product running low) can come many at a time: a stock count may take fifty
// products below their level. One person gets one line per kind and company
// day: the first event writes it, later ones add to it and mark it unread
// again. An event is told to a person once: its key stays on the line, so
// neither a redelivery nor the next day's scan repeats it.

// The notification types, each with a switch on the notification preferences
// page (web modules/workspace/collaboration/lib/notificationPrefs.ts).
const (
	noticeLate        = "late_ticket"
	noticeOverdue     = "overdue"
	noticeTaskOverdue = "task_overdue"
	noticeLowStock    = "low_stock"
)

// digestTypes are emailed through the mail queue, several events in one mail
// (noticeWriter.queueEmail), not one mail per notification.
var digestTypes = map[string]bool{noticeLate: true, noticeOverdue: true, noticeTaskOverdue: true, noticeLowStock: true}

const (
	noticeMailKind = "notice"
	// noticeMailEvery is how often a person who turned a kind's email on may
	// be mailed about it: everything that happened meanwhile is in one mail.
	noticeMailEvery = 15 * time.Minute
	noticeListed    = 8
	noticeKeysKept  = 1000
)

// notice is one event as one person reads it.
type notice struct {
	kind string
	// line separates the lines of one kind (invoices to collect, bills to pay).
	line string
	// key names what happened: the record and the target or due date it missed.
	key string
	// label names the record in a list of several.
	label string
	// title, message and link are for one event alone; the record is linked.
	title, message, link string
	entityType, entityID string
	// titleMany and linkMany are for the line once it holds several.
	titleMany func(n int) string
	linkMany  string
	priority  string
}

type noticeWriter struct {
	deps  pluginkit.ServiceDeps
	notes *crud.CompositeService
	now   func() time.Time
}

// tell adds nt to the line of each recipient. ctx carries the company's scope.
func (w noticeWriter) tell(ctx context.Context, nt notice, day time.Time, recipients []string) error {
	recipients = slices.Compact(slices.Sorted(slices.Values(recipients)))
	if len(recipients) == 0 {
		return nil
	}
	return db.WithReadCommittedTx(ctx, w.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		for _, userID := range recipients {
			if err := w.tellOne(ctx, nt, nt.line+"|"+day.Format(time.DateOnly), userID); err != nil {
				return fmt.Errorf("tell %s of %s: %w", userID, nt.key, err)
			}
		}
		return nil
	})
}

func (w noticeWriter) tellOne(ctx context.Context, nt notice, line, userID string) error {
	scope := tenant.FromContext(ctx)
	q := db.Querier(ctx, w.deps.DB)
	// Two events at once must not write two lines.
	if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "notice:"+scope.CompanyID+":"+userID+":"+line); err != nil {
		return err
	}
	var told bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM notifications
			WHERE tenant_id = $1::uuid AND company_id = $2 AND auth_user_id = $3
			  AND metadata @> jsonb_build_object('notice_keys', jsonb_build_array($4::text)))`,
		scope.TenantID, scope.CompanyID, userID, nt.key).Scan(&told); err != nil || told {
		return err
	}
	recipient, known := loadNotificationRecipient(ctx, w.deps, userID)
	if !known {
		return nil
	}
	channels := channelsFor(recipient.prefs, nt.kind, w.now())

	var id string
	var raw []byte
	err := q.QueryRow(ctx, `SELECT id, metadata FROM notifications
		WHERE tenant_id = $1::uuid AND company_id = $2 AND auth_user_id = $3 AND type = $4 AND deleted_at IS NULL
		  AND metadata @> jsonb_build_object('notice_line', $5::text)
		ORDER BY created_at DESC LIMIT 1 FOR UPDATE`,
		scope.TenantID, scope.CompanyID, userID, nt.kind, line).Scan(&id, &raw)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		created, err := w.notes.Create(ctx, map[string]any{
			"auth_user_id": userID,
			"type":         nt.kind,
			"priority":     nt.priority,
			"title":        nt.title,
			"message":      nt.message,
			"entity_type":  nt.entityType,
			"entity_id":    nt.entityID,
			"entity_name":  nt.label,
			"action_url":   nt.link,
			"metadata": map[string]any{
				"notice_line": line, "notice_keys": []string{nt.key}, "notice_labels": []string{nt.label}, "notice_count": 1,
			},
		})
		if err != nil {
			return err
		}
		id = crud.Stringify(created["id"])
		return w.queueEmail(ctx, channels, recipient.email, id, nt.title, nt.message, nt.link)
	case err != nil:
		return err
	}
	var held noticeLine
	if err := json.Unmarshal(raw, &held); err != nil {
		return fmt.Errorf("read notification %s: %w", id, err)
	}
	held.add(nt)
	metadata, err := json.Marshal(held)
	if err != nil {
		return err
	}
	title, message := nt.titleMany(held.Count), held.message()
	if _, err := q.Exec(ctx, `UPDATE notifications SET title = $2, message = $3, action_url = $4, metadata = $5,
			entity_id = NULL, entity_name = NULL, is_read = $6, read_at = CASE WHEN $6 THEN now() END,
			created_at = now(), updated_at = now()
		WHERE id = $1`, id, title, message, siteLink(nt.linkMany), metadata, !channels.inApp); err != nil {
		return err
	}
	if err := events.PublishDomainEvent(ctx, w.deps.EventBus, w.deps.Outbox, events.EntityUpdated,
		scope.TenantID, scope.CompanyID, id, "Notification", nil); err != nil {
		return err
	}
	return w.queueEmail(ctx, channels, recipient.email, id, title, message, nt.linkMany)
}

// noticeLine is the metadata of a line: what it already holds.
type noticeLine struct {
	Line   string   `json:"notice_line"`
	Keys   []string `json:"notice_keys"`
	Labels []string `json:"notice_labels"`
	Count  int      `json:"notice_count"`
}

func (l *noticeLine) add(nt notice) {
	l.Count++
	if len(l.Keys) < noticeKeysKept {
		l.Keys = append(l.Keys, nt.key)
	}
	if len(l.Labels) < noticeListed {
		l.Labels = append(l.Labels, nt.label)
	}
}

func (l *noticeLine) message() string {
	text := strings.Join(l.Labels, ", ")
	if more := l.Count - len(l.Labels); more > 0 {
		text += " and " + strconv.Itoa(more) + " more"
	}
	return text + "."
}

// queueEmail mails the line at the end of the current quarter of an hour, when
// the person turned this kind's email on. What is added to the line until then
// replaces the waiting mail.
func (w noticeWriter) queueEmail(ctx context.Context, channels notificationChannels, to, notificationID, title, message, link string) error {
	if !channels.email || !w.deps.Mail.Available() || mailqueue.ValidAddress(to) == "" {
		return nil
	}
	data := email.NotificationData{Title: title, Message: message}
	text := title + "\n\n" + message
	if base := notificationLinkBase(ctx, w.deps, tenant.FromContext(ctx).TenantID); base != "" {
		data.ActionURL, data.ActionText = base+appLink(link), "Open"
		data.ManageURL = base + notificationSettingsPath
		text += "\n\n" + data.ActionURL + "\n\nStop these emails: " + data.ManageURL
	}
	html, err := email.NewRenderer().RenderNotification(data)
	if err != nil {
		return err
	}
	sendAt := w.now().Truncate(noticeMailEvery).Add(noticeMailEvery)
	_, err = w.deps.Mail.Schedule(ctx, mailqueue.Mail{
		DedupeKey: "notice:" + notificationID + ":" + strconv.FormatInt(sendAt.Unix(), 10),
		Kind:      noticeMailKind, EntityType: "Notification", EntityID: notificationID,
		To: to, Subject: title, HTML: html, Text: text, SendAt: sendAt, ExpiresAt: sendAt.Add(12 * time.Hour),
	})
	return err
}
