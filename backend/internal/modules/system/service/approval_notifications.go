package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/notifycopy"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// An approval request reaches people through the bell: whoever may decide it
// is told it waits for them (approval.requested when it is submitted and
// again when a chain request moves to its next stage, approval.escalated and
// approval.reminded later), and whoever asked is told how it was decided
// (approval.decided). Each notification links to the request in the
// Approvals inbox and carries the keys the client translates it from
// (notifycopy). The notifications go through the Notification service, so
// each user's in-app and email choices apply.

const (
	approvalsInboxURL = "/operations/approvals"
	// tillApprovalsURL is where a till request is decided: it shows the
	// amount and what the cashier wrote, and approving sends the till its token.
	tillApprovalsURL = "/pos/approvals"
)

// tillApprovalRecord is the record type of a request sent from a till.
const tillApprovalRecord = approvalchain.POSApprovalEntity

// approvalLink opens the request itself: a till's in Till approvals, any other
// in the Approvals inbox.
func approvalLink(recordType, approvalID string) string {
	page := approvalsInboxURL
	if strings.EqualFold(recordType, tillApprovalRecord) {
		page = tillApprovalsURL
	}
	return page + "?record=" + approvalID
}

// Translation keys of the approval notifications (frontend
// components/context/translations/common.ts).
const (
	approvalCopyPrefix       = "notifications.approval."
	approvalMessageKey       = approvalCopyPrefix + "message"
	approvalMessageReasonKey = approvalCopyPrefix + "messageWithReason"
)

// RegisterApprovalNotifications subscribes the approval notifications.
func RegisterApprovalNotifications(bus *events.Bus, deps pluginkit.ServiceDeps) {
	if bus == nil || deps.DB == nil {
		return
	}
	n := approvalNotifier{deps: deps, notes: newNotificationService(deps)}
	bus.Subscribe(events.ApprovalRequested, "system.notify_approvers", n.onRequested)
	bus.Subscribe(events.ApprovalDecided, "system.notify_requester", n.onDecided)
	bus.Subscribe(events.ApprovalEscalated, "system.notify_escalation", n.onEscalated)
	bus.Subscribe(events.ApprovalReminded, "system.notify_reminder", n.onReminded)
}

type approvalNotifier struct {
	deps  pluginkit.ServiceDeps
	notes *crud.CompositeService
}

func (n approvalNotifier) scoped(ctx context.Context, e events.Event) context.Context {
	return tenant.WithScope(ctx, tenant.Scope{TenantID: e.TenantID, CompanyID: e.CompanyID})
}

// approvalAsk is how a request is announced to the people who may decide it.
type approvalAsk struct {
	// kind names the translation key: requested, escalated or reminded.
	kind string
	// titleSuffix follows the record type in the English title.
	titleSuffix string
}

var (
	askRequested = approvalAsk{"requested", " waiting for your approval"}
	askEscalated = approvalAsk{"escalated", " overdue: waiting for your approval"}
	askReminded  = approvalAsk{"reminded", " still waiting for your approval"}
)

func (n approvalNotifier) onRequested(ctx context.Context, e events.Event) error {
	if e.TenantID == "" || e.CompanyID == "" {
		return nil
	}
	// A chain request that moved to its next stage no longer waits for the
	// previous stage's approvers: their notifications stop counting as unread.
	if err := n.closeWaitingNotifications(n.scoped(ctx, e), e); err != nil {
		return err
	}
	return n.notifyApprovers(ctx, e, askRequested)
}

// onEscalated tells everyone who may now decide an overdue request, the
// escalation target it just went to included.
func (n approvalNotifier) onEscalated(ctx context.Context, e events.Event) error {
	return n.notifyApprovers(ctx, e, askEscalated)
}

// onReminded reminds everyone who may decide a request that still waits
// (Settings > Workflow, approval reminders).
func (n approvalNotifier) onReminded(ctx context.Context, e events.Event) error {
	return n.notifyApprovers(ctx, e, askReminded)
}

