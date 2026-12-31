package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// roundTripFunc adapts a function to http.RoundTripper for test HTTP clients.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

var (
	testCrypto          = newSecretCrypto(testAppKey)
	testEncryptedSecret = mustEncrypt(testCrypto, "plain")
)

func mustEncrypt(c *secretCrypto, plain string) string {
	enc, _ := c.encrypt(plain)
	return enc
}

// activeHook is the stored webhook the worker finds for a queued delivery.
func activeHook() map[string]any {
	return map[string]any{"id": "wh-1", "tenant_id": "t1", "company_id": "c1", "status": webhookStatusActive}
}

// testDeliveryService delivers to srv; unless the test stores webhooks of its
// own, every queued delivery belongs to an active one.
func testDeliveryService(repo *stubWebhookRepo, srv *httptest.Server) *DefaultWebhookService {
	if repo.getItem == nil && repo.getByEntity == nil {
		repo.getItem = activeHook()
	}
	return &DefaultWebhookService{
		crudPort: repo,
		repo:     repo,
		client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.HasPrefix(srv.URL, "https") {
					req.URL.Scheme = "https"
				} else {
					req.URL.Scheme = "http"
				}
				rest := strings.TrimPrefix(strings.TrimPrefix(srv.URL, "https://"), "http://")
				req.URL.Host = rest
				return http.DefaultTransport.RoundTrip(req)
			}),
		},
		workerStop: make(chan struct{}),
		crypto:     newSecretCrypto(testAppKey),
		breakers:   newBreakerRegistry(),
	}
}

func TestRegisterWebhook_Success(t *testing.T) {
	repo := &stubWebhookRepo{}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	rec, err := svc.RegisterWebhook(ctx, types.RegisterWebhookRequest{
		TenantID:  "t1",
		CompanyID: "c1",
		URL:       "https://8.8.8.8/hook",
		Events:    []string{"sale.created"},
		Secret:    "hook-secret-0123456789",
	})
	if err != nil {
		t.Fatalf("RegisterWebhook: %v", err)
	}
	if rec.ID == "" || rec.URL != "https://8.8.8.8/hook" {
		t.Fatalf("record=%#v", rec)
	}
	if rec.Secret != maskedWebhookSecret {
		t.Fatalf("secret should be masked, got %q", rec.Secret)
	}
	if repo.createCalls != 1 {
		t.Fatalf("create calls=%d", repo.createCalls)
	}
}

func TestUpdateWebhook_Success(t *testing.T) {
	repo := &stubWebhookRepo{
		getByEntity: map[string]map[string]map[string]any{
			webhookEntity: {
				"wh-1": {
					"id": "wh-1", "tenant_id": "t1", "company_id": "c1",
					"url": "https://8.8.8.8/hook", "events": []any{"sale.created"},
					"status": "active", "secret": testEncryptedSecret, "created_at": time.Now().UTC(),
				},
			},
		},
	}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	rec, err := svc.UpdateWebhook(ctx, types.UpdateWebhookRequest{
		WebhookID: "wh-1",
		URL:       "https://8.8.8.8/hook-v2",
		Status:    "disabled",
	})
	if err != nil {
		t.Fatalf("UpdateWebhook: %v", err)
	}
	if rec.Status != "disabled" {
		t.Fatalf("status=%q", rec.Status)
	}
	if repo.updateCalls != 1 {
		t.Fatalf("update calls=%d", repo.updateCalls)
	}
}

func TestUpdateWebhook_ValidationErrors(t *testing.T) {
	svc := NewService(webhookTestDeps(&stubWebhookRepo{}, events.NewBus()))
	ctx := context.Background()

	_, err := svc.UpdateWebhook(ctx, types.UpdateWebhookRequest{})
	if err == nil || apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("expected validation for empty id: %v", err)
	}

	repo := &stubWebhookRepo{getByEntity: map[string]map[string]map[string]any{
		webhookEntity: {"wh-1": {"id": "wh-1", "tenant_id": "t1", "events": []any{"*"}}},
	}}
	svc = newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	_, err = svc.UpdateWebhook(ctx, types.UpdateWebhookRequest{WebhookID: "wh-1"})
	if err == nil || apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("expected no-fields validation: %v", err)
	}
}

