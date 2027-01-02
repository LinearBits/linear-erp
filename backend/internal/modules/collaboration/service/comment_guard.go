package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func NewCommentService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	return newCommentService(deps, NewMemberDirectory(deps))
}

// newCommentService checks the people a comment newly mentions against members.
func newCommentService(deps pluginkit.ServiceDeps, members mentionMembers) *crud.CompositeService {
	cfg := crud.EntityConfigFor("Comment", "collaboration")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		return normalizeCommentCreate(ctx, deps, members, data)
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		return normalizeCommentUpdate(ctx, deps, members, id, data)
	}
	cfg.BeforeDelete = func(ctx context.Context, id string) error {
		_, err := authoredComment(ctx, deps, id)
		return err
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

func normalizeCommentCreate(ctx context.Context, deps pluginkit.ServiceDeps, members mentionMembers, data map[string]any) error {
	author := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if author == "" {
		return apperr.Forbidden("a comment is posted by the signed-in user")
	}
	if err := requireCommentContent(data); err != nil {
		return err
	}
	if err := requireCommentRecord(data); err != nil {
		return err
	}
	alignCommentRecord(data)
	if err := normalizeCommentPin(data, true); err != nil {
		return err
	}
	if err := normalizeCommentMentions(data, conv.AsString(data["content"]), nil); err != nil {
		return err
	}
	if err := requireMentionedMembers(ctx, members, data["mentions"], nil); err != nil {
		return err
	}
	if _, ok := data["is_edited"]; ok && conv.ToBool(data["is_edited"]) {
		return apperr.Forbidden("a new comment is not edited")
	}
	data["is_edited"] = false
	delete(data, "edited_at")
	data["created_by_id"] = author
	if name := accountName(ctx, deps, author); name != "" {
		data["user_name"] = name
	} else {
		delete(data, "user_name")
	}
	return nil
}

// accountName is the name readers see beside a comment or a notification: the
// user's account name, else its email. It is read from the account, never
// from the request, so a comment cannot be posted under someone else's name.
func accountName(ctx context.Context, deps pluginkit.ServiceDeps, userID string) string {
	if deps.CRUD == nil {
		return ""
	}
	user, err := deps.CRUD.Get(ctx, "User", userID)
	if err != nil || user == nil {
		return ""
	}
	if name := strings.TrimSpace(conv.AsString(user["full_name"])); name != "" {
		return name
	}
	return strings.TrimSpace(conv.AsString(user["email"]))
}

func normalizeCommentUpdate(ctx context.Context, deps pluginkit.ServiceDeps, members mentionMembers, id string, data map[string]any) error {
	if strings.TrimSpace(tenant.FromContext(ctx).UserID) == "" {
		return apperr.Forbidden("only the author can change a comment")
	}
	if rawID, hasID := data["id"]; hasID {
		if strings.TrimSpace(conv.AsString(rawID)) != strings.TrimSpace(id) {
			return apperr.Forbidden("a comment can only change its wording or its pin")
		}
		delete(data, "id")
	}
	rewrites := false
	for key := range data {
		switch key {
		case "content", "is_edited", "edited_at", "mentions":
			rewrites = true
		case "is_pinned":
		default:
			return apperr.Forbidden("a comment can only change its wording or its pin")
		}
	}
	if rewrites {
		if _, ok := data["content"]; ok {
			if err := requireCommentContent(data); err != nil {
				return err
			}
		}
		row, err := authoredComment(ctx, deps, id)
		if err != nil {
			return err
		}
		content := conv.AsString(row["content"])
		if _, ok := data["content"]; ok {
			content = conv.AsString(data["content"])
		}
		stored := readMentions(row["mentions"])
		if err := normalizeCommentMentions(data, content, stored); err != nil {
			return err
		}
		if err := requireMentionedMembers(ctx, members, data["mentions"], stored); err != nil {
			return err
		}
		data["is_edited"] = true
		data["edited_at"] = time.Now().UTC().Format(time.RFC3339)
	}
	return normalizeCommentPin(data, false)
}

func requireCommentContent(data map[string]any) error {
	content := strings.TrimSpace(conv.AsString(data["content"]))
	if content == "" {
		return apperr.Validation("a comment needs content")
	}
	data["content"] = content
	return nil
}

func requireCommentRecord(data map[string]any) error {
	entityType := strings.TrimSpace(conv.AsString(data["entity_type"]))
	entityID := strings.TrimSpace(conv.AsString(data["entity_id"]))
	if entityType == "" || entityID == "" {
		return apperr.Validation("a comment belongs to a record")
	}
	data["entity_type"] = entityType
	data["entity_id"] = entityID
	return nil
}

// alignCommentRecord keeps the linked record the one the comment is on: the
// record's read rights are checked on entity_type and entity_id.
func alignCommentRecord(data map[string]any) {
	data["linked_entity_type"] = data["entity_type"]
	data["linked_entity_id"] = data["entity_id"]
	if name := strings.TrimSpace(conv.AsString(data["entity_name"])); name != "" &&
		strings.TrimSpace(conv.AsString(data["linked_entity_name"])) == "" {
		data["linked_entity_name"] = name
	}
	delete(data, "entity_name")
	if parent := strings.TrimSpace(conv.AsString(data["parent_comment_id"])); parent != "" &&
		strings.TrimSpace(conv.AsString(data["parent_id"])) == "" {
		data["parent_id"] = parent
	}
	delete(data, "parent_comment_id")
}

func normalizeCommentPin(data map[string]any, create bool) error {
	raw, ok := data["is_pinned"]
	if !ok {
		if create {
			data["is_pinned"] = false
		}
		return nil
	}
	pinned, ok := raw.(bool)
	if !ok {
		return apperr.Validation("is_pinned must be true or false")
	}
	data["is_pinned"] = pinned
	return nil
}

// authoredComment is the stored comment, when the caller wrote it.
func authoredComment(ctx context.Context, deps pluginkit.ServiceDeps, id string) (map[string]any, error) {
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if caller == "" || deps.CRUD == nil {
		return nil, apperr.Forbidden("only the author can change a comment")
	}
	row, err := deps.CRUD.Get(ctx, "Comment", id)
	if err != nil {
		return nil, err
	}
	author := strings.TrimSpace(conv.AsString(row["created_by_id"]))
	if author == "" || author != caller {
		return nil, apperr.Forbidden("only the author can change a comment")
	}
	return row, nil
}
