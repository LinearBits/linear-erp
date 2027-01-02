package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func maskWebhookRecordForAPI(rec types.WebhookRecord, showMasked bool) types.WebhookRecord {
	if showMasked && rec.Secret != "" {
		rec.Secret = maskedWebhookSecret
	} else {
		rec.Secret = ""
	}
	return rec
}

func webhookRecordFromMap(it map[string]any) (types.WebhookRecord, error) {
	if it == nil {
		return types.WebhookRecord{}, apperr.Validation("webhook record is empty")
	}
	normalized := maps.Clone(it)
	events, err := normalizeWebhookEvents(normalized["events"])
	if err != nil {
		return types.WebhookRecord{}, apperr.Validation(err.Error())
	}
	normalized["events"] = events
	b, err := json.Marshal(normalized)
	if err != nil {
		return types.WebhookRecord{}, fmt.Errorf("marshal webhook: %w", err)
	}
	var r types.WebhookRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return types.WebhookRecord{}, fmt.Errorf("unmarshal webhook: %w", err)
	}
	return r, nil
}

// RegisterWebhook creates a new webhook subscription for a tenant.
func (s *DefaultWebhookService) RegisterWebhook(
	ctx context.Context,
	req types.RegisterWebhookRequest,
) (types.WebhookRecord, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultWebhookService.RegisterWebhook")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.WebhookRecord{}, err
	}
	if resolved.CompanyID == "" {
		return types.WebhookRecord{}, apperr.Validation("a webhook belongs to a company; select one")
	}

	name := strings.TrimSpace(req.Name)
	now := time.Now()
	rec := types.WebhookRecord{
		ID:        uuid.New().String(),
		TenantID:  resolved.TenantID,
		CompanyID: resolved.CompanyID,
		Name:      name,
		URL:       req.URL,
		Secret:    req.Secret,
		Events:    req.Events,
		Status:    "active",
		CreatedAt: now,
	}

	payload := map[string]any{
		"id":         rec.ID,
		"tenant_id":  resolved.TenantID,
		"company_id": resolved.CompanyID,
		"name":       name,
		"url":        req.URL,
		"secret":     req.Secret,
		"events":     req.Events,
		"status":     "active",
		"created_at": now,
	}

	created, err := s.Create(withWebhookDomainWrite(tenant.WithScope(ctx, resolved.Scope)), payload)
	if err != nil {
		return types.WebhookRecord{}, logging.LogAndReturn(ctx, "webhooks.register.create_failed", err)
	}
	rec, err = webhookRecordFromMap(created)
	if err != nil {
		return types.WebhookRecord{}, logging.LogAndReturn(ctx, "webhooks.register.map_failed", err)
	}
	if req.Secret != "" {
		rec.Secret = maskedWebhookSecret
	}

	logging.LogAuditTrail(
		ctx, "webhook.registered", webhookEntity, rec.ID, "register",
		slog.String("url_host", safeWebhookURL(rec.URL)),
		slog.Int("event_count", len(rec.Events)),
	)

	return maskWebhookRecordForAPI(rec, req.Secret != ""), nil
}

// ListWebhooks returns webhooks for a tenant.
func (s *DefaultWebhookService) ListWebhooks(
	ctx context.Context,
	req types.ListWebhooksRequest,
) (types.WebhookListResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultWebhookService.ListWebhooks")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.WebhookListResponse{}, err
	}

	filters := map[string]any{"tenant_id": resolved.TenantID, "deleted_at": nil}
	if resolved.CompanyID != "" {
		filters["company_id"] = resolved.CompanyID
	}
	if req.WebhookID != "" {
		filters["id"] = req.WebhookID
	}

	sort := req.Sort
	switch sort {
	case "", "-created_at":
		sort = "-created_at"
	case "name", "url", "status":
	default:
		return types.WebhookListResponse{}, apperr.Validation("unsupported webhook sort")
	}

	res := pagination.ResolveWithMax(req.Page, req.Size, 500)
	page, err := s.QueryPage(tenant.WithScope(ctx, resolved.Scope), plugincaps.QueryPageParams{
		Filters: filters, Query: strings.TrimSpace(req.Query), SearchFields: []string{"name", "url", "events", "status"},
		Sort: sort, Limit: res.Size, Offset: res.Offset, IncludeTotal: true,
	})
	if err != nil {
		return types.WebhookListResponse{}, logging.LogAndReturn(ctx, "webhooks.list.failed", err)
	}
	items := page.Items

	records := make([]types.WebhookRecord, 0, len(items))
	for _, it := range items {
		r, err := webhookRecordFromMap(it)
		if err != nil {
			return types.WebhookListResponse{}, logging.LogAndReturn(ctx, "webhooks.list.map_failed", err)
		}
		records = append(records, maskWebhookRecordForAPI(r, false))
	}

	return types.WebhookListResponse{
		Items: records,
		Total: pageTotal(page),
		Page:  int(res.Page),
		Size:  int(res.Size),
	}, nil
}