func TestDeleteWebhook_Success(t *testing.T) {
	repo := &stubWebhookRepo{
		getByEntity: map[string]map[string]map[string]any{
			webhookEntity: {
				"wh-1": {"id": "wh-1", "tenant_id": "t1", "company_id": "c1", "events": []any{"*"}},
			},
		},
	}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	res, err := svc.DeleteWebhook(ctx, types.DeleteWebhookRequest{WebhookID: "wh-1"})
	if err != nil {
		t.Fatalf("DeleteWebhook: %v", err)
	}
	if !res.Success || res.ID != "wh-1" {
		t.Fatalf("response=%#v", res)
	}
}

func TestGetWebhookLogs_Success(t *testing.T) {
	now := time.Now().UTC()
	repo := &stubWebhookRepo{
		getByEntity: map[string]map[string]map[string]any{
			webhookEntity: {
				"wh-1": {"id": "wh-1", "tenant_id": "t1", "company_id": "c1", "events": []any{"*"}},
			},
		},
		listByEntity: map[string][]map[string]any{
			webhookLogEntity: {{
				"id": "log-1", "webhook_id": "wh-1", "tenant_id": "t1",
				"event": "sale.created", "url": "https://8.8.8.8/hook",
				"status_code": 200, "success": true, "attempt": 1,
				"created_at": now,
			}},
		},
		listTotalByEntity: map[string]int64{webhookLogEntity: 1},
	}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	res, err := svc.GetWebhookLogs(ctx, types.GetWebhookLogsRequest{WebhookID: "wh-1"})
	if err != nil {
		t.Fatalf("GetWebhookLogs: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].WebhookID != "wh-1" || res.Total != 1 {
		t.Fatalf("logs=%#v total=%d, want one log and a total of 1", res.Items, res.Total)
	}
	// The page shows the recent deliveries: newest first, not by random id.
	if repo.lastPageSort != "-created_at" {
		t.Fatalf("delivery logs sorted by %q, want -created_at", repo.lastPageSort)
	}
}

func TestDoHTTPDelivery_Success(t *testing.T) {
	var gotSig atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Webhook-Event") != "sale.created" {
			t.Errorf("event header=%q", r.Header.Get("X-Webhook-Event"))
		}
		if r.Header.Get("X-Webhook-Delivery") != "delivery-1" {
			t.Errorf("delivery header=%q", r.Header.Get("X-Webhook-Delivery"))
		}
		if !strings.HasPrefix(r.Header.Get("X-Webhook-Signature"), "sha256=") {
			t.Error("missing signature header")
		}
		body, _ := io.ReadAll(r.Body)
		if len(body) == 0 {
			t.Error("empty body")
		}
		gotSig.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	svc := testDeliveryService(&stubWebhookRepo{}, srv)
	for range 2 {
		code, err := svc.doHTTPDelivery(context.Background(), "delivery-1", "https://8.8.8.8/hook", "secret", "sale.created", []byte(`{"ok":true}`))
		if err != nil || code != http.StatusOK {
			t.Fatalf("status=%d err=%v", code, err)
		}
	}
	if !gotSig.Load() {
		t.Fatal("server was not hit")
	}
}

func TestDoHTTPDelivery_RejectsPrivateURL(t *testing.T) {
	svc := testDeliveryService(&stubWebhookRepo{}, httptest.NewServer(http.NotFoundHandler()))
	_, err := svc.doHTTPDelivery(context.Background(), "delivery-1", "http://127.0.0.1/hook", "s", "evt", []byte("{}"))
	if err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("expected rejection, got %v", err)
	}
}

func TestDeliverWebhook_EnqueuesMatchingHook(t *testing.T) {
	repo := &stubWebhookRepo{
		listByEntity: map[string][]map[string]any{
			webhookEntity: {{
				"id": "wh-1", "url": "https://8.8.8.8/hook", "secret": testEncryptedSecret,
				"events": []any{"sale.created"}, "status": "active",
			}},
		},
	}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	if err := svc.DeliverWebhook(context.Background(), "t1", "sale.created", map[string]any{
		"company_id": "c1",
	}); err != nil {
		t.Fatal(err)
	}
	if repo.lastCreateEntity != webhookQueueEntity {
		t.Fatalf("create entity=%q want %q", repo.lastCreateEntity, webhookQueueEntity)
	}
	if repo.queueCreateCalls != 1 {
		t.Fatalf("queue creates=%d", repo.queueCreateCalls)
	}
}

