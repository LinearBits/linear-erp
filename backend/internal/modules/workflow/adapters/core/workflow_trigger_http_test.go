package core

// Tests for the public workflow entry point (the signed HTTP webhook), the
// authenticated trigger test and the signing-secret rotation route.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	testWebhookSecret = "test-webhook-secret-123"
	testCompanyID     = "company-1"
)

// publicTriggerSvc fakes the service behind the public routes. Workflows and
// signing secrets are keyed by workflow id; it records what
// ExecuteTrigger was asked to run and under which scope.
type publicTriggerSvc struct {
	stubWorkflowCoreSvc
	workflows map[string]*wftypes.Workflow
	secrets   map[string]string
	secretErr error
	exec      *wftypes.WorkflowExecution

	companyLookups int
	executed       []string
	execScope      tenant.Scope
}

func newPublicTriggerSvc(workflows ...*wftypes.Workflow) *publicTriggerSvc {
	svc := &publicTriggerSvc{
		workflows: map[string]*wftypes.Workflow{},
		secrets:   map[string]string{},
	}
	for _, wf := range workflows {
		svc.workflows[wf.ID] = wf
		svc.secrets[wf.ID] = testWebhookSecret
	}
	return svc
}

func enabledWorkflow(id, trigger string) *wftypes.Workflow {
	return &wftypes.Workflow{ID: id, Trigger: trigger, Enabled: true, CompanyID: testCompanyID}
}

func (s *publicTriggerSvc) ResolveWorkflowCompanyID(_ context.Context, id string) (string, error) {
	s.companyLookups++
	wf, ok := s.workflows[id]
	if !ok {
		return "", apperr.NotFoundMsg("workflow record not found")
	}
	return wf.CompanyID, nil
}

func (s *publicTriggerSvc) GetWorkflow(_ context.Context, id string) (*wftypes.Workflow, error) {
	wf, ok := s.workflows[id]
	if !ok {
		return nil, apperr.NotFoundMsg("workflow record not found")
	}
	return wf, nil
}

func (s *publicTriggerSvc) WebhookSecret(_ context.Context, id string) (string, error) {
	if s.secretErr != nil {
		return "", s.secretErr
	}
	secret, ok := s.secrets[id]
	if !ok {
		return "", ErrTriggerSecretMissing
	}
	return secret, nil
}

func (s *publicTriggerSvc) RotateWebhookSecret(_ context.Context, id string) (string, error) {
	s.secrets[id] = "whsec_rotated"
	return s.secrets[id], nil
}

func (s *publicTriggerSvc) ExecuteTrigger(ctx context.Context, id string, _ nodes.Env) (*wftypes.WorkflowExecution, error) {
	s.executed = append(s.executed, id)
	s.execScope = tenant.FromContext(ctx)
	if s.exec != nil {
		return s.exec, nil
	}
	return &wftypes.WorkflowExecution{ID: "exec-1", WorkflowID: id, Status: wftypes.StatusCompleted}, nil
}

func (s *publicTriggerSvc) ExecuteTriggerAsync(ctx context.Context, id string, _ nodes.Env) (*wftypes.WorkflowExecution, error) {
	s.executed = append(s.executed, id)
	s.execScope = tenant.FromContext(ctx)
	return &wftypes.WorkflowExecution{ID: "exec-async-1", WorkflowID: id, Status: "submitted"}, nil
}

// newTriggerHTTPTest returns an *HTTP whose ScopeTriggerRequest behaves like a
// public router that already carries a signed-in admin: the handlers must not
// let that identity reach the run.
func newTriggerHTTPTest(t *testing.T, svc Service) *HTTP {
	t.Helper()
	return &HTTP{deps: HTTPDeps{
		CheckPluginEnabled: func(context.Context) error { return nil },
		Svc:                svc,
		VerifyTenant:       func(*http.Request) error { return nil },
		ScopeTriggerRequest: func(r *http.Request) (*http.Request, error) {
			return r.WithContext(tenant.WithScope(r.Context(), tenant.Scope{
				TenantID: chi.URLParam(r, "tenantId"),
				UserID:   "u1",
				Role:     "admin",
			})), nil
		},
		RespondErr: platformhttp.RespondError,
		MapError:   func(err error) error { return err },
		Guard:      func(*http.Request, string) error { return nil },
		AuthView:   func(*http.Request) error { return nil },
		AuthEdit:   func(*http.Request) error { return nil },
		DecodeJSON: platformhttp.DecodeJSON,
	}}
}

