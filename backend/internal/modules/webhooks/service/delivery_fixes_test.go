package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type endlessReader struct{ read int }

func (e *endlessReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	e.read += len(p)
	return len(p), nil
}

func TestDoHTTPDelivery_KeepsOriginalHostAndBoundsBody(t *testing.T) {
	var gotURL string
	body := &endlessReader{}
	svc := &DefaultWebhookService{
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			gotURL = req.URL.String()
			return &http.Response{StatusCode: 204, Body: io.NopCloser(body), Header: http.Header{}}, nil
		})},
	}
	code, err := svc.doHTTPDelivery(context.Background(), "delivery-1", "https://8.8.8.8:8443/hook?x=1", "s", "evt", []byte("{}"))
	if err != nil || code != 204 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if gotURL != "https://8.8.8.8:8443/hook?x=1" {
		t.Fatalf("request URL rewritten: %q", gotURL)
	}
	if body.read > maxResponseDrainBytes+32*1024 {
		t.Fatalf("drained %d bytes, want <= ~%d", body.read, maxResponseDrainBytes)
	}
}

func TestRetryBudgetHelpers(t *testing.T) {
	cases := map[int]int{0: maxRetries, -1: maxRetries, 1: 1, 3: 3, maxRetries: maxRetries, 9: maxRetries}
	for in, want := range cases {
		if got := clampRetryBudget(in); got != want {
			t.Errorf("clampRetryBudget(%d)=%d want %d", in, got, want)
		}
	}
	if retryDelay(-1) != retryDelays[0] || retryDelay(99) != retryDelays[len(retryDelays)-1] {
		t.Fatal("retryDelay must clamp its index")
	}
	if retryDelay(1) != 5*time.Second {
		t.Fatalf("retryDelay(1)=%v", retryDelay(1))
	}
}

func TestProcessDelivery_UsesPerRowRetryBudget(t *testing.T) {
	repo := &stubWebhookRepo{getItem: activeHook()}
	svc := &DefaultWebhookService{
		crudPort: repo,
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 500, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		})},
		crypto:   testCrypto,
		breakers: newBreakerRegistry(),
	}
	svc.processDelivery(context.Background(), map[string]any{
		"id": "q1", "webhook_id": "wh", "tenant_id": "t1", "event": "e",
		"url": "https://8.8.8.8/h", "secret": testEncryptedSecret,
		"payload": map[string]any{"a": 1}, "attempts": 1, "max_retries": 1,
	})
	if repo.lastCreateEntity != webhookLogEntity {
		t.Fatalf("expected delivery log, got %q", repo.lastCreateEntity)
	}
	if dl, _ := repo.lastCreated["dead_letter"].(bool); !dl {
		t.Fatalf("attempt 2 with max_retries=1 must dead-letter; log=%v", repo.lastCreated)
	}
}

func TestProcessDeliveryKeepsNullPayloadRetryable(t *testing.T) {
	repo := &stubWebhookRepo{getItem: activeHook()}
	svc := &DefaultWebhookService{
		crudPort: repo,
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			body, err := io.ReadAll(req.Body)
			if err != nil || string(body) != "{}" {
				t.Errorf("null payload sent as %q, err=%v", body, err)
			}
			return &http.Response{StatusCode: 500, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		})},
		crypto:   testCrypto,
		breakers: newBreakerRegistry(),
	}
	svc.processDelivery(context.Background(), map[string]any{
		"id": "q-empty", "webhook_id": "wh", "tenant_id": "t1", "event": "e",
		"url": "https://8.8.8.8/h", "secret": testEncryptedSecret,
		"payload": nil, "attempts": 1, "max_retries": 1,
	})
	if snapshot, ok := repo.lastCreated["payload_snapshot"].(map[string]any); !ok || snapshot == nil || len(snapshot) != 0 {
		t.Fatalf("null payload cannot be retried: log=%v", repo.lastCreated)
	}
}