func TestDeliverWebhook_SkipsEmptyTenant(t *testing.T) {
	repo := &stubWebhookRepo{}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	if err := svc.DeliverWebhook(context.Background(), "", "sale.created", nil); err != nil {
		t.Fatal(err)
	}
	if repo.lastListEntity != "" {
		t.Fatal("expected no list for empty tenant")
	}
}

func TestSubscribeToEventBus_EnqueuesBeforeReturning(t *testing.T) {
	repo := &stubWebhookRepo{
		listByEntity: map[string][]map[string]any{
			webhookEntity: {{
				"id": "wh-1", "url": "https://8.8.8.8/hook", "secret": testEncryptedSecret,
				"events": []any{"*"}, "status": "active",
			}},
		},
	}
	bus := events.NewBus()
	deps := webhookTestDeps(repo, bus)
	deps.PluginEnabled = func(_ context.Context, _, _ string) (bool, error) { return true, nil }
	svc := newStubbedService(repo, deps)
	svc.SubscribeToEventBus()

	ok, _ := bus.PublishSkipping(context.Background(), events.Event{
		Type: events.SaleCreated, TenantID: "t1", CompanyID: "c1",
		Payload: map[string]any{"id": "s1"},
	}, nil)
	if !ok || repo.QueueCreateCalls() != 1 {
		t.Fatalf("ok=%v queue creates=%d: the delivery row must be queued before the subscriber returns", ok, repo.QueueCreateCalls())
	}
}

func TestSubscribeToEventBus_ListFailureIsRetried(t *testing.T) {
	repo := &stubWebhookRepo{listErr: errors.New("db down")}
	bus := events.NewBus()
	deps := webhookTestDeps(repo, bus)
	deps.PluginEnabled = func(_ context.Context, _, _ string) (bool, error) { return true, nil }
	svc := newStubbedService(repo, deps)
	svc.SubscribeToEventBus()

	ok, succeeded := bus.PublishSkipping(context.Background(), events.Event{
		Type: events.SaleCreated, TenantID: "t1", CompanyID: "c1",
	}, nil)
	if ok || len(succeeded) != 0 {
		t.Fatalf("ok=%v succeeded=%v: a failed listing must fail the subscriber so the outbox retries it", ok, succeeded)
	}
}

func TestSubscribeToEventBus_SkipsTenantlessEvent(t *testing.T) {
	repo := &stubWebhookRepo{}
	bus := events.NewBus()
	deps := webhookTestDeps(repo, bus)
	var pluginChecks atomic.Int32
	deps.PluginEnabled = func(_ context.Context, _, _ string) (bool, error) {
		pluginChecks.Add(1)
		return true, nil
	}
	svc := newStubbedService(repo, deps)
	svc.SubscribeToEventBus()

	bus.Publish(context.Background(), events.Event{
		Type:     events.AuthLoginSucceeded,
		TenantID: " ",
	})

	if pluginChecks.Load() != 0 {
		t.Fatalf("tenantless event must not check tenant plugin enablement, got %d checks", pluginChecks.Load())
	}
	if repo.lastListEntity != "" {
		t.Fatalf("tenantless event must not list webhooks, got entity %q", repo.lastListEntity)
	}
}

