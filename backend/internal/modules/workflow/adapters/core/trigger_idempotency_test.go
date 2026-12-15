package core

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// keyedTriggerSvc records the idempotency key each trigger run was started
// with and hands the configured env to the handlers.
type keyedTriggerSvc struct {
	*publicTriggerSvc
	base nodes.Env
	keys []string
}

func newKeyedTriggerSvc(workflows ...*wftypes.Workflow) *keyedTriggerSvc {
	return &keyedTriggerSvc{publicTriggerSvc: newPublicTriggerSvc(workflows...)}
}

func (s *keyedTriggerSvc) EnvForContext(context.Context) nodes.Env { return s.base }

func (s *keyedTriggerSvc) record(env nodes.Env) {
	key, _ := env.Parameters[wftypes.IdempotencyParam].(string)
	s.keys = append(s.keys, key)
}

func (s *keyedTriggerSvc) ExecuteTrigger(ctx context.Context, id string, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	s.record(env)
	return s.publicTriggerSvc.ExecuteTrigger(ctx, id, env)
}

func (s *keyedTriggerSvc) ExecuteTriggerAsync(ctx context.Context, id string, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	s.record(env)
	return s.publicTriggerSvc.ExecuteTriggerAsync(ctx, id, env)
}

// The public routes allowed the Idempotency-Key header in CORS and never read
// it, so a sender that retried a timed-out call started the workflow twice.
// The header is now the run's idempotency key on the HTTP webhook,
// on the synchronous and the asynchronous path alike, scoped to the workflow.
func TestWebhookTriggers_ReadTheIdempotencyKeyHeader(t *testing.T) {
	routes := []struct {
		name, path, trigger string
	}{
		{"http", "/trigger/t1/workflows/wf-1", wftypes.TriggerHTTPHook},
		{"http async", "/trigger/t1/workflows/wf-1?async=1", wftypes.TriggerHTTPHook},
	}
	for _, route := range routes {
		t.Run(route.name, func(t *testing.T) {
			svc := newKeyedTriggerSvc(enabledWorkflow("wf-1", route.trigger))
			svc.base = nodes.Env{Parameters: map[string]any{"region": "eu"}}
			router := publicTriggerRouter(newTriggerHTTPTest(t, svc))

			req := signedTriggerRequest(http.MethodPost, route.path, `{"order":1001}`)
			req.Header.Set("Idempotency-Key", " order-1001 ")
			if rec := serve(router, req); rec.Code >= http.StatusBadRequest {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if rec := serve(router, signedTriggerRequest(http.MethodPost, route.path, `{"order":1002}`)); rec.Code >= http.StatusBadRequest {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}

			// The second call named no key: its own signature is its key.
			if len(svc.keys) != 2 || svc.keys[0] != "webhook:wf-1:key:order-1001" || !strings.HasPrefix(svc.keys[1], "webhook:wf-1:sig:") {
				t.Fatalf("keys = %q, want the caller's key, then the signature of the second call", svc.keys)
			}
			if _, leaked := svc.base.Parameters[wftypes.IdempotencyParam]; leaked {
				t.Fatal("the key was written into the shared env parameters")
			}
		})
	}
}

func TestWebhookTriggers_RefuseAnOversizedIdempotencyKey(t *testing.T) {
	svc := newKeyedTriggerSvc(enabledWorkflow("wf-1", wftypes.TriggerHTTPHook))
	req := signedTriggerRequest(http.MethodPost, "/trigger/t1/workflows/wf-1", `{}`)
	req.Header.Set("Idempotency-Key", strings.Repeat("k", maxIdempotencyKeyLength+1))

	rec := serve(publicTriggerRouter(newTriggerHTTPTest(t, svc)), req)
	if rec.Code != http.StatusBadRequest || len(svc.executed) != 0 {
		t.Fatalf("status=%d executed=%v, want 400 and no run", rec.Code, svc.executed)
	}
}

// The same signed webhook request arriving twice is one delivery: without an
// Idempotency-Key the run key is the request's own signature, so a replay
// inside the timestamp tolerance finds the run of the first arrival.
func TestWebhookIdempotencyKeyDefaultsToTheSignature(t *testing.T) {
	signed := func(ts, sig string) http.Header {
		h := http.Header{}
		h.Set("X-Webhook-Timestamp", ts)
		h.Set("X-Hub-Signature-256", sig)
		return h
	}
	first, err := webhookIdempotencyKey(signed("1760000000", "sha256=aa"), "wf-1")
	if err != nil || first == "" {
		t.Fatalf("key = %q, %v", first, err)
	}
	if replay, _ := webhookIdempotencyKey(signed("1760000000", "sha256=aa"), "wf-1"); replay != first {
		t.Fatalf("a replayed request got key %q, want %q", replay, first)
	}
	for name, other := range map[string]http.Header{
		"another body":      signed("1760000000", "sha256=bb"),
		"another timestamp": signed("1760000001", "sha256=aa"),
	} {
		if key, _ := webhookIdempotencyKey(other, "wf-1"); key == first {
			t.Errorf("%s shares the key of the first delivery", name)
		}
	}
	if key, _ := webhookIdempotencyKey(signed("1760000000", "sha256=aa"), "wf-2"); key == first {
		t.Error("another workflow shares the key")
	}

	// The caller's own key wins, and cannot be made to look like a signature key.
	named := signed("1760000000", "sha256=aa")
	named.Set("Idempotency-Key", "sig:1760000000:sha256=aa")
	if key, _ := webhookIdempotencyKey(named, "wf-1"); key == first || !strings.HasPrefix(key, "webhook:wf-1:key:") {
		t.Fatalf("caller key = %q", key)
	}
	named.Set("Idempotency-Key", strings.Repeat("k", maxIdempotencyKeyLength+1))
	if _, err := webhookIdempotencyKey(named, "wf-1"); err == nil {
		t.Fatal("an over-long Idempotency-Key was accepted")
	}
}

// A key given to the execute API is scoped to its workflow and its start
// path, and bounded, whichever way it was sent.
func TestManualIdempotencyKeyIsScopedAndBounded(t *testing.T) {
	header := http.Header{}
	header.Set("Idempotency-Key", " order-7 ")
	fromHeader, err := manualIdempotencyKey(header, nil, "wf-1")
	if err != nil || fromHeader != "manual:wf-1:order-7" {
		t.Fatalf("header key = %q, %v", fromHeader, err)
	}
	fromParam, err := manualIdempotencyKey(http.Header{}, map[string]any{wftypes.IdempotencyParam: "order-7"}, "wf-1")
	if err != nil || fromParam != fromHeader {
		t.Fatalf("parameter key = %q, %v", fromParam, err)
	}
	if other, _ := manualIdempotencyKey(header, nil, "wf-2"); other == fromHeader {
		t.Fatal("two workflows share a key")
	}
	// A signed-in user cannot name the key of a webhook delivery.
	header.Set("Idempotency-Key", "webhook:wf-1:key:order-7")
	if key, _ := manualIdempotencyKey(header, nil, "wf-1"); !strings.HasPrefix(key, "manual:wf-1:") {
		t.Fatalf("key = %q", key)
	}
	header.Set("Idempotency-Key", strings.Repeat("k", maxIdempotencyKeyLength+1))
	if _, err := manualIdempotencyKey(header, nil, "wf-1"); err == nil {
		t.Fatal("an over-long key was accepted")
	}
	if key, err := manualIdempotencyKey(http.Header{}, map[string]any{wftypes.IdempotencyParam: 42}, "wf-1"); err != nil || key != "" {
		t.Fatalf("a non-text parameter gave key %q, %v", key, err)
	}
}