func TestProcessDeliveryKeepsFinalFailureWhenDeadLetterWriteFails(t *testing.T) {
	for _, tt := range []struct {
		name   string
		secret string
	}{
		{name: "receiver failure", secret: testEncryptedSecret},
		{name: "secret decrypt failure", secret: "invalid-secret"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &stubWebhookRepo{getItem: activeHook(), createErrByEntity: map[string]error{webhookLogEntity: errors.New("log store down")}}
			svc := &DefaultWebhookService{
				crudPort: repo,
				client: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: 500, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
				})},
				crypto: testCrypto, breakers: newBreakerRegistry(),
			}
			svc.processDelivery(context.Background(), map[string]any{
				"id": "q1", "webhook_id": "wh", "tenant_id": "t1", "event": "e",
				"url": "https://8.8.8.8/h", "secret": tt.secret,
				"payload": map[string]any{"a": 1}, "attempts": 1, "max_retries": 1,
			})
			if repo.lastCreateEntity != webhookLogEntity || repo.deleteCalls != 0 {
				t.Fatalf("lost failed delivery: log entity=%q, queue deletes=%d", repo.lastCreateEntity, repo.deleteCalls)
			}
		})
	}
}

func TestSafeHTTPClient_DoesNotFollowRedirects(t *testing.T) {
	c := SafeHTTPClient(time.Second)
	if c.CheckRedirect == nil {
		t.Fatal("redirects must not be followed")
	}
	req, _ := http.NewRequest(http.MethodPost, "https://example.com/next", nil)
	if err := c.CheckRedirect(req, []*http.Request{req}); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("CheckRedirect = %v, want ErrUseLastResponse", err)
	}
}

// scopedWebhookRepo refuses a read or write without the tenant and company in
// scope, as the entity repository does for the webhook entities.
type scopedWebhookRepo struct{ *stubWebhookRepo }

func requireDeliveryScope(ctx context.Context) error {
	if scope := tenant.FromContext(ctx); scope.TenantID != "t1" || scope.CompanyID != "c1" {
		return apperr.BadRequest("tenant and company scope are required")
	}
	return nil
}

func (r scopedWebhookRepo) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if err := requireDeliveryScope(ctx); err != nil {
		return nil, err
	}
	return r.stubWebhookRepo.Get(ctx, entity, id)
}

func (r scopedWebhookRepo) Create(ctx context.Context, entity string, data map[string]any) (map[string]any, error) {
	if err := requireDeliveryScope(ctx); err != nil {
		return nil, err
	}
	return r.stubWebhookRepo.Create(ctx, entity, data)
}

func (r scopedWebhookRepo) Update(ctx context.Context, entity, id string, data map[string]any) (map[string]any, error) {
	if err := requireDeliveryScope(ctx); err != nil {
		return nil, err
	}
	return r.stubWebhookRepo.Update(ctx, entity, id, data)
}

func (r scopedWebhookRepo) Delete(ctx context.Context, entity, id string) (bool, error) {
	if err := requireDeliveryScope(ctx); err != nil {
		return false, err
	}
	return r.stubWebhookRepo.Delete(ctx, entity, id)
}

func respondWith(status int, calls *int) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		*calls++
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	})}
}

// The worker has no request scope of its own: each delivery must be logged
// and dequeued inside the queued row's tenant and company.
func TestProcessDelivery_RunsInTheDeliveryTenantAndCompany(t *testing.T) {
	for _, tt := range []struct {
		name                 string
		status               int
		wantDelete, wantSave int
	}{
		{name: "delivered", status: 200, wantDelete: 1},
		{name: "failed, retried later", status: 500, wantSave: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &stubWebhookRepo{getItem: activeHook()}
			var calls int
			svc := &DefaultWebhookService{
				crudPort: scopedWebhookRepo{repo}, client: respondWith(tt.status, &calls),
				crypto: testCrypto, breakers: newBreakerRegistry(),
			}
			svc.processDelivery(ensureSystemScope(context.Background()), map[string]any{
				"id": "q1", "webhook_id": "wh-1", "tenant_id": "t1", "company_id": "c1", "event": "e",
				"url": "https://8.8.8.8/h", "secret": testEncryptedSecret,
				"payload": map[string]any{"a": 1}, "attempts": 0, "max_retries": 4,
			})
			if calls != 1 || repo.lastCreateEntity != webhookLogEntity || repo.lastCreated["company_id"] != "c1" {
				t.Fatalf("HTTP calls=%d, log entity=%q log=%v", calls, repo.lastCreateEntity, repo.lastCreated)
			}
			if repo.deleteCalls != tt.wantDelete || repo.updateCalls != tt.wantSave {
				t.Fatalf("queue deletes=%d updates=%d, want %d and %d", repo.deleteCalls, repo.updateCalls, tt.wantDelete, tt.wantSave)
			}
		})
	}
}