// A delivery log carries its webhook's company, so a company's dead letters
// are listed for it.
func TestLogDelivery_PersistsLogWithCompany(t *testing.T) {
	repo := &stubWebhookRepo{}
	svc := testDeliveryService(repo, httptest.NewServer(nil))
	if err := svc.logDelivery(context.Background(), deliveryAttempt{
		WebhookID: "wh-1", TenantID: "t1", CompanyID: "c1", Event: "evt", URL: "https://8.8.8.8/h",
		StatusCode: 500, Attempt: 4, DeadLetter: true, Payload: map[string]any{"k": "v"},
	}); err != nil {
		t.Fatal(err)
	}
	if repo.lastCreateEntity != webhookLogEntity {
		t.Fatalf("create entity=%q", repo.lastCreateEntity)
	}
	if repo.lastCreated["company_id"] != "c1" || repo.lastCreated["dead_letter"] != true {
		t.Fatalf("log = %#v", repo.lastCreated)
	}
	if err := svc.logDelivery(context.Background(), deliveryAttempt{
		WebhookID: "wh-1", TenantID: "t1", CompanyID: "c1", Event: "evt", URL: "https://8.8.8.8/h",
		StatusCode: 500, Attempt: 4, DeadLetter: true, Payload: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}
	if snapshot, ok := repo.lastCreated["payload_snapshot"].(map[string]any); !ok || snapshot == nil || len(snapshot) != 0 {
		t.Fatalf("empty payload was lost from dead-letter log: %#v", repo.lastCreated)
	}
}

func TestProcessQueue_ProcessesPendingItem(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	repo := &stubWebhookRepo{
		listByEntity: map[string][]map[string]any{
			webhookQueueEntity: {{
				"id": "q-1", "webhook_id": "wh-1", "tenant_id": "t1",
				"event": "sale.created", "url": "https://8.8.8.8/hook",
				"secret": testEncryptedSecret, "payload": map[string]any{"company_id": "c1"},
				"status": "pending", "attempts": float64(0),
				"next_retry_at": time.Now().Add(-time.Minute),
			}},
		},
	}
	svc := testDeliveryService(repo, srv)
	if got := svc.processQueue(context.Background()); got != 1 {
		t.Fatalf("processed=%d want 1", got)
	}
	if repo.deleteCalls != 1 {
		t.Fatalf("delete calls=%d want queue row removed", repo.deleteCalls)
	}
}

func TestProcessQueue_ClaimsEachDeliveryWhenReadyToRun(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()

	queueItem := func(id string) map[string]any {
		return map[string]any{
			"id": id, "webhook_id": "wh-1", "tenant_id": "t1",
			"event": "sale.created", "url": "https://8.8.8.8/hook",
			"secret": testEncryptedSecret, "payload": map[string]any{},
			"status": "pending", "attempts": float64(0),
		}
	}
	repo := &stubWebhookRepo{listByEntity: map[string][]map[string]any{
		webhookQueueEntity: {queueItem("q-1"), queueItem("q-2")},
	}}
	svc := testDeliveryService(repo, srv)
	svc.workers = 1 // one worker: a row is claimed only when that worker is free
	done := make(chan int, 1)
	go func() { done <- svc.processQueue(context.Background()) }()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("first delivery did not start")
	}
	repo.mu.Lock()
	remaining := len(repo.listByEntity[webhookQueueEntity])
	repo.mu.Unlock()
	if remaining != 1 {
		t.Fatalf("claimed %d deliveries before the second was ready to run", 2-remaining)
	}
	close(release)
	select {
	case processed := <-done:
		if processed != 2 || calls.Load() != 2 {
			t.Fatalf("processed=%d HTTP calls=%d, want 2", processed, calls.Load())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("queue processing did not finish")
	}
}

func TestProcessDelivery_DecryptFailureRetries(t *testing.T) {
	repo := &stubWebhookRepo{}
	svc := testDeliveryService(repo, httptest.NewServer(nil))
	svc.processDelivery(context.Background(), map[string]any{
		"id": "q-1", "webhook_id": "wh-1", "tenant_id": "t1",
		"event": "evt", "url": "https://8.8.8.8/h",
		"secret":  secretCipherPrefix + "invalid!!!",
		"payload": map[string]any{}, "attempts": float64(0),
	})
	if repo.updateCalls != 1 {
		t.Fatalf("expected retry update, updates=%d", repo.updateCalls)
	}
}

// deadLetterRepo holds a delivery to company c1's webhook that failed for good.
func deadLetterRepo() *stubWebhookRepo {
	return &stubWebhookRepo{
		getByEntity: map[string]map[string]map[string]any{
			webhookLogEntity: {
				"log-1": {
					"id": "log-1", "webhook_id": "wh-1", "tenant_id": "t1",
					"dead_letter": true, "url": "https://8.8.8.8/hook",
					"event":            "sale.created",
					"payload_snapshot": map[string]any{},
				},
			},
			webhookEntity: {
				"wh-1": {
					"id": "wh-1", "tenant_id": "t1", "company_id": "c1", "url": "https://8.8.4.4/current",
					"secret": testEncryptedSecret, "events": []any{"*"}, "status": webhookStatusActive,
				},
			},
		},
	}
}

func TestRetryDeadLetter_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	repo := deadLetterRepo()
	svc := testDeliveryService(repo, srv)
	var sentTo, sentBody string
	inner := svc.client.Transport
	svc.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		sentTo = req.URL.Path
		if req.Header.Get("X-Webhook-Delivery") != "log-1" {
			t.Errorf("delivery header=%q", req.Header.Get("X-Webhook-Delivery"))
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		sentBody = string(body)
		req.Body = io.NopCloser(strings.NewReader(sentBody))
		return inner.RoundTrip(req)
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	res, err := svc.RetryDeadLetter(ctx, types.RetryDeadLetterRequest{LogID: "log-1"})
	if err != nil {
		t.Fatalf("RetryDeadLetter: %v", err)
	}
	if !res.Success {
		t.Fatalf("response=%#v", res)
	}
	if sentTo != "/current" {
		t.Fatalf("retried to %q, want the webhook's current URL", sentTo)
	}
	if sentBody != "{}" {
		t.Fatalf("retried empty payload as %q", sentBody)
	}
	if settled, ok := repo.lastUpdated["dead_letter"].(bool); !ok || settled || repo.updateCalls != 1 {
		t.Fatalf("the delivery that arrived is still a dead letter: %v", repo.lastUpdated)
	}

	// Another company of the tenant cannot retry it.
	other := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c2"})
	if _, err := svc.RetryDeadLetter(other, types.RetryDeadLetterRequest{LogID: "log-1"}); err == nil {
		t.Fatal("a dead letter of company c1 was retried from company c2")
	}
}

func TestRetryDeadLetter_RejectsConcurrentRetry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	repo := deadLetterRepo()
	svc := testDeliveryService(repo, srv)
	svc.deadLetterInFlight.Store("log-1", struct{}{})
	defer svc.deadLetterInFlight.Delete("log-1")

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := svc.RetryDeadLetter(ctx, types.RetryDeadLetterRequest{LogID: "log-1"}); !apperr.IsConflict(err) {
		t.Fatalf("expected conflict for concurrent retry, got %v", err)
	}
}