// closeWaitingNotifications marks the request's unread "waiting for your
// approval" notifications read, except the ones this event wrote itself (a
// redelivery must not hide what its first delivery told).
func (n approvalNotifier) closeWaitingNotifications(ctx context.Context, e events.Event) error {
	if _, err := n.deps.DB.Exec(ctx, `UPDATE notifications SET is_read = true, read_at = now(), updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL
		  AND type = 'approval' AND is_read = false
		  AND metadata @> jsonb_build_object('approval_id', $3::text)
		  AND metadata->>'source_event' IS DISTINCT FROM $4`,
		e.TenantID, e.CompanyID, e.EntityID, e.DedupKey); err != nil {
		return fmt.Errorf("close approval notifications of %s: %w", e.EntityID, err)
	}
	return nil
}

func (n approvalNotifier) notifyApprovers(ctx context.Context, e events.Event, ask approvalAsk) error {
	if e.TenantID == "" || e.CompanyID == "" {
		return nil
	}
	ctx = n.scoped(ctx, e)
	requesters := []string{e.ActorID}
	if row, err := n.deps.CRUD.Get(ctx, approvalWorkflowEntity, e.EntityID); err == nil {
		requesters = append(requesters, approvalRequesters(row)...)
	}
	tokens := approverTokens(e.Payload["approvers"])
	recipients, err := n.approverUsers(ctx, tokens, requesters)
	if err != nil {
		return err
	}
	if len(recipients) == 0 {
		// Nobody but the requesters can decide (a shop with one
		// administrator, whose own action a workflow asks approval for). The
		// request is then theirs to decide (approvalchain's sole-approver
		// rule), and it must not wait in the inbox unannounced.
		if recipients, err = n.approverUsers(ctx, tokens, nil); err != nil {
			return err
		}
	} else if recipients, err = approvalchain.WithStandIns(ctx, n.deps.DB, recipients, conv.AsString(e.Payload["record_type"]), requesters, time.Now()); err != nil {
		return err
	}
	copy := n.approvalCopy(ctx, e.Payload)
	if stage := conv.ToInt(e.Payload["stage"]); stage > 0 {
		copy.params["stage"] = stage
	}
	return n.notify(ctx, e, recipients, map[string]any{
		"title":   copy.record + ask.titleSuffix,
		"message": copy.message,
	}, approvalCopyPrefix+ask.kind+".title", copy.messageKey(""), copy.params)
}

func (n approvalNotifier) onDecided(ctx context.Context, e events.Event) error {
	if e.TenantID == "" || e.CompanyID == "" {
		return nil
	}
	ctx = n.scoped(ctx, e)
	// The request no longer waits for anyone: its "waiting for your approval"
	// notifications stop counting as unread.
	if err := n.closeWaitingNotifications(ctx, e); err != nil {
		return err
	}
	row, err := n.deps.CRUD.Get(ctx, approvalWorkflowEntity, e.EntityID)
	if err != nil {
		return nil // the request is gone; nobody to tell
	}
	var recipients []string
	for _, id := range approvalRequesters(row) {
		// Whoever decided their own request knows how it went.
		if id != "" && id != e.ActorID && !slices.Contains(recipients, id) {
			recipients = append(recipients, id)
		}
	}
	status := strings.ToLower(conv.AsString(e.Payload["status"]))
	kind, titleSuffix := status, " "+status
	if decidedBySystem(row) {
		// Nobody decided it within the company's time limit.
		kind, titleSuffix = "expired", " rejected automatically"
	}
	copy := n.approvalCopy(ctx, e.Payload)
	reason := strings.TrimSpace(conv.AsString(e.Payload["reason"]))
	message := copy.message
	if reason != "" {
		message += ". Reason: " + reason
		copy.params["reason"] = reason
	}
	copy.params["status"] = status
	if err := n.notify(ctx, e, recipients, map[string]any{
		"title":   copy.record + titleSuffix,
		"message": message,
	}, approvalCopyPrefix+kind+".title", copy.messageKey(reason), copy.params); err != nil {
		return err
	}
	return n.tellStoodInFor(ctx, e, row, recipients, copy, titleSuffix, message)
}