// A webhook disabled or deleted after its event was queued is not called
// again: the queued delivery is dropped.
func TestProcessDelivery_DropsDeliveryOfInactiveWebhook(t *testing.T) {
	for name, hook := range map[string]map[string]any{
		"disabled": {"id": "wh-1", "status": webhookStatusDisabled},
		"deleted":  nil,
	} {
		t.Run(name, func(t *testing.T) {
			repo := &stubWebhookRepo{getItem: hook}
			var calls int
			svc := &DefaultWebhookService{
				crudPort: repo, client: respondWith(200, &calls),
				crypto: testCrypto, breakers: newBreakerRegistry(),
			}
			svc.processDelivery(context.Background(), map[string]any{
				"id": "q1", "webhook_id": "wh-1", "tenant_id": "t1", "company_id": "c1", "event": "e",
				"url": "https://8.8.8.8/h", "secret": testEncryptedSecret,
				"payload": map[string]any{"a": 1}, "attempts": 0,
			})
			if calls != 0 || repo.createCalls != 0 || repo.deleteCalls != 1 {
				t.Fatalf("HTTP calls=%d logs=%d queue deletes=%d, want the delivery dropped unsent", calls, repo.createCalls, repo.deleteCalls)
			}
		})
	}
}

func TestRetryDeadLetter_RefusesDisabledWebhook(t *testing.T) {
	repo := &stubWebhookRepo{getByEntity: map[string]map[string]map[string]any{
		webhookLogEntity: {"log-1": {
			"id": "log-1", "webhook_id": "wh-1", "tenant_id": "t1", "dead_letter": true,
			"event": "sale.created", "payload_snapshot": map[string]any{},
		}},
		webhookEntity: {"wh-1": {
			"id": "wh-1", "tenant_id": "t1", "company_id": "c1", "url": "https://8.8.4.4/current",
			"secret": testEncryptedSecret, "status": webhookStatusDisabled,
		}},
	}}
	var calls int
	svc := &DefaultWebhookService{crudPort: repo, client: respondWith(200, &calls), crypto: testCrypto}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := svc.RetryDeadLetter(ctx, types.RetryDeadLetterRequest{LogID: "log-1"}); !apperr.IsBadRequest(err) || calls != 0 {
		t.Fatalf("err=%v HTTP calls=%d, want a refusal without a delivery", err, calls)
	}
}

// A status change does not re-check the stored URL: a webhook whose address
// is no longer acceptable (or no longer resolves) can still be disabled.
func TestUpdateWebhook_ChecksOnlyTheFieldsItChanges(t *testing.T) {
	repo := &stubWebhookRepo{getByEntity: map[string]map[string]map[string]any{
		webhookEntity: {"wh-1": {
			"id": "wh-1", "tenant_id": "t1", "company_id": "c1", "url": "http://10.0.0.1/hook",
			"events": []any{"sale.created"}, "status": webhookStatusActive, "secret": testEncryptedSecret,
		}},
	}}
	svc := newStubbedService(repo, webhookTestDeps(repo, events.NewBus()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	rec, err := svc.UpdateWebhook(ctx, types.UpdateWebhookRequest{WebhookID: "wh-1", Status: webhookStatusDisabled})
	if err != nil || rec.Status != webhookStatusDisabled {
		t.Fatalf("disable: status=%q err=%v", rec.Status, err)
	}
	if _, has := repo.lastUpdated["url"]; has {
		t.Fatalf("a status change rewrote the URL: %v", repo.lastUpdated)
	}
	if _, err := svc.UpdateWebhook(ctx, types.UpdateWebhookRequest{WebhookID: "wh-1", URL: "http://10.0.0.2/hook"}); !apperr.IsBadRequest(err) {
		t.Fatalf("a private URL was accepted: %v", err)
	}
}
