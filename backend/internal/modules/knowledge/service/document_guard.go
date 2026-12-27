package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var documentOpenApproval = map[string]struct{}{
	"": {}, "draft": {}, "changes_requested": {},
}

func NewDocumentService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("Document", "knowledge")
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if err := normalizeDocumentCreate(ctx, data); err != nil {
			return err
		}
		stampDocumentAuthor(ctx, deps, data)
		return nil
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		return normalizeDocumentUpdate(ctx, deps, id, data)
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

func normalizeDocumentCreate(ctx context.Context, data map[string]any) error {
	title := strings.TrimSpace(conv.AsString(data["title"]))
	if title == "" {
		return apperr.Validation("a document needs a title")
	}
	data["title"] = title
	if err := normalizeDocumentDraftStatus(data, "status"); err != nil {
		return err
	}
	if err := normalizeDocumentDraftStatus(data, "approval_status"); err != nil {
		return err
	}
	if err := normalizeDocumentBool(data, "is_public", true, false); err != nil {
		return err
	}
	if err := rejectDocumentLocks(data); err != nil {
		return err
	}
	return normalizeDocumentCounter(data, "view_count", true)
}

func normalizeDocumentUpdate(ctx context.Context, deps pluginkit.ServiceDeps, id string, data map[string]any) error {
	if err := rejectDocumentLocks(data); err != nil {
		return err
	}
	// The author is recorded when the document is written; an edit form that
	// echoes the stored record back changes nothing.
	delete(data, "author_id")
	delete(data, "author_name")
	notes, hasNotes := data["review_notes"]
	dropReviewRecord(data)
	if err := normalizeDocumentBool(data, "is_public", false, false); err != nil {
		return err
	}
	for _, field := range []string{"view_count", "helpful_count", "not_helpful_count"} {
		if err := normalizeDocumentCounter(data, field, false); err != nil {
			return err
		}
	}
	if _, ok := data["title"]; ok && strings.TrimSpace(conv.AsString(data["title"])) == "" {
		return apperr.Validation("a document needs a title")
	}
	if strings.TrimSpace(conv.AsString(data["title"])) != "" {
		data["title"] = strings.TrimSpace(conv.AsString(data["title"]))
	}
	if !movesDocument(data) {
		return nil
	}
	row, err := documentRow(ctx, deps, id)
	if err != nil {
		return err
	}
	decision, err := normalizeDocumentApproval(ctx, row, data)
	if err != nil {
		return err
	}
	stampDocumentReview(ctx, deps, data, decision, notes, hasNotes)
	return normalizeDocumentVisibility(row, data, decision)
}

// movesDocument reports whether a save can move the review or the publication:
// it sends one of them, or a text the review was about.
func movesDocument(data map[string]any) bool {
	for _, field := range []string{"approval_status", "status", "title", "content"} {
		if _, sent := data[field]; sent {
			return true
		}
	}
	return false
}

// documentReviewRecord is the review's record: when the document was
// submitted, who reviewed it, when, and what they said. The server writes it
// when a review moves (reviewed_by and review_date in the entity store);
// a client never does.
var documentReviewRecord = []string{"reviewed_by", "reviewed_by_name", "review_date", "review_notes", "submitted_date", "approval_history"}

func dropReviewRecord(data map[string]any) {
	for _, field := range documentReviewRecord {
		delete(data, field)
	}
}

// stampDocumentAuthor records the signed-in user as the author of a new
// document: readers see the name, and review refuses the author's approval.
// A caller who is not a user of the workspace (a support session) is not
// recorded: author_id names a user of the tenant.
func stampDocumentAuthor(ctx context.Context, deps pluginkit.ServiceDeps, data map[string]any) {
	dropReviewRecord(data)
	delete(data, "author_id")
	delete(data, "author_name")
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	user := documentUser(ctx, deps, caller)
	if user == nil {
		return
	}
	data["author_id"] = caller
	if name := userDisplayName(user); name != "" {
		data["author_name"] = name
	}
}

// stampDocumentReview records when a document was submitted, and with a
// reviewer's decision their name and notes (cleared when they give none).
func stampDocumentReview(ctx context.Context, deps pluginkit.ServiceDeps, data map[string]any, decision string, notes any, hasNotes bool) {
	switch decision {
	case "pending_review":
		data["submitted_date"] = deps.Now(ctx).UTC()
	case "approved", "rejected", "changes_requested":
		data["reviewed_by_name"] = documentUserName(ctx, deps, strings.TrimSpace(tenant.FromContext(ctx).UserID))
		data["review_notes"] = nil
		if text := strings.TrimSpace(conv.AsString(notes)); hasNotes && text != "" {
			data["review_notes"] = text
		}
	}
}

// documentUserName is a user's account name, else their email.
func documentUserName(ctx context.Context, deps pluginkit.ServiceDeps, userID string) string {
	return userDisplayName(documentUser(ctx, deps, userID))
}

// documentUser is the workspace's user userID, nil when there is none.
func documentUser(ctx context.Context, deps pluginkit.ServiceDeps, userID string) map[string]any {
	if deps.CRUD == nil || userID == "" {
		return nil
	}
	user, err := deps.CRUD.Get(ctx, "User", userID)
	if err != nil {
		return nil
	}
	return user
}

