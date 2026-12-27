package service

import (
	"context"
	"strings"
	"time"

	supporttypes "github.com/LinearBits/linear-erp/internal/modules/support/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var caseStatusRule = entityplugin.StatusRule{
	Allowed: supporttypes.Statuses,
	Message: "invalid support status",
}

var articleStatuses = []string{"draft", "published", "archived"}

var supportCaseRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "subject", Message: "support case subject is required"},
}

func NormalizeSupportCaseCreate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, supportCaseRequiredStrings, false); err != nil {
		return err
	}
	if err := normalizePriority(data); err != nil {
		return err
	}
	if err := requireOpenOnCreate(data); err != nil {
		return err
	}
	rule := caseStatusRule
	rule.Default = "open"
	return entityplugin.NormalizeStatusRule(data, rule, false)
}

// NormalizeNewSupportCase validates a new support case and gives it the company's next
// support case number.
func (s *Service) NormalizeNewSupportCase(ctx context.Context, data map[string]any) error {
	if err := NormalizeSupportCaseCreate(ctx, data); err != nil {
		return err
	}
	return docnumber.Assign(ctx, s.deps.DB, data, supporttypes.NumberField, supporttypes.NumberSeries, supporttypes.NumberPrefix)
}

func NormalizeSupportCaseUpdate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, supportCaseRequiredStrings, true); err != nil {
		return err
	}
	if err := normalizePriority(data); err != nil {
		return err
	}
	// A lifecycle persist includes the new status. Generic writes have already
	// had status stripped, so accepting a known status here does not open a bypass.
	return entityplugin.NormalizeStatusRule(data, caseStatusRule, true)
}

// NormalizeSupportCaseChange validates a change to a stored case and gives it
// the targets of the company's own SLA rule for what it becomes.
func (s *Service) NormalizeSupportCaseChange(ctx context.Context, id string, data map[string]any) error {
	if err := NormalizeSupportCaseUpdate(ctx, data); err != nil {
		return err
	}
	return s.refreshSLA(ctx, id, data)
}

// NormalizeSupportArticleCreate validates a new article (its title is `name`).
func NormalizeSupportArticleCreate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := normalizeArticleTitle(data); err != nil {
		return err
	}
	if strings.TrimSpace(conv.AsString(data["body"])) == "" {
		return apperr.Validation("support article body is required")
	}
	if err := normalizeStatus(data, articleStatuses, "draft"); err != nil {
		return err
	}
	stampPublishedAt(data)
	return nil
}

func NormalizeSupportArticleUpdate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if _, ok := data["name"]; ok {
		if err := normalizeArticleTitle(data); err != nil {
			return err
		}
	}
	if val, ok := data["body"]; ok && strings.TrimSpace(conv.AsString(val)) == "" {
		return apperr.Validation("support article body is required")
	}
	if err := normalizeStatusUpdate(data, articleStatuses); err != nil {
		return err
	}
	stampPublishedAt(data)
	return nil
}

func normalizeArticleTitle(data map[string]any) error {
	title := strings.TrimSpace(conv.AsString(data["name"]))
	if title == "" {
		return apperr.Validation("support article title is required")
	}
	data["name"] = title
	return nil
}

// stampPublishedAt sets published_at when a write publishes the article; the
// client never sets it. An update of an article that is already published
// keeps its date (see Service.NormalizeSupportArticleUpdate).
func stampPublishedAt(data map[string]any) {
	delete(data, "published_at")
	if data["status"] == "published" {
		data["published_at"] = time.Now().UTC()
	}
}

func normalizeStatus(data map[string]any, allowed []string, fallback string) error {
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: allowed, Default: fallback, Message: "invalid support status"}, false)
}

// requireOpenOnCreate rejects a case opened already pending, resolved or closed.
// Those statuses are reached through escalate, resolve and close.
func requireOpenOnCreate(data map[string]any) error {
	rawStatus, ok := data["status"]
	if !ok || rawStatus == nil {
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(rawStatus)))
	if status != "" && status != "open" {
		return apperr.Validation("support case status must be open on create; use lifecycle actions to advance")
	}
	return nil
}

func normalizePriority(data map[string]any) error {
	val, ok := data["priority"]
	if !ok || val == nil {
		return nil
	}
	priority := strings.ToLower(strings.TrimSpace(conv.AsString(val)))
	if priority == "" {
		delete(data, "priority")
		return nil
	}
	for _, allowed := range supporttypes.Priorities {
		if priority == allowed {
			data["priority"] = priority
			return nil
		}
	}
	return apperr.Validation("invalid support case priority")
}

func normalizeStatusUpdate(data map[string]any, allowed []string) error {
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: allowed, Default: "", Message: "invalid support status"}, true)
}

// NormalizeSupportArticleUpdate is NormalizeSupportArticleUpdate for a stored
// article: saving an article that is already published (the edit form echoes
// its status) keeps the original published_at.
func (s *Service) NormalizeSupportArticleUpdate(ctx context.Context, id string, data map[string]any) error {
	if err := NormalizeSupportArticleUpdate(ctx, data); err != nil {
		return err
	}
	if data["status"] != "published" {
		return nil
	}
	port := s.deps.CRUD
	stored, err := port.Get(ctx, supporttypes.EntitySupportArticle, id)
	if err != nil {
		return err
	}
	if stored != nil && conv.AsString(stored["status"]) == "published" {
		delete(data, "published_at")
	}
	return nil
}