func publicTriggerRouter(h *HTTP) chi.Router {
	r := chi.NewRouter()
	r.Post("/trigger/{tenantId}/workflows/{id}", h.TriggerHTTP)
	return r
}

// signedTriggerRequest creates a request carrying a valid timestamped
// X-Hub-Signature-256 for testWebhookSecret.
func signedTriggerRequest(method, path, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req.Header.Set("X-Hub-Signature-256", hubSignature(testWebhookSecret, ts, []byte(body)))
	req.Header.Set("X-Webhook-Timestamp", ts)
	return req
}

func responseErrorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not an error envelope: %v (body=%s)", err, rec.Body.String())
	}
	return body.Error.Code
}

func serve(r http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

// --- trigger type gate (a secret for one workflow must not start another kind) ---

func TestPublicTriggers_OnlyStartWorkflowsOfTheirOwnTriggerType(t *testing.T) {
	routes := []struct {
		name, path string
		accepts    map[string]bool
	}{
		{"http", "/trigger/t1/workflows/", map[string]bool{wftypes.TriggerHTTPHook: true}},
	}
	triggers := []string{wftypes.TriggerManual, wftypes.TriggerScheduled, wftypes.TriggerHTTPHook}
	for _, route := range routes {
		for _, trigger := range triggers {
			t.Run(route.name+" route, "+trigger+" workflow", func(t *testing.T) {
				svc := newPublicTriggerSvc(enabledWorkflow("wf-1", trigger))
				rec := serve(publicTriggerRouter(newTriggerHTTPTest(t, svc)),
					signedTriggerRequest(http.MethodPost, route.path+"wf-1", `{"a":1}`))

				if route.accepts[trigger] {
					if rec.Code != http.StatusOK || len(svc.executed) != 1 {
						t.Fatalf("status=%d executed=%v body=%s", rec.Code, svc.executed, rec.Body.String())
					}
					return
				}
				if rec.Code != http.StatusNotFound || responseErrorCode(t, rec) != string(CodeTriggerMismatch) {
					t.Fatalf("status=%d body=%s, want 404 trigger_mismatch", rec.Code, rec.Body.String())
				}
				if len(svc.executed) != 0 {
					t.Fatalf("a %s workflow ran from the public %s route", trigger, route.name)
				}
			})
		}
	}
}

// A public call runs in the workflow's company with no caller identity at all:
// the run service then makes the run act as the workflow owner, like a
// schedule or an ERP event. (A role nobody had was pinned here once, and every
// ERP step of a webhook run was refused.)
func TestPublicTriggers_RunInTheWorkflowCompanyWithoutACallerIdentity(t *testing.T) {
	paths := map[string]string{
		"http": "/trigger/t1/workflows/wf-http",
	}
	for name, path := range paths {
		t.Run(name, func(t *testing.T) {
			svc := newPublicTriggerSvc(enabledWorkflow("wf-http", wftypes.TriggerHTTPHook))
			rec := serve(publicTriggerRouter(newTriggerHTTPTest(t, svc)), signedTriggerRequest(http.MethodPost, path, `{}`))
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			want := tenant.Scope{TenantID: "t1", CompanyID: testCompanyID}
			if svc.execScope != want {
				t.Fatalf("run scope = %+v, want %+v (no user, no role)", svc.execScope, want)
			}
		})
	}
}

func TestPublicTriggers_SecretOfOneWorkflowDoesNotStartAnother(t *testing.T) {
	svc := newPublicTriggerSvc(
		enabledWorkflow("wf-a", wftypes.TriggerHTTPHook),
		enabledWorkflow("wf-b", wftypes.TriggerHTTPHook),
	)
	svc.secrets["wf-b"] = "another-secret"
	// Signed with wf-a's secret, sent to wf-b.
	rec := serve(publicTriggerRouter(newTriggerHTTPTest(t, svc)),
		signedTriggerRequest(http.MethodPost, "/trigger/t1/workflows/wf-b", `{}`))
	if rec.Code != http.StatusUnauthorized || responseErrorCode(t, rec) != string(CodeSignatureInvalid) {
		t.Fatalf("status=%d body=%s, want 401 signature_invalid", rec.Code, rec.Body.String())
	}
	if len(svc.executed) != 0 {
		t.Fatal("wf-b ran with wf-a's secret")
	}
}

// --- stable statuses and codes, identical on every route ---

func TestPublicTriggers_FailuresHaveOneStatusAndCodeOnEveryRoute(t *testing.T) {
	now := time.Now()
	fresh := strconv.FormatInt(now.Unix(), 10)
	stale := strconv.FormatInt(now.Add(-10*time.Minute).Unix(), 10)
	body := `{"a":1}`

	cases := []struct {
		name       string
		workflowID string
		mutate     func(*publicTriggerSvc)
		headers    map[string]string
		wantStatus int
		wantCode   apperr.Code
	}{
		{name: "unknown workflow", workflowID: "wf-missing",
			headers:    map[string]string{"X-Hub-Signature-256": hubSignature(testWebhookSecret, fresh, []byte(body)), "X-Webhook-Timestamp": fresh},
			wantStatus: http.StatusNotFound, wantCode: CodeWorkflowNotFound},
		{name: "no signing secret issued", workflowID: "wf-1",
			mutate:     func(s *publicTriggerSvc) { delete(s.secrets, "wf-1") },
			headers:    map[string]string{"X-Hub-Signature-256": hubSignature(testWebhookSecret, fresh, []byte(body)), "X-Webhook-Timestamp": fresh},
			wantStatus: http.StatusConflict, wantCode: CodeSecretMissing},
		{name: "signing secret stored empty, request signed with the empty key", workflowID: "wf-1",
			mutate:     func(s *publicTriggerSvc) { s.secrets["wf-1"] = "" },
			headers:    map[string]string{"X-Hub-Signature-256": hubSignature("", fresh, []byte(body)), "X-Webhook-Timestamp": fresh},
			wantStatus: http.StatusConflict, wantCode: CodeSecretMissing},
		{name: "signature header missing", workflowID: "wf-1",
			headers:    map[string]string{"X-Webhook-Timestamp": fresh},
			wantStatus: http.StatusUnauthorized, wantCode: CodeSignatureMissing},
		{name: "timestamp missing", workflowID: "wf-1",
			headers:    map[string]string{"X-Hub-Signature-256": hubSignature(testWebhookSecret, fresh, []byte(body))},
			wantStatus: http.StatusUnauthorized, wantCode: CodeTimestampInvalid},
		{name: "timestamp outside the replay window", workflowID: "wf-1",
			headers:    map[string]string{"X-Hub-Signature-256": hubSignature(testWebhookSecret, stale, []byte(body)), "X-Webhook-Timestamp": stale},
			wantStatus: http.StatusUnauthorized, wantCode: CodeTimestampInvalid},
		{name: "signature does not match", workflowID: "wf-1",
			headers:    map[string]string{"X-Hub-Signature-256": hubSignature("other-secret", fresh, []byte(body)), "X-Webhook-Timestamp": fresh},
			wantStatus: http.StatusUnauthorized, wantCode: CodeSignatureInvalid},
		{name: "workflow disabled", workflowID: "wf-1",
			mutate:     func(s *publicTriggerSvc) { s.workflows["wf-1"].Enabled = false },
			headers:    map[string]string{"X-Hub-Signature-256": hubSignature(testWebhookSecret, fresh, []byte(body)), "X-Webhook-Timestamp": fresh},
			wantStatus: http.StatusServiceUnavailable, wantCode: CodeWorkflowDisabled},
	}
	routes := map[string]struct{ path, trigger string }{
		"http": {"/trigger/t1/workflows/", wftypes.TriggerHTTPHook},
	}
	for routeName, route := range routes {
		for _, tc := range cases {
			t.Run(routeName+": "+tc.name, func(t *testing.T) {
				svc := newPublicTriggerSvc(enabledWorkflow("wf-1", route.trigger))
				if tc.mutate != nil {
					tc.mutate(svc)
				}
				req := httptest.NewRequest(http.MethodPost, route.path+tc.workflowID, strings.NewReader(body))
				for k, v := range tc.headers {
					req.Header.Set(k, v)
				}
				rec := serve(publicTriggerRouter(newTriggerHTTPTest(t, svc)), req)
				if rec.Code != tc.wantStatus || responseErrorCode(t, rec) != string(tc.wantCode) {
					t.Fatalf("status=%d body=%s, want %d %s", rec.Code, rec.Body.String(), tc.wantStatus, tc.wantCode)
				}
				if len(svc.executed) != 0 {
					t.Fatal("a refused request started a run")
				}
			})
		}
	}
}

// The tenant segment is bound to a uuid column by the first query of every
// public route. A segment that is not a tenant id used to reach that query and
// came back as 500 internal_error (with an internal-error report per request);
// it is user input, answered like any unknown tenant and never looked up.
func TestPublicTriggers_MalformedTenantIsWorkflowNotFoundBeforeAnyLookup(t *testing.T) {
	routes := []struct{ name, method, path string }{
		{"http", http.MethodPost, "/trigger/%s/workflows/wf-1"},
	}
	newHandler := func(svc *publicTriggerSvc) *HTTP {
		h := newTriggerHTTPTest(t, svc)
		h.deps.ScopeTriggerRequest = ScopeTriggerRequest // as production wires it
		return h
	}
	for _, route := range routes {
		for _, segment := range []string{"not-a-uuid", strings.ToUpper(testTenantID), "urn:uuid:" + testTenantID} {
			t.Run(route.name+": "+segment, func(t *testing.T) {
				svc := newPublicTriggerSvc(enabledWorkflow("wf-1", wftypes.TriggerHTTPHook))
				rec := serve(publicTriggerRouter(newHandler(svc)),
					signedTriggerRequest(route.method, fmt.Sprintf(route.path, segment), `{}`))

				if rec.Code != http.StatusNotFound || responseErrorCode(t, rec) != string(CodeWorkflowNotFound) {
					t.Fatalf("status=%d body=%s, want 404 workflow_not_found", rec.Code, rec.Body.String())
				}
				if svc.companyLookups != 0 || len(svc.executed) != 0 {
					t.Fatalf("a malformed tenant id caused %d lookups and %d runs", svc.companyLookups, len(svc.executed))
				}
			})
		}
	}

	// The same handler serves a well-formed tenant id.
	svc := newPublicTriggerSvc(enabledWorkflow("wf-1", wftypes.TriggerHTTPHook))
	rec := serve(publicTriggerRouter(newHandler(svc)),
		signedTriggerRequest(http.MethodPost, "/trigger/"+testTenantID+"/workflows/wf-1", `{}`))
	if rec.Code != http.StatusOK || svc.companyLookups != 1 || svc.execScope.TenantID != testTenantID {
		t.Fatalf("status=%d lookups=%d scope=%+v body=%s", rec.Code, svc.companyLookups, svc.execScope, rec.Body.String())
	}
}

func TestPublicTriggers_OversizedBodyIsRefusedNotTruncated(t *testing.T) {
	svc := newPublicTriggerSvc(enabledWorkflow("wf-1", wftypes.TriggerHTTPHook))
	body := strings.Repeat("x", maxHTTPTriggerBody+1)
	rec := serve(publicTriggerRouter(newTriggerHTTPTest(t, svc)), signedTriggerRequest(http.MethodPost, "/trigger/t1/workflows/wf-1", body))
	if rec.Code != http.StatusRequestEntityTooLarge || responseErrorCode(t, rec) != string(CodePayloadTooLarge) {
		t.Fatalf("status=%d body=%s, want 413 payload_too_large", rec.Code, rec.Body.String())
	}
}

func TestPublicTriggers_InternalFailuresStayOpaque(t *testing.T) {
	svc := newPublicTriggerSvc(enabledWorkflow("wf-1", wftypes.TriggerHTTPHook))
	svc.secretErr = errors.New(`pq: relation "workflow_secrets" does not exist`)
	rec := serve(publicTriggerRouter(newTriggerHTTPTest(t, svc)),
		signedTriggerRequest(http.MethodPost, "/trigger/t1/workflows/wf-1", `{}`))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s, want 500", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "workflow_secrets") || strings.Contains(rec.Body.String(), "pq:") {
		t.Fatalf("storage detail leaked to a public caller: %s", rec.Body.String())
	}
}

