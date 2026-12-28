package logic

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

var errLogicRepoNotFound = errors.New("workflow: not found")

// contractLogicService answers like the real service does at its edges: typed
// nil slices for empty collections and a configurable error.
type contractLogicService struct {
	stubLogicService
	err            error
	publishSummary *string
}

type listedRow struct {
	ID string `json:"id"`
}

func (s contractLogicService) ListLogicExecutions(context.Context, string, int) (any, error) {
	return []listedRow(nil), s.err
}
func (s contractLogicService) ListLogicRevisions(context.Context, string) (any, error) {
	return []listedRow(nil), s.err
}
func (s contractLogicService) ListLogicTemplates(context.Context) (any, error) {
	return []listedRow(nil), s.err
}
func (s contractLogicService) ListLogicMarketplaceTemplates(context.Context, string) (any, error) {
	return []listedRow(nil), s.err
}
func (s contractLogicService) ListAllDecisionTables(context.Context) (any, error) {
	return []listedRow(nil), s.err
}
func (s contractLogicService) ListDecisionTables(context.Context, string) (any, error) {
	return []listedRow(nil), s.err
}
func (s contractLogicService) ListLogicCatalogFiltered(context.Context, string) (any, error) {
	return []listedRow(nil), nil
}
func (s contractLogicService) ListPlatformLogicCatalog(context.Context) any { return []listedRow(nil) }
func (s contractLogicService) GetDecisionTable(context.Context, string) (any, error) {
	return nil, s.err
}
func (s contractLogicService) UpdateDecisionTable(context.Context, string, UpsertDecisionTableRequest) (any, error) {
	return nil, s.err
}
func (s contractLogicService) GetLogicBundle(context.Context, string) (any, error) {
	return nil, s.err
}
func (s contractLogicService) InstallLogicTemplate(context.Context, string) (any, error) {
	return nil, s.err
}
func (s contractLogicService) PublishLogic(_ context.Context, _, summary string) (any, error) {
	if s.publishSummary != nil {
		*s.publishSummary = summary
	}
	return map[string]any{"published": true}, s.err
}

func contractLogicRouter(svc LogicService) http.Handler {
	allow := func(context.Context) error { return nil }
	h := NewLogicHTTP(LogicHTTPDeps{
		Svc:            svc,
		VerifyTenant:   func(*http.Request) error { return nil },
		CheckLogicView: allow, CheckLogicEdit: allow, CheckLogicPublish: allow, CheckPlatformLogicRead: allow,
		RespondErr:  platformhttp.RespondError,
		DecodeJSON:  platformhttp.DecodeJSON,
		ErrNotFound: errLogicRepoNotFound,
	})
	r := chi.NewRouter()
	r.Get("/logic/catalog", h.ListLogicCatalog)
	r.Get("/platform/logic/catalog", h.ListPlatformLogicCatalog)
	r.Get("/logic/templates", h.ListLogicTemplates)
	r.Post("/logic/templates/{templateId}/install", h.InstallLogicTemplate)
	r.Get("/logic/{logicKey}", h.GetLogicBundle)
	r.Post("/logic/{logicKey}/publish", h.PublishLogic)
	r.Get("/logic/{logicKey}/executions", h.ListLogicExecutions)
	r.Get("/logic/{logicKey}/revisions", h.ListLogicRevisions)
	r.Get("/logic/{logicKey}/decision-tables", h.ListDecisionTables)
	r.Get("/decision-tables/{id}", h.GetDecisionTable)
	r.Put("/decision-tables/{id}", h.UpdateDecisionTable)
	return r
}

func call(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// The services return typed slices, which are nil when nothing matches; the
// response must still be an empty array.
func TestLogicCollections_EmptyIsAnArrayNotNull(t *testing.T) {
	router := contractLogicRouter(contractLogicService{})
	for path, key := range map[string]string{
		"/logic/catalog":                         "entries",
		"/platform/logic/catalog":                "entries",
		"/logic/templates":                       "templates",
		"/logic/pricing.resolve/executions":      "executions",
		"/logic/pricing.resolve/revisions":       "revisions",
		"/logic/pricing.resolve/decision-tables": "decisionTables",
	} {
		rec := call(router, http.MethodGet, path, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"`+key+`":[]`) {
			t.Errorf("GET %s: status=%d body=%s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestListOrEmpty(t *testing.T) {
	if got, ok := listOrEmpty(nil).([]any); !ok || len(got) != 0 {
		t.Fatalf("nil: %#v", listOrEmpty(nil))
	}
	rows := []listedRow{{ID: "a"}}
	if got, ok := listOrEmpty(rows).([]listedRow); !ok || len(got) != 1 {
		t.Fatalf("a filled list must pass through: %#v", listOrEmpty(rows))
	}
	if got, ok := listOrEmpty(map[string]int{"a": 1}).(map[string]int); !ok || got["a"] != 1 {
		t.Fatalf("a non-list must pass through: %#v", got)
	}
}

func TestPublishLogic_BodyIsOptional(t *testing.T) {
	var summary string
	router := contractLogicRouter(contractLogicService{publishSummary: &summary})

	if rec := call(router, http.MethodPost, "/logic/pricing.resolve/publish", ""); rec.Code != http.StatusOK {
		t.Fatalf("publish without a body: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := call(router, http.MethodPost, "/logic/pricing.resolve/publish", `{"changeSummary":"new tiers"}`); rec.Code != http.StatusOK || summary != "new tiers" {
		t.Fatalf("publish with a summary: status=%d summary=%q", rec.Code, summary)
	}
	if rec := call(router, http.MethodPost, "/logic/pricing.resolve/publish", `{"changeSummary":`); rec.Code != http.StatusBadRequest {
		t.Fatalf("a malformed body must be a 400, got %d", rec.Code)
	}
}

func TestLogicErrors_AreTypedClientErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		method     string
		path       string
		body       string
		wantStatus int
		wantInBody string
	}{
		{"missing decision table", errLogicRepoNotFound, http.MethodGet, "/decision-tables/dt-1", "", http.StatusNotFound, "decision table not found"},
		{"missing rule", errLogicRepoNotFound, http.MethodGet, "/logic/pricing.resolve", "", http.StatusNotFound, "logic rule not found"},
		{"missing template", errLogicRepoNotFound, http.MethodPost, "/logic/templates/tenant:x/install", "", http.StatusNotFound, "logic template not found"},
		{"invalid table is a 422 with its message", apperr.Validation("decision table is not a valid decision document: unknown operator"), http.MethodPut, "/decision-tables/dt-1", `{"content":{}}`, http.StatusUnprocessableEntity, "unknown operator"},
		{"stale save is a 409", apperr.Conflict("the decision table changed since it was loaded"), http.MethodPut, "/decision-tables/dt-1", `{"content":{}}`, http.StatusConflict, "changed since it was loaded"},
		{"typed not-found keeps its message", apperr.NotFoundMsg("unknown logic key"), http.MethodGet, "/logic/nope", "", http.StatusNotFound, "unknown logic key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := call(contractLogicRouter(contractLogicService{err: tt.err}), tt.method, tt.path, tt.body)
			if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.wantInBody) {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), `"type":`) || !strings.Contains(rec.Body.String(), `"code":`) {
				t.Fatalf("errors use the RFC 7807 Problem envelope: %s", rec.Body.String())
			}
		})
	}
}