func userDisplayName(user map[string]any) string {
	if name := strings.TrimSpace(conv.AsString(user["full_name"])); name != "" {
		return name
	}
	return strings.TrimSpace(conv.AsString(user["email"]))
}

func normalizeDocumentDraftStatus(data map[string]any, field string) error {
	raw, ok := data[field]
	if !ok || strings.TrimSpace(conv.AsString(raw)) == "" {
		data[field] = "draft"
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	if status != "draft" {
		return apperr.Forbidden("a document starts as a draft")
	}
	data[field] = status
	return nil
}

// normalizeDocumentApproval checks a move of the review state and returns the
// state the save moves to ("" when it does not move it). An approval stands for
// the text the reviewer read: when its author changes the text of an approved
// document, the document waits for a review again. It stays published meanwhile,
// so nobody loses the article over a corrected word.
func normalizeDocumentApproval(ctx context.Context, row, data map[string]any) (string, error) {
	raw, sent := data["approval_status"]
	next := documentState(raw)
	current := documentState(row["approval_status"])
	if !sent || next == current {
		if current == "approved" && changesDocumentText(row, data) && wroteDocument(ctx, row) {
			data["approval_status"] = "pending_review"
			return "pending_review", nil
		}
		if sent {
			data["approval_status"] = next
		}
		return "", nil
	}
	switch next {
	case "pending_review":
		if _, open := documentOpenApproval[current]; !open {
			return "", apperr.Forbidden("only a draft can be submitted for review")
		}
	case "approved", "rejected", "changes_requested":
		if current != "pending_review" {
			return "", apperr.Forbidden("a document can only be reviewed while it is pending review")
		}
		if err := rejectDocumentSelfReview(ctx, row); err != nil {
			return "", err
		}
		data["status"] = "draft"
		if next == "approved" {
			data["status"] = "published"
		}
	default:
		return "", apperr.Forbidden("a document review cannot move to " + next)
	}
	data["approval_status"] = next
	return next, nil
}

// normalizeDocumentVisibility lets a save publish a document whose review is
// approved. decision is the state the save moves the review to.
func normalizeDocumentVisibility(row, data map[string]any, decision string) error {
	raw, ok := data["status"]
	if !ok {
		return nil
	}
	next := documentState(raw)
	data["status"] = next
	switch next {
	case "draft", "scheduled":
		return nil
	case "published":
		approved := decision == "approved" || (decision == "" && documentState(row["approval_status"]) == "approved")
		if approved || documentState(row["status"]) == "published" {
			return nil
		}
		return apperr.Forbidden("a document is published when its review is approved")
	}
	return apperr.Forbidden("a document status is draft, scheduled, or published")
}

func documentState(value any) string {
	return strings.ToLower(strings.TrimSpace(conv.AsString(value)))
}

func changesDocumentText(row, data map[string]any) bool {
	for _, field := range []string{"title", "content"} {
		if text, sent := data[field]; sent && conv.AsString(text) != conv.AsString(row[field]) {
			return true
		}
	}
	return false
}

func rejectDocumentSelfReview(ctx context.Context, row map[string]any) error {
	if strings.TrimSpace(tenant.FromContext(ctx).UserID) == "" {
		return apperr.Forbidden("a review is recorded by the signed-in reviewer")
	}
	if wroteDocument(ctx, row) {
		return apperr.Forbidden("the author cannot review their own document")
	}
	return nil
}

// wroteDocument reports whether the caller wrote the document. Both the named
// author and whoever created the record count: author_id is the client's to set,
// so naming someone else as author does not let the person who wrote the
// document approve it.
func wroteDocument(ctx context.Context, row map[string]any) bool {
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	for _, field := range []string{"author_id", "created_by_id"} {
		if caller != "" && strings.TrimSpace(conv.AsString(row[field])) == caller {
			return true
		}
	}
	return false
}

// rejectDocumentLocks keeps a save off the edit lock. The lock lives in
// document_locks; the lock columns of documents stay empty, and a client that
// sends the stored record back includes them: an empty one is dropped.
func rejectDocumentLocks(data map[string]any) error {
	for _, field := range []string{"locked_by", "locked_at", "lock_expires_at"} {
		if !entityplugin.IsBlank(data[field]) {
			return apperr.Forbidden("document locking owns the edit lock")
		}
		delete(data, field)
	}
	return nil
}

func normalizeDocumentBool(data map[string]any, field string, create bool, fallback bool) error {
	raw, ok := data[field]
	if !ok {
		if create {
			data[field] = fallback
		}
		return nil
	}
	value, ok := raw.(bool)
	if !ok {
		return apperr.Validation(field + " must be true or false")
	}
	data[field] = value
	return nil
}

func normalizeDocumentCounter(data map[string]any, field string, create bool) error {
	raw, ok := data[field]
	if !ok {
		return nil
	}
	count, ok := conv.AsWholeInt(raw)
	if !ok || count < 0 || (create && count != 0) {
		return apperr.Validation(field + " starts at zero and cannot be negative")
	}
	data[field] = count
	return nil
}

func documentRow(ctx context.Context, deps pluginkit.ServiceDeps, id string) (map[string]any, error) {
	if deps.CRUD == nil {
		return nil, apperr.Forbidden("a document review needs the stored row")
	}
	return deps.CRUD.Get(ctx, "Document", id)
}