func TestPublicTriggers_PluginDisabledRefusesAfterAuthentication(t *testing.T) {
	svc := newPublicTriggerSvc(enabledWorkflow("wf-1", wftypes.TriggerHTTPHook))
	h := newTriggerHTTPTest(t, svc)
	h.deps.CheckPluginEnabled = func(context.Context) error {
		return apperr.Forbidden("workflow plugin is not enabled for this tenant")
	}
	rec := serve(publicTriggerRouter(h), signedTriggerRequest(http.MethodPost, "/trigger/t1/workflows/wf-1", `{}`))
	if rec.Code != http.StatusForbidden || len(svc.executed) != 0 {
		t.Fatalf("status=%d executed=%v body=%s", rec.Code, svc.executed, rec.Body.String())
	}
}

// --- TriggerHTTP replies ---

func TestTriggerHTTP_AsyncAnswers202(t *testing.T) {
	svc := newPublicTriggerSvc(enabledWorkflow("wf-1", wftypes.TriggerHTTPHook))
	rec := serve(publicTriggerRouter(newTriggerHTTPTest(t, svc)),
		signedTriggerRequest(http.MethodPost, "/trigger/t1/workflows/wf-1?async=1", `{}`))
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), "exec-async-1") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestTriggerHTTP_SyncAnswersWithTheRun(t *testing.T) {
	svc := newPublicTriggerSvc(enabledWorkflow("wf-1", wftypes.TriggerHTTPHook))
	rec := serve(publicTriggerRouter(newTriggerHTTPTest(t, svc)),
		signedTriggerRequest(http.MethodPost, "/trigger/t1/workflows/wf-1", `{"order":1}`))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"executionId":"exec-1"`) ||
		!strings.Contains(rec.Body.String(), `"status":"completed"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestTriggerWorkflowTest_HTTP(t *testing.T) {
	for name, body := range map[string]string{"json": `{"foo":"bar"}`, "empty": "", "not json": "plain-text-body"} {
		t.Run(name, func(t *testing.T) {
			svc := newPublicTriggerSvc(enabledWorkflow("wf-1", wftypes.TriggerHTTPHook))
			h := newWorkflowHTTPTest(t, svc)
			r := chi.NewRouter()
			r.Post("/tenants/{tenantId}/workflows/{id}/trigger-test", h.TriggerWorkflowTest)

			rec := serve(r, adminWorkflowHTTPRequest(http.MethodPost, "/tenants/t1/workflows/wf-1/trigger-test?x=1", body))
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"query":{"x":"1"}`) {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

// --- RotateWebhookSecret (authenticated) ---

func TestRotateWebhookSecret(t *testing.T) {
	route := func(h *HTTP) chi.Router {
		r := chi.NewRouter()
		r.Post("/tenants/{tenantId}/workflows/{id}/webhook-secret", h.RotateWebhookSecret)
		return r
	}
	newSvc := func() *publicTriggerSvc {
		return newPublicTriggerSvc(
			enabledWorkflow("wf-http", wftypes.TriggerHTTPHook),
			enabledWorkflow("wf-cron", wftypes.TriggerScheduled),
		)
	}

	t.Run("issues a secret for a webhook workflow and returns it once", func(t *testing.T) {
		for _, id := range []string{"wf-http"} {
			svc := newSvc()
			rec := serve(route(newWorkflowHTTPTest(t, svc)),
				adminWorkflowHTTPRequest(http.MethodPost, "/tenants/t1/workflows/"+id+"/webhook-secret", ""))
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"secret":"whsec_rotated"`) {
				t.Fatalf("%s: status=%d body=%s", id, rec.Code, rec.Body.String())
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s: a response carrying a secret must not be cached", id)
			}
		}
	})
	t.Run("refuses a workflow that has no webhook", func(t *testing.T) {
		svc := newSvc()
		rec := serve(route(newWorkflowHTTPTest(t, svc)),
			adminWorkflowHTTPRequest(http.MethodPost, "/tenants/t1/workflows/wf-cron/webhook-secret", ""))
		if rec.Code != http.StatusUnprocessableEntity || svc.secrets["wf-cron"] != testWebhookSecret {
			t.Fatalf("status=%d secret=%q body=%s", rec.Code, svc.secrets["wf-cron"], rec.Body.String())
		}
	})
	t.Run("needs the manage permission", func(t *testing.T) {
		svc := newSvc()
		rec := serve(route(newWorkflowHTTPTest(t, svc)),
			cashierWorkflowHTTPRequest(http.MethodPost, "/tenants/t1/workflows/wf-http/webhook-secret", ""))
		if rec.Code != http.StatusForbidden || svc.secrets["wf-http"] != testWebhookSecret {
			t.Fatalf("status=%d secret=%q body=%s", rec.Code, svc.secrets["wf-http"], rec.Body.String())
		}
	})
}