// A delivery the endpoint refuses again stays in the list, to be sent once the
// endpoint works.
func TestRetryDeadLetter_KeepsWhatIsRefusedAgain(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	repo := deadLetterRepo()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	res, err := testDeliveryService(repo, srv).RetryDeadLetter(ctx, types.RetryDeadLetterRequest{LogID: "log-1"})
	if err != nil || res.Success || repo.updateCalls != 0 {
		t.Fatalf("response = %+v (%v), updates = %d; want a failure that keeps the dead letter", res, err, repo.updateCalls)
	}
}

func TestRetryDeadLetter_Validation(t *testing.T) {
	svc := NewService(webhookTestDeps(&stubWebhookRepo{}, events.NewBus()))
	_, err := svc.RetryDeadLetter(context.Background(), types.RetryDeadLetterRequest{})
	if err == nil || apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("expected validation: %v", err)
	}
}

func TestEnsureSystemScope(t *testing.T) {
	ctx := ensureSystemScope(context.Background())
	scope := tenant.FromContext(ctx)
	if scope.Role != "platform_admin" {
		t.Fatalf("role=%q", scope.Role)
	}
}

func TestMaskWebhookRecordForAPI(t *testing.T) {
	rec := maskWebhookRecordForAPI(types.WebhookRecord{Secret: "x"}, true)
	if rec.Secret != maskedWebhookSecret {
		t.Fatalf("masked=%q", rec.Secret)
	}
	rec = maskWebhookRecordForAPI(types.WebhookRecord{Secret: "x"}, false)
	if rec.Secret != "" {
		t.Fatalf("cleared=%q", rec.Secret)
	}
}

func TestWebhookRecordFromMap_InvalidEvents(t *testing.T) {
	_, err := webhookRecordFromMap(map[string]any{
		"id": "1", "events": map[string]any{"bad": true},
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestProcessClaimedQueueItems(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	repo := &stubWebhookRepo{}
	svc := testDeliveryService(repo, srv)
	items := []map[string]any{{
		"id": "q-1", "webhook_id": "wh-1", "tenant_id": "t1",
		"event": "evt", "url": "https://8.8.8.8/h", "secret": "plain",
		"payload": map[string]any{}, "attempts": float64(0),
	}}
	if got := svc.processClaimedQueueItems(context.Background(), items); got != 1 {
		t.Fatalf("processed=%d", got)
	}
}
