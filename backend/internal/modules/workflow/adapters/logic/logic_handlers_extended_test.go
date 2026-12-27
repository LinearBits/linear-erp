package logic

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func exerciseLogicHandler(t *testing.T, method, route, target, body string, status int, handler http.HandlerFunc) {
	t.Helper()
	r := chi.NewRouter()
	switch method {
	case http.MethodGet:
		r.Get(route, handler)
	case http.MethodPatch:
		r.Patch(route, handler)
	case http.MethodPost:
		r.Post(route, handler)
	case http.MethodPut:
		r.Put(route, handler)
	case http.MethodDelete:
		r.Delete(route, handler)
	default:
		t.Fatalf("unsupported method %s", method)
	}
	req := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != status {
		t.Fatalf("%s %s: status=%d want=%d body=%s", method, target, rec.Code, status, rec.Body.String())
	}
}

func TestLogicHTTP_CoreHandlersSuccess(t *testing.T) {
	h := testLogicHTTP()
	cases := []struct {
		name    string
		method  string
		route   string
		target  string
		body    string
		status  int
		handler http.HandlerFunc
	}{
		{"list executions clamps high limit", http.MethodGet, "/tenants/{tenantId}/logic/{logicKey}/executions", "/tenants/tenant-1/logic/demo/executions?limit=999", "", http.StatusOK, h.ListLogicExecutions},
		{"get execution", http.MethodGet, "/tenants/{tenantId}/logic-executions/{id}", "/tenants/tenant-1/logic-executions/exec-1", "", http.StatusOK, h.GetLogicExecution},
		{"get bundle", http.MethodGet, "/tenants/{tenantId}/logic/{logicKey}", "/tenants/tenant-1/logic/demo", "", http.StatusOK, h.GetLogicBundle},
		{"patch links", http.MethodPatch, "/tenants/{tenantId}/logic/{logicKey}/entity-links", "/tenants/tenant-1/logic/demo/entity-links", `{"entityTypes":["product"]}`, http.StatusOK, h.PatchLogicEntityLinks},
		{"reset steps", http.MethodPost, "/tenants/{tenantId}/logic/{logicKey}/steps/reset", "/tenants/tenant-1/logic/demo/steps/reset", ``, http.StatusOK, h.ResetLogicSteps},
		{"upsert graph", http.MethodPut, "/tenants/{tenantId}/logic/{logicKey}/graph", "/tenants/tenant-1/logic/demo/graph", `{"graph":{"nodes":[],"edges":[]}}`, http.StatusOK, h.UpsertLogicGraph},
		{"publish", http.MethodPost, "/tenants/{tenantId}/logic/{logicKey}/publish", "/tenants/tenant-1/logic/demo/publish", `{}`, http.StatusOK, h.PublishLogic},
		{"list revisions", http.MethodGet, "/tenants/{tenantId}/logic/{logicKey}/revisions", "/tenants/tenant-1/logic/demo/revisions", "", http.StatusOK, h.ListLogicRevisions},
		{"list templates", http.MethodGet, "/tenants/{tenantId}/logic/templates", "/tenants/tenant-1/logic/templates", "", http.StatusOK, h.ListLogicTemplates},
		{"export bundle", http.MethodGet, "/tenants/{tenantId}/logic/{logicKey}/export", "/tenants/tenant-1/logic/demo/export", "", http.StatusOK, h.ExportLogicBundle},
		{"import bundle", http.MethodPost, "/tenants/{tenantId}/logic/{logicKey}/import", "/tenants/tenant-1/logic/demo/import", `{"version":1,"logicKey":"demo","graph":{"nodes":[],"edges":[]}}`, http.StatusOK, h.ImportLogicBundle},
		{"save template", http.MethodPost, "/tenants/{tenantId}/logic/{logicKey}/templates", "/tenants/tenant-1/logic/demo/templates", `{"name":"Demo","tags":["ops"]}`, http.StatusCreated, h.SaveLogicBundleTemplate},
		{"update template", http.MethodPatch, "/tenants/{tenantId}/logic/templates/{templateId}", "/tenants/tenant-1/logic/templates/tenant:tpl-1", `{"name":"Renamed"}`, http.StatusOK, h.UpdateLogicTemplate},
		{"delete template", http.MethodDelete, "/tenants/{tenantId}/logic/templates/{templateId}", "/tenants/tenant-1/logic/templates/tenant:tpl-1", "", http.StatusOK, h.DeleteLogicTemplate},
		{"install template", http.MethodPost, "/tenants/{tenantId}/logic/templates/{templateId}/install", "/tenants/tenant-1/logic/templates/tpl-1/install", "", http.StatusOK, h.InstallLogicTemplate},
		{"validate bundle", http.MethodGet, "/tenants/{tenantId}/logic/{logicKey}/validate", "/tenants/tenant-1/logic/demo/validate", "", http.StatusOK, h.ValidateLogicBundle},
		{"platform default", http.MethodGet, "/tenants/{tenantId}/logic/{logicKey}/platform-default", "/tenants/tenant-1/logic/demo/platform-default", "", http.StatusOK, h.GetLogicPlatformDefault},
		{"start process", http.MethodPost, "/tenants/{tenantId}/logic/{logicKey}/process/start", "/tenants/tenant-1/logic/demo/process/start", `{"idempotencyKey":"safe_key-1","async":true}`, http.StatusAccepted, h.StartLogicProcess},
		{"list scoped process runs", http.MethodGet, "/tenants/{tenantId}/logic/process/runs", "/tenants/tenant-1/logic/process/runs?status=waiting&logicKey=demo&limit=bad", "", http.StatusOK, h.ListScopedLogicProcessRuns},
		{"list process runs", http.MethodGet, "/tenants/{tenantId}/logic/{logicKey}/process/runs", "/tenants/tenant-1/logic/demo/process/runs?limit=10", "", http.StatusOK, h.ListLogicProcessRuns},
		{"get process run", http.MethodGet, "/tenants/{tenantId}/logic/process/{runId}", "/tenants/tenant-1/logic/process/run-1", "", http.StatusOK, h.GetLogicProcessRun},
		{"signal process", http.MethodPost, "/tenants/{tenantId}/logic/process/{runId}/signal", "/tenants/tenant-1/logic/process/run-1/signal", `{"signalName":"approve","payload":{"ok":true}}`, http.StatusOK, h.SignalLogicProcess},
		{"cancel process", http.MethodPost, "/tenants/{tenantId}/logic/process/{runId}/cancel", "/tenants/tenant-1/logic/process/run-1/cancel", "", http.StatusOK, h.CancelLogicProcess},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exerciseLogicHandler(t, tc.method, tc.route, tc.target, tc.body, tc.status, tc.handler)
		})
	}
}

