package revisions

// Additional flag and plugin-settings handler tests to boost revisions
// package coverage above the 50% threshold required for GAP-145.
// The stub types (stubFlagBundleService, testFlagHTTP) are declared in
// flag_handlers_test.go and reused here.

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// --- plugin settings stub (not yet declared elsewhere) ---

func testFullRevisionHTTP() *HTTP {
	return NewHTTP(HTTPDeps{
		Svc:               stubWorkflowRevisionSvc{},
		FlagBundles:       stubFlagBundleService{},
		VerifyTenant:      func(*http.Request) error { return nil },
		CheckLogicPublish: func(context.Context) error { return nil },
		CheckLogicApprove: func(context.Context) error { return nil },
		CheckFlagWrite:    func(context.Context) error { return nil },
		CheckLogicView:    func(context.Context) error { return nil },
		CheckLogicEdit:    func(context.Context) error { return nil },
		RespondErr:        platformhttp.RespondError,
		DecodeJSON:        platformhttp.DecodeJSON,
	})
}

func chiParam(req *http.Request, params map[string]string) *http.Request {
	rctx := chi.NewRouteContext()
	for k, v := range params {
		rctx.URLParams.Add(k, v)
	}
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestApproveFeatureFlagRevision_HTTP(t *testing.T) {
	h := testFullRevisionHTTP()
	rec := httptest.NewRecorder()
	req := chiParam(
		httptest.NewRequest(http.MethodPost, "/tenants/t1/flags/revisions/rev-1/approve", nil),
		map[string]string{"revisionId": "rev-1"},
	)
	h.ApproveFeatureFlagRevision(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRejectFeatureFlagRevision_HTTP(t *testing.T) {
	h := testFullRevisionHTTP()
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"reason":"not ready"}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/t1/flags/revisions/rev-2/reject", body)
	req.Header.Set("Content-Type", "application/json")
	req = chiParam(req, map[string]string{"revisionId": "rev-2"})
	h.RejectFeatureFlagRevision(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRequestFeatureFlagLiveRestore_HTTP(t *testing.T) {
	h := testFullRevisionHTTP()
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"changeSummary":"restore to live"}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/t1/flags/revisions/rev-3/live-restore", body)
	req.Header.Set("Content-Type", "application/json")
	req = chiParam(req, map[string]string{"revisionId": "rev-3"})
	h.RequestFeatureFlagLiveRestore(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// Via chi router to exercise full route matching for all flag revision ops.
func TestFlagRevisionRoutes_ViaRouter(t *testing.T) {
	h := testFullRevisionHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/feature-flags/revisions/{revisionId}/approve", h.ApproveFeatureFlagRevision)
	r.Post("/tenants/{tenantId}/feature-flags/revisions/{revisionId}/reject", h.RejectFeatureFlagRevision)
	r.Post("/tenants/{tenantId}/feature-flags/revisions/{revisionId}/request-live-restore", h.RequestFeatureFlagLiveRestore)

	cases := []struct {
		method string
		path   string
		body   string
		want   int
	}{
		{http.MethodPost, "/tenants/t1/feature-flags/revisions/rev-A/approve", "", http.StatusOK},
		{http.MethodPost, "/tenants/t1/feature-flags/revisions/rev-B/reject", `{"reason":"nope"}`, http.StatusOK},
		{http.MethodPost, "/tenants/t1/feature-flags/revisions/rev-C/request-live-restore", `{"changeSummary":"go live"}`, http.StatusCreated},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			var req *http.Request
			if tc.body != "" {
				req = httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
				req.Header.Set("Content-Type", "application/json")
			} else {
				req = httptest.NewRequest(tc.method, tc.path, nil)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code == http.StatusNotFound {
				t.Fatalf("route not found")
			}
			if rec.Code != tc.want {
				t.Fatalf("want %d got %d body=%s", tc.want, rec.Code, rec.Body.String())
			}
		})
	}
}
