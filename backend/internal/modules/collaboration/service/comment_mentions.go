package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A mention is a person picked from the composer's list: the comment's text
// holds "@Their Name" and mentions holds {user_id, name}. A mention whose
// "@name" is no longer in the text is dropped, so deleting it un-mentions them.
// Each person is told once per comment: an edit notifies only the people it
// adds.

type commentMention struct {
	UserID string
	Name   string
}

const (
	maxCommentMentions  = 50
	maxMentionNameRunes = 120
	mentionExcerptRunes = 280
)

// readMentions reads a mentions list as a request sends it or the database
// returns it, without duplicates or entries missing an id or a name.
func readMentions(raw any) []commentMention {
	switch v := raw.(type) {
	case string:
		raw = decodeMentions([]byte(v))
	case []byte:
		raw = decodeMentions(v)
	case json.RawMessage:
		raw = decodeMentions(v)
	}
	var items []map[string]any
	switch v := raw.(type) {
	case []any:
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				items = append(items, m)
			}
		}
	case []map[string]any:
		items = v
	}
	out := make([]commentMention, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		id := strings.TrimSpace(conv.AsString(item["user_id"]))
		if id == "" {
			id = strings.TrimSpace(conv.AsString(item["id"]))
		}
		name := strings.Join(strings.Fields(conv.AsString(item["name"])), " ")
		if id == "" || name == "" || seen[id] || len([]rune(name)) > maxMentionNameRunes {
			continue
		}
		seen[id] = true
		out = append(out, commentMention{UserID: id, Name: name})
	}
	return out
}

func decodeMentions(b []byte) any {
	var out any
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	return out
}

// mentionsIn keeps the mentions whose "@name" the content still holds.
func mentionsIn(content string, mentions []commentMention) []commentMention {
	out := make([]commentMention, 0, len(mentions))
	for _, m := range mentions {
		if len(out) == maxCommentMentions {
			break
		}
		if strings.Contains(content, "@"+m.Name) {
			out = append(out, m)
		}
	}
	return out
}

func mentionRows(mentions []commentMention) []any {
	out := make([]any, 0, len(mentions))
	for _, m := range mentions {
		out = append(out, map[string]any{"user_id": m.UserID, "name": m.Name})
	}
	return out
}

// addedMentions are the mentions in after that before does not name.
func addedMentions(before, after []commentMention) []commentMention {
	had := make(map[string]bool, len(before))
	for _, m := range before {
		had[m.UserID] = true
	}
	var out []commentMention
	for _, m := range after {
		if !had[m.UserID] {
			out = append(out, m)
		}
	}
	return out
}

// normalizeCommentMentions stores the mentions the content holds: the ones
// sent, else the ones stored.
func normalizeCommentMentions(data map[string]any, content string, stored []commentMention) error {
	mentions := stored
	if raw, sent := data["mentions"]; sent && raw != nil {
		switch raw.(type) {
		case []any, []map[string]any:
		default:
			return apperr.Validation("mentions must be a list")
		}
		mentions = readMentions(raw)
	} else if sent {
		mentions = nil
	}
	data["mentions"] = mentionRows(mentionsIn(content, mentions))
	return nil
}

// requireMentionedMembers refuses a mention, new since stored, of someone the
// member lookup does not offer the caller (MemberDirectory): an id from
// another company or workspace, a deactivated or deleted account, or an id
// typed by hand. Mentions already stored stay as they are, so a comment
// naming someone who has since left can still be edited.
func requireMentionedMembers(ctx context.Context, members mentionMembers, mentions any, stored []commentMention) error {
	fresh := addedMentions(stored, readMentions(mentions))
	if len(fresh) == 0 {
		return nil
	}
	if members == nil {
		return apperr.ServiceUnavailable("mentions cannot be checked right now; try again in a moment")
	}
	ids := make([]string, 0, len(fresh))
	for _, m := range fresh {
		ids = append(ids, m.UserID)
	}
	found, err := members.Members(ctx, ids)
	if err != nil {
		return err
	}
	for _, m := range fresh {
		if _, ok := found[m.UserID]; !ok {
			return apperr.Validation("You can only mention active members of this company. Remove @" + m.Name +
				", or pick someone from the list that opens when you type @.")
		}
	}
	return nil
}

// notifyMentions tells the people a saved comment mentions for the first time
// (not in before): never its author, and only those who may view the record
// the comment is on.
func (c *commentReadService) notifyMentions(ctx context.Context, row map[string]any, before []commentMention) {
	if row == nil {
		return
	}
	fresh := addedMentions(before, readMentions(row["mentions"]))
	if len(fresh) == 0 {
		return
	}
	scope := tenant.FromContext(ctx)
	author := strings.TrimSpace(conv.AsString(row["created_by_id"]))
	if author == "" {
		author = strings.TrimSpace(scope.UserID)
	}
	entityType := strings.TrimSpace(conv.AsString(row["entity_type"]))
	entityID := strings.TrimSpace(conv.AsString(row["entity_id"]))
	commentID := strings.TrimSpace(conv.AsString(row["id"]))
	var label string
	if record, err := c.records.Get(ctx, entityType, entityID); err == nil && record != nil {
		label = recordLabel(record)
	}
	if label == "" {
		label = strings.TrimSpace(conv.AsString(row["linked_entity_name"]))
	}
	who := strings.TrimSpace(conv.AsString(row["user_name"]))
	if who == "" {
		who = "Someone"
	}
	title := who + " mentioned you in a comment"
	if label != "" {
		title = who + " mentioned you on " + label
	}
	for _, m := range fresh {
		if m.UserID == author || !c.memberMayReadRecord(ctx, m.UserID, entityType, entityID) {
			continue
		}
		data := map[string]any{
			"auth_user_id": m.UserID,
			"type":         mentionNotificationType,
			"priority":     "normal",
			"title":        title,
			"message":      excerpt(conv.AsString(row["content"]), mentionExcerptRunes),
			"entity_type":  entityType,
			"entity_id":    entityID,
			"metadata":     map[string]any{"comment_id": commentID},
		}
		if label != "" {
			data["entity_name"] = label
		}
		if who != "Someone" {
			data["actor_name"] = who
		}
		if link := commentLink(entityType, entityID, commentID); link != "" {
			data["action_url"] = link
		}
		notify(ctx, c.notes, data)
	}
}

// memberMayReadRecord reports whether userID, with their own role in the
// caller's company, may view the record (userMayReadRecord).
func (c *commentReadService) memberMayReadRecord(ctx context.Context, userID, entityType, entityID string) bool {
	return userMayReadRecord(ctx, c.authz, c.records, userID, entityType, entityID)
}