// tellStoodInFor tells the approvers whose stand-in decided a stage how the
// request ended.
func (n approvalNotifier) tellStoodInFor(ctx context.Context, e events.Event, row map[string]any, told []string, copy approvalCopy, titleSuffix, message string) error {
	var away []string
	for _, entry := range approvalchain.History(row) {
		if id := conv.AsString(entry[approvalchain.HistoryOnBehalfKey]); id != "" && !slices.Contains(told, id) && !slices.Contains(away, id) {
			away = append(away, id)
		}
	}
	return n.notify(ctx, e, away, map[string]any{
		"title":   copy.record + titleSuffix,
		"message": message + ". Your stand-in decided for you.",
	}, "", "", nil)
}

// decidedBySystem reports whether the request's closing decision was the
// system's (an expired request), not a person's.
func decidedBySystem(row map[string]any) bool {
	history := approvalchain.History(row)
	return len(history) > 0 && conv.AsString(history[len(history)-1][approvalchain.HistoryRoleKey]) == approvalchain.SystemDecider
}

// notify writes one notification per recipient: the English title and
// message in base, the link to the request, and the translation keys and
// params the client renders the text from in the reader's language.
func (n approvalNotifier) notify(ctx context.Context, e events.Event, recipients []string, base map[string]any, titleKey, messageKey string, params map[string]any) error {
	if len(recipients) == 0 {
		return nil
	}
	key := e.DedupKey
	// An event is delivered at least once: batch-check which recipients already
	// received this source_event so retries never duplicate rows and large
	// recipient sets never issue N+1 EXISTS queries.
	alreadyNotified := findExistingSourceEventRecipients(ctx, n.deps.DB, e.TenantID, e.CompanyID, recipients, key)
	for _, userID := range recipients {
		if alreadyNotified[userID] {
			continue
		}
		metadata := map[string]any{"source_event": key, "approval_id": e.EntityID}
		data := map[string]any{
			"auth_user_id": userID,
			"type":         "approval",
			"priority":     "normal",
			"entity_type":  conv.AsString(e.Payload["record_type"]),
			"entity_id":    conv.AsString(e.Payload["record_id"]),
			"action_url":   approvalLink(conv.AsString(e.Payload["record_type"]), e.EntityID),
			"metadata":     notifycopy.Metadata(metadata, titleKey, messageKey, params),
		}
		for k, v := range base {
			data[k] = v
		}
		if _, err := n.notes.Create(ctx, data); err != nil {
			return fmt.Errorf("notify %s of approval %s: %w", userID, e.EntityID, err)
		}
	}
	return nil
}

