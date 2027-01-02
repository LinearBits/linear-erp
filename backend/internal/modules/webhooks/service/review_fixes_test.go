package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type scopeCaptureWebhookRepo struct {
	*stubWebhookRepo
	capMu        sync.Mutex
	pageScopes   []tenant.Scope
	createScopes []tenant.Scope
	updateScopes []tenant.Scope
}

func (r *scopeCaptureWebhookRepo) QueryEntityPage(ctx context.Context, entity string, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	r.capMu.Lock()
	r.pageScopes = append(r.pageScopes, tenant.FromContext(ctx))
	r.capMu.Unlock()
	return r.stubWebhookRepo.QueryEntityPage(ctx, entity, params)
}

func (r *scopeCaptureWebhookRepo) Create(ctx context.Context, entity string, data map[string]any) (map[string]any, error) {
	r.capMu.Lock()
	r.createScopes = append(r.createScopes, tenant.FromContext(ctx))
	r.capMu.Unlock()
	return r.stubWebhookRepo.Create(ctx, entity, data)
}

func (r *scopeCaptureWebhookRepo) Update(ctx context.Context, entity, id string, data map[string]any) (map[string]any, error) {
	r.capMu.Lock()
	r.updateScopes = append(r.updateScopes, tenant.FromContext(ctx))
	r.capMu.Unlock()
	return r.stubWebhookRepo.Update(ctx, entity, id, data)
}

func TestWebhookCrossTenantCallsBindResolvedScopeForSecretsAndPersistence(t *testing.T) {
	var deliveredSig string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deliveredSig = r.Header.Get("X-Webhook-Signature")
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	targetURL, _ := url.Parse(srv.URL)

	base := &stubWebhookRepo{
		getByEntity: map[string]map[string]map[string]any{
			webhookEntity:    {},
			webhookLogEntity: {},
		},
		listByEntity: map[string][]map[string]any{
			webhookLogEntity: {
				{"id": "log-1", "webhook_id": "wh-1", "tenant_id": "t-target", "company_id": "c-target", "dead_letter": true},
			},
		},
		listTotalByEntity: map[string]int64{webhookLogEntity: 1},
	}
	repo := &scopeCaptureWebhookRepo{stubWebhookRepo: base}
	svc := NewService(webhookTestDeps(repo, events.NewBus())).(*DefaultWebhookService)
	svc.client = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			cloned := *req
			u := *req.URL
			u.Scheme = targetURL.Scheme
			u.Host = targetURL.Host
			cloned.URL = &u
			return http.DefaultTransport.RoundTrip(&cloned)
		}),
	}

	platformCtx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "platform-1", Role: "platform_admin",
	})

	created, err := svc.RegisterWebhook(platformCtx, types.RegisterWebhookRequest{
		TenantID:  "t-target",
		CompanyID: "c-target",
		Name:      "Orders hook",
		URL:       "https://8.8.8.8/hook",
		Events:    []string{"sale.created"},
		Secret:    "top-secret-value",
	})
	if err != nil {
		t.Fatalf("RegisterWebhook: %v", err)
	}
	if len(repo.createScopes) != 1 || repo.createScopes[0].TenantID != "t-target" || repo.createScopes[0].CompanyID != "c-target" {
		t.Fatalf("RegisterWebhook createScopes = %+v, want t-target/c-target", repo.createScopes)
	}
	storedSecret, _ := base.lastCreated["secret"].(string)
	if storedSecret == "" || storedSecret == "top-secret-value" {
		t.Fatalf("expected encrypted secret stored, got %q", storedSecret)
	}

	base.getByEntity[webhookEntity][created.ID] = map[string]any{
		"id":         created.ID,
		"tenant_id":  "t-target",
		"company_id": "c-target",
		"name":       "Orders hook",
		"url":        "https://8.8.8.8/hook",
		"secret":     storedSecret,
		"events":     []string{"sale.created"},
		"status":     webhookStatusActive,
	}
	base.getByEntity[webhookLogEntity]["log-1"] = map[string]any{
		"id":               "log-1",
		"webhook_id":       created.ID,
		"tenant_id":        "t-target",
		"company_id":       "c-target",
		"dead_letter":      true,
		"event":            "sale.created",
		"payload_snapshot": map[string]any{"entity_id": "s-1"},
	}

	if _, err := svc.UpdateWebhook(platformCtx, types.UpdateWebhookRequest{
		WebhookID: created.ID,
		URL:       "https://8.8.8.8/hook-v2",
	}); err != nil {
		t.Fatalf("UpdateWebhook: %v", err)
	}
	if len(repo.updateScopes) == 0 || repo.updateScopes[0].TenantID != "t-target" || repo.updateScopes[0].CompanyID != "c-target" {
		t.Fatalf("UpdateWebhook scopes = %+v, want t-target/c-target", repo.updateScopes)
	}

	if _, err := svc.ListDeadLetterLogs(platformCtx, types.ListDeadLetterLogsRequest{
		TenantID: "t-target", CompanyID: "c-target", Size: 10,
	}); err != nil {
		t.Fatalf("ListDeadLetterLogs: %v", err)
	}
	if len(repo.pageScopes) != 1 || repo.pageScopes[0].TenantID != "t-target" || repo.pageScopes[0].CompanyID != "c-target" {
		t.Fatalf("ListDeadLetterLogs pageScopes = %+v, want t-target/c-target", repo.pageScopes)
	}

	base.getByEntity[webhookEntity][created.ID]["url"] = "https://8.8.8.8/hook"
	res, err := svc.RetryDeadLetter(platformCtx, types.RetryDeadLetterRequest{LogID: "log-1"})
	if err != nil || !res.Success {
		t.Fatalf("RetryDeadLetter = %+v, err=%v (expected decrypted AAD + delivery)", res, err)
	}
	if !strings.HasPrefix(deliveredSig, "sha256=") {
		t.Fatalf("expected signed retry delivery, got %q", deliveredSig)
	}
	lastUpdateScope := repo.updateScopes[len(repo.updateScopes)-1]
	if lastUpdateScope.TenantID != "t-target" || lastUpdateScope.CompanyID != "c-target" {
		t.Fatalf("RetryDeadLetter settle update scope = %+v, want t-target/c-target", lastUpdateScope)
	}
	if len(repo.createScopes) < 2 || repo.createScopes[len(repo.createScopes)-1].TenantID != "t-target" {
		t.Fatalf("RetryDeadLetter delivery log scope = %+v, want t-target", repo.createScopes)
	}
}