func pageTotal(page plugincaps.QueryPageResult) int {
	if page.Total == nil {
		return 0
	}
	return int(*page.Total)
}

// UpdateWebhook updates an existing webhook subscription.
func (s *DefaultWebhookService) UpdateWebhook(
	ctx context.Context,
	req types.UpdateWebhookRequest,
) (types.WebhookRecord, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultWebhookService.UpdateWebhook")
	defer span.End()
	if req.WebhookID == "" {
		return types.WebhookRecord{}, apperr.Validation("webhook_id is required")
	}

	hook, err := s.crudPort.Get(ctx, webhookEntity, req.WebhookID)
	if err != nil {
		return types.WebhookRecord{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.update.get_failed", "webhooks.service.UpdateWebhook", "get", err)
	}
	if hook == nil {
		return types.WebhookRecord{}, apperr.NotFound("webhook", req.WebhookID)
	}

	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(hook["tenant_id"]), crud.Stringify(hook["company_id"]))
	if err != nil {
		return types.WebhookRecord{}, err
	}
	scopedCtx := tenant.WithScope(ctx, resolved.Scope)

	payload := map[string]any{}
	if req.Name != nil {
		payload["name"] = *req.Name
	}
	if req.URL != "" {
		payload["url"] = req.URL
	}
	if len(req.Events) > 0 {
		payload["events"] = req.Events
	}
	if req.Status != "" {
		payload["status"] = req.Status
	}
	if req.Secret != "" {
		payload["secret"] = req.Secret
	}
	if len(payload) == 0 {
		return types.WebhookRecord{}, apperr.Validation("no fields to update")
	}

	if _, err := s.Update(withWebhookDomainWrite(scopedCtx), req.WebhookID, payload); err != nil {
		return types.WebhookRecord{}, logging.LogAndReturn(scopedCtx, "webhooks.update.failed", err)
	}

	updated, err := s.crudPort.Get(scopedCtx, webhookEntity, req.WebhookID)
	if err != nil {
		return types.WebhookRecord{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.update.reload_failed", "webhooks.service.UpdateWebhook", "get_updated", err)
	}
	if updated == nil {
		return types.WebhookRecord{}, apperr.NotFound("webhook", req.WebhookID)
	}

	var rec types.WebhookRecord
	rec, err = webhookRecordFromMap(updated)
	if err != nil {
		return types.WebhookRecord{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.update.map_failed", "webhooks.service.UpdateWebhook", "map", err)
	}

	logging.LogAuditTrail(ctx, "webhook.updated", webhookEntity, req.WebhookID, "update")
	return maskWebhookRecordForAPI(rec, req.Secret != ""), nil
}

// DeleteWebhook removes a webhook registration.
func (s *DefaultWebhookService) DeleteWebhook(
	ctx context.Context,
	req types.DeleteWebhookRequest,
) (types.WebhookActionResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultWebhookService.DeleteWebhook")
	defer span.End()
	if req.WebhookID == "" {
		return types.WebhookActionResponse{}, apperr.Validation("webhook_id is required")
	}
	hook, err := s.crudPort.Get(ctx, webhookEntity, req.WebhookID)
	if err != nil {
		return types.WebhookActionResponse{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.delete.get_failed", "webhooks.service.DeleteWebhook", "get", err)
	}
	if hook == nil {
		return types.WebhookActionResponse{}, apperr.NotFound("webhook", req.WebhookID)
	}

	if _, err := tenant.ResolveScope(ctx, crud.Stringify(hook["tenant_id"]), crud.Stringify(hook["company_id"])); err != nil {
		return types.WebhookActionResponse{}, err
	}

	if err := s.Delete(withWebhookDomainWrite(ctx), req.WebhookID); err != nil {
		return types.WebhookActionResponse{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.delete.failed", "webhooks.service.DeleteWebhook", "delete", err)
	}
	logging.LogAuditTrail(ctx, "webhook.deleted", webhookEntity, req.WebhookID, "delete")
	return types.WebhookActionResponse{Success: true, ID: req.WebhookID}, nil
}

// GetWebhookLogs returns delivery logs for a specific webhook.
func (s *DefaultWebhookService) GetWebhookLogs(
	ctx context.Context,
	req types.GetWebhookLogsRequest,
) (types.WebhookLogsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultWebhookService.GetWebhookLogs")
	defer span.End()
	if req.WebhookID == "" {
		return types.WebhookLogsResponse{}, apperr.Validation("webhook_id is required")
	}
	hook, err := s.crudPort.Get(ctx, webhookEntity, req.WebhookID)
	if err != nil {
		return types.WebhookLogsResponse{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.logs.get_failed", "webhooks.service.GetWebhookLogs", "get", err)
	}
	if hook == nil {
		return types.WebhookLogsResponse{}, apperr.NotFound("webhook", req.WebhookID)
	}
	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(hook["tenant_id"]), crud.Stringify(hook["company_id"]))
	if err != nil {
		return types.WebhookLogsResponse{}, err
	}

	filters := map[string]any{"webhook_id": req.WebhookID, "tenant_id": resolved.TenantID}
	if resolved.CompanyID != "" {
		filters["company_id"] = resolved.CompanyID
	}
	if req.LogID != "" {
		filters["id"] = req.LogID
	}
	query := strings.TrimSpace(req.Query)
	// A test send is its own outcome: it is neither a delivery nor a failure
	// that is retried.
	switch req.Outcome {
	case "":
		switch strings.ToLower(query) {
		case "success", "delivered":
			filters["success"], filters["is_test"], query = true, false, ""
		case "failed":
			filters["success"], filters["is_test"], query = false, false, ""
		case "test":
			filters["is_test"], query = true, ""
		}
	case "delivered":
		filters["success"] = true
		filters["is_test"] = false
	case "failed":
		filters["success"] = false
		filters["dead_letter"] = false
		filters["is_test"] = false
	case "dead_letter":
		filters["dead_letter"] = true
	case "test":
		filters["is_test"] = true
	default:
		return types.WebhookLogsResponse{}, apperr.Validation("unsupported delivery outcome")
	}

	sort := req.Sort
	switch sort {
	case "", "-created_at":
		sort = "-created_at"
	case "created_at", "-event", "event":
	case "status":
		sort = "dead_letter,-success,-created_at"
	case "-status":
		sort = "-dead_letter,success,-created_at"
	default:
		return types.WebhookLogsResponse{}, apperr.Validation("unsupported delivery sort")
	}

	res := pagination.ResolveWithMax(req.Page, req.Size, 500)
	page, err := s.logs.QueryPage(tenant.WithScope(ctx, resolved.Scope), plugincaps.QueryPageParams{
		Filters: filters, Query: query, SearchFields: []string{"event", "status_code", "error_message"},
		Sort: sort, Limit: res.Size, Offset: res.Offset, IncludeTotal: true,
	})
	if err != nil {
		return types.WebhookLogsResponse{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.logs.list_failed", "webhooks.service.GetWebhookLogs", "list", err)
	}
	items := page.Items

	logs := make([]types.WebhookLogRecord, 0, len(items))
	for _, it := range items {
		if req.Summary {
			it = maps.Clone(it)
			delete(it, "payload_snapshot")
		}
		b, err := json.Marshal(it)
		if err != nil {
			return types.WebhookLogsResponse{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.logs.marshal_failed", "webhooks.service.GetWebhookLogs", "marshal", err)
		}
		var l types.WebhookLogRecord
		if err := json.Unmarshal(b, &l); err != nil {
			return types.WebhookLogsResponse{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.logs.unmarshal_failed", "webhooks.service.GetWebhookLogs", "unmarshal", err)
		}
		logs = append(logs, l)
	}

	return types.WebhookLogsResponse{
		Items: logs,
		Total: pageTotal(page),
		Page:  int(res.Page),
		Size:  int(res.Size),
	}, nil
}