// findExistingSourceEventRecipients returns the subset of recipients who already
// hold a live notification for (tenantID, companyID, source_event=key) using a
// single GIN-indexed jsonb containment query.
func findExistingSourceEventRecipients(
	ctx context.Context,
	pool db.Pool,
	tenantID, companyID string,
	recipients []string,
	key string,
) map[string]bool {
	out := make(map[string]bool)
	if pool == nil || key == "" || len(recipients) == 0 {
		return out
	}
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT auth_user_id
		  FROM notifications
		 WHERE tenant_id = $1::uuid
		   AND company_id = $2
		   AND deleted_at IS NULL
		   AND auth_user_id = ANY($3::text[])
		   AND metadata @> jsonb_build_object('source_event', $4::text)`,
		tenantID, companyID, recipients, key)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var uid string
		if scanErr := rows.Scan(&uid); scanErr == nil && uid != "" {
			out[uid] = true
		}
	}
	if err := rows.Err(); err != nil {
		return out
	}
	return out
}

// approverUsers resolves required_approvers tokens ("user:<id>", a role, or
// a custom role id) to the active users of the company who may decide,
// without the requesters.
func (n approvalNotifier) approverUsers(ctx context.Context, tokens, exclude []string) ([]string, error) {
	return approvalchain.UsersWhoMayDecide(ctx, n.deps.DB, tokens, exclude)
}

// approverTokens reads required_approvers as an event carries it: a list of
// tokens ("manager", "user:<id>"), decoded or still JSON.
func approverTokens(raw any) []string {
	if b, ok := raw.(json.RawMessage); ok {
		var decoded any
		if json.Unmarshal(b, &decoded) == nil {
			raw = decoded
		}
	}
	if s, ok := raw.(string); ok {
		var decoded any
		if json.Unmarshal([]byte(s), &decoded) == nil {
			raw = decoded
		} else {
			raw = []any{s}
		}
	}
	list, _ := raw.([]any)
	var out []string
	for _, item := range list {
		if v, ok := item.(string); ok {
			if t := strings.TrimSpace(v); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

// approvalRequesters are the users who asked: the chain's requesters, the
// requesters a rule request recorded (whoever submitted it and whoever
// entered the record), or else whoever created the request.
func approvalRequesters(row map[string]any) []string {
	if snap := approvalchain.SnapshotOf(row); snap != nil && len(snap.RequesterIDs) > 0 {
		return snap.RequesterIDs
	}
	if raw, ok := row["raw_payload"].(map[string]any); ok {
		if ids, ok := raw["requester_ids"].([]any); ok {
			var out []string
			for _, id := range ids {
				if text := strings.TrimSpace(conv.AsString(id)); text != "" && !slices.Contains(out, text) {
					out = append(out, text)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	for _, key := range []string{"created_by_id", "created_by"} {
		if id := strings.TrimSpace(conv.AsString(row[key])); id != "" {
			return []string{id}
		}
	}
	return nil
}

// approvalCopy is the English text of an approval notification and the
// params the client translates it from.
type approvalCopy struct {
	// record names the record type ("Purchase order").
	record string
	// message is the request's reference and what is at stake: "PO-12 ·
	// EGP 1,500.00", "Mai Employee, 2026-11-02 – 2026-11-04 · 3 days".
	message string
	params  map[string]any
}

// messageKey is the translation key of the message, with or without a reason.
func (c approvalCopy) messageKey(reason string) string {
	if reason != "" {
		return approvalMessageReasonKey
	}
	return approvalMessageKey
}

// approvalCopy composes the notification's text for a request's event
// payload. The params carry the parts separately: the record type (and its
// English name), the reference, and the amount as a number with what it
// counts and in which currency, so the client can format them for the
// reader; the English labels stay as fallbacks.
func (n approvalNotifier) approvalCopy(ctx context.Context, payload map[string]any) approvalCopy {
	recordType := conv.AsString(payload["record_type"])
	reference := approvalReference(payload)
	record := humanizeRecordType(recordType)
	// A till request is named by what is asked ("Discount of EGP 62.50"): the
	// approver decides it with a customer waiting.
	what, _, _ := strings.Cut(reference, " · ")
	till := strings.EqualFold(recordType, tillApprovalRecord) && what != ""
	if till {
		record = what
	}
	copy := approvalCopy{
		record:  record,
		message: reference,
		params: map[string]any{
			"record_type": snakeRecordType(recordType),
			"reference":   reference,
		},
	}
	copy.params["record"] = copy.record
	amount, ok := conv.AsFloat64(payload["amount"])
	if !ok {
		return copy
	}
	currency := ""
	if n.deps.DB != nil {
		_ = n.deps.DB.QueryRow(ctx, `SELECT coalesce(currency, '') FROM companies WHERE id = $1`,
			tenant.FromContext(ctx).CompanyID).Scan(&currency)
	}
	label := approvalAmountLabel(recordType, amount, currency)
	copy.message += " · " + label
	if till {
		copy.record += " of " + label
		copy.params["record"] = copy.record
	}
	copy.params["amount"] = label
	copy.params["amount_value"] = amount
	copy.params["amount_kind"] = approvalAmountKind(recordType)
	if currency = strings.TrimSpace(currency); currency != "" {
		copy.params["currency"] = currency
	}
	return copy
}

// snakeRecordType is the record type as a translation key segment:
// "PurchaseOrder" and "purchase_order" both read "purchase_order".
func snakeRecordType(recordType string) string {
	words := humanizeWords(recordType)
	for i, w := range words {
		words[i] = strings.ToLower(w)
	}
	return strings.Join(words, "_")
}

// approvalReference is how the request names its record ("PO-0012", "Mai
// Employee, 2026-11-02 – 2026-11-04"), or the record type when it has none.
func approvalReference(payload map[string]any) string {
	if ref := strings.TrimSpace(conv.AsString(payload["reference"])); ref != "" {
		return ref
	}
	return humanizeRecordType(conv.AsString(payload["record_type"]))
}

// What a request's amount counts (params.amount_kind).
const (
	amountKindMoney = "money"
	amountKindDays  = "days"
	amountKindHours = "hours"
)

// approvalAmountKind is what a record type's amount counts: a leave
// request's working days, a timesheet's hours, otherwise money.
func approvalAmountKind(recordType string) string {
	switch strings.ToLower(strings.TrimSpace(recordType)) {
	case approvalchain.RecordLeaveRequest, "leaverequest":
		return amountKindDays
	case approvalchain.RecordTimesheet:
		return amountKindHours
	}
	return amountKindMoney
}

// approvalAmountLabel reads a request's amount by what its record type counts.
func approvalAmountLabel(recordType string, amount float64, currency string) string {
	switch approvalAmountKind(recordType) {
	case amountKindDays:
		return countLabel(amount, "day")
	case amountKindHours:
		return countLabel(amount, "hour")
	}
	money := groupThousands(fmt.Sprintf("%.2f", amount))
	if currency = strings.TrimSpace(currency); currency != "" {
		return currency + " " + money
	}
	return money
}

func countLabel(n float64, unit string) string {
	s := strconv.FormatFloat(n, 'f', -1, 64)
	if n != 1 {
		unit += "s"
	}
	return s + " " + unit
}

// groupThousands puts commas in the whole part of "1234567.50".
func groupThousands(s string) string {
	whole, frac, _ := strings.Cut(s, ".")
	sign := ""
	if strings.HasPrefix(whole, "-") {
		sign, whole = "-", whole[1:]
	}
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := sign + b.String()
	if frac != "" {
		out += "." + frac
	}
	return out
}

// humanizeRecordType names a record type as a sentence-case phrase:
// "PurchaseOrder" and "purchase_order" read "Purchase order"; an acronym
// stays one word in capitals ("POSApproval", "pos_approval" read "POS approval").
func humanizeRecordType(recordType string) string {
	words := humanizeWords(recordType)
	if len(words) == 0 {
		return "A request"
	}
	for i, w := range words {
		switch {
		case recordTypeAcronyms[strings.ToLower(w)]:
			words[i] = strings.ToUpper(w)
		case i == 0:
			words[i] = strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
		default:
			words[i] = strings.ToLower(w)
		}
	}
	return strings.Join(words, " ")
}

// humanizeWords splits a record type into its words, however it is spelled.
func humanizeWords(recordType string) []string {
	var words []string
	for _, part := range strings.FieldsFunc(strings.TrimSpace(recordType), func(r rune) bool {
		return r == '_' || r == '-' || r == '.' || unicode.IsSpace(r)
	}) {
		words = append(words, splitCamel(part)...)
	}
	return words
}

// recordTypeAcronyms are the words a record type spells in capitals.
var recordTypeAcronyms = map[string]bool{"pos": true, "po": true, "grn": true, "rma": true, "vat": true}

// splitCamel splits "POSApproval" into "POS", "Approval": a word starts at an
// upper-case letter after a lower-case one, and at the last capital of a run
// followed by a lower-case letter.
func splitCamel(s string) []string {
	runes := []rune(s)
	var out []string
	start := 0
	for i := 1; i < len(runes); i++ {
		prev, cur := runes[i-1], runes[i]
		next := rune(0)
		if i+1 < len(runes) {
			next = runes[i+1]
		}
		if unicode.IsUpper(cur) && (unicode.IsLower(prev) || (unicode.IsUpper(prev) && unicode.IsLower(next))) {
			out = append(out, string(runes[start:i]))
			start = i
		}
	}
	return append(out, string(runes[start:]))
}