func TestStartLogicProcess_IdempotencyValidation(t *testing.T) {
	h := testLogicHTTP()
	for _, tc := range []struct {
		name string
		key  string
	}{
		{name: "too long", key: strings.Repeat("a", 257)},
		{name: "invalid characters", key: "bad key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"idempotencyKey":"` + tc.key + `"}`
			exerciseLogicHandler(t, http.MethodPost, "/tenants/{tenantId}/logic/{logicKey}/process/start", "/tenants/tenant-1/logic/demo/process/start", body, http.StatusBadRequest, h.StartLogicProcess)
		})
	}
}

func TestLogicHTTP_PermissionErrors(t *testing.T) {
	h := NewLogicHTTP(LogicHTTPDeps{
		Svc:            stubLogicService{},
		VerifyTenant:   func(*http.Request) error { return nil },
		CheckLogicView: func(context.Context) error { return apperr.Forbidden("nope") },
		CheckLogicEdit: func(context.Context) error { return apperr.Forbidden("nope") },
		RespondErr:     platformhttp.RespondError,
		DecodeJSON:     platformhttp.DecodeJSON,
	})
	exerciseLogicHandler(t, http.MethodGet, "/tenants/{tenantId}/logic/{logicKey}", "/tenants/tenant-1/logic/demo", "", http.StatusForbidden, h.GetLogicBundle)
	exerciseLogicHandler(t, http.MethodPost, "/tenants/{tenantId}/logic/{logicKey}/process/start", "/tenants/tenant-1/logic/demo/process/start", `{}`, http.StatusForbidden, h.StartLogicProcess)
}
