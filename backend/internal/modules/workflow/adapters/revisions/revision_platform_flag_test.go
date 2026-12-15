package revisions

// Tests for platform_flag_handlers.go to further boost revisions package coverage.
// Shares the existing stub types from flag_handlers_test.go.

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func testPlatformFlagHTTP() *HTTP {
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

func testPlatformFlagHTTPNoBundle() *HTTP {
	return NewHTTP(HTTPDeps{
		Svc:               stubWorkflowRevisionSvc{},
		VerifyTenant:      func(*http.Request) error { return nil },
		CheckLogicPublish: func(context.Context) error { return nil },
		CheckLogicApprove: func(context.Context) error { return nil },
		CheckFlagWrite:    func(context.Context) error { return nil },
		CheckLogicView:    func(context.Context) error { return nil },
		RespondErr:        platformhttp.RespondError,
		DecodeJSON:        platformhttp.DecodeJSON,
	})
}

func TestListPlatformFeatureFlagRevisions_HTTP(t *testing.T) {
	h := testPlatformFlagHTTP()
	rec := httptest.NewRecorder()
	h.ListPlatformFeatureFlagRevisions(rec, httptest.NewRequest(http.MethodGet, "/tenants/t1/platform/flags/revisions", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestListPlatformFeatureFlagRevisions_HTTP_NilFlagBundles(t *testing.T) {
	h := testPlatformFlagHTTPNoBundle()
	rec := httptest.NewRecorder()
	h.ListPlatformFeatureFlagRevisions(rec, httptest.NewRequest(http.MethodGet, "/tenants/t1/platform/flags/revisions", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("nil-bundle: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSubmitPlatformFeatureFlagBundle_HTTP(t *testing.T) {
	h := testPlatformFlagHTTP()
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"flags":{"platform_a":true},"changeSummary":"enable A"}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/t1/platform/flags/submit", body)
	req.Header.Set("Content-Type", "application/json")
	h.SubmitPlatformFeatureFlagBundle(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSubmitPlatformFeatureFlagBundle_HTTP_NilBundle(t *testing.T) {
	h := testPlatformFlagHTTPNoBundle()
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"changeSummary":"snapshot"}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/t1/platform/flags/submit", body)
	req.Header.Set("Content-Type", "application/json")
	h.SubmitPlatformFeatureFlagBundle(rec, req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("nil-bundle: want 501 got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestApprovePlatformFeatureFlagRevision_HTTP(t *testing.T) {
	h := testPlatformFlagHTTP()
	rec := httptest.NewRecorder()
	req := chiParam(
		httptest.NewRequest(http.MethodPost, "/tenants/t1/platform/flags/revisions/rev-p1/approve", nil),
		map[string]string{"revisionId": "rev-p1"},
	)
	h.ApprovePlatformFeatureFlagRevision(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestApprovePlatformFeatureFlagRevision_HTTP_NilBundle(t *testing.T) {
	h := testPlatformFlagHTTPNoBundle()
	rec := httptest.NewRecorder()
	req := chiParam(
		httptest.NewRequest(http.MethodPost, "/tenants/t1/platform/flags/revisions/rev-p1/approve", nil),
		map[string]string{"revisionId": "rev-p1"},
	)
	h.ApprovePlatformFeatureFlagRevision(rec, req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("nil-bundle: want 501 got %d", rec.Code)
	}
}

func TestRejectPlatformFeatureFlagRevision_HTTP(t *testing.T) {
	h := testPlatformFlagHTTP()
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"reason":"not approved"}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/t1/platform/flags/revisions/rev-p2/reject", body)
	req.Header.Set("Content-Type", "application/json")
	req = chiParam(req, map[string]string{"revisionId": "rev-p2"})
	h.RejectPlatformFeatureFlagRevision(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRejectPlatformFeatureFlagRevision_HTTP_NilBundle(t *testing.T) {
	h := testPlatformFlagHTTPNoBundle()
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"reason":"no"}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/t1/platform/flags/revisions/rev-p2/reject", body)
	req.Header.Set("Content-Type", "application/json")
	req = chiParam(req, map[string]string{"revisionId": "rev-p2"})
	h.RejectPlatformFeatureFlagRevision(rec, req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("nil-bundle: want 501 got %d", rec.Code)
	}
}

func TestRequestPlatformFeatureFlagLiveRestore_HTTP(t *testing.T) {
	h := testPlatformFlagHTTP()
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"changeSummary":"restore"}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/t1/platform/flags/revisions/rev-p3/live-restore", body)
	req.Header.Set("Content-Type", "application/json")
	req = chiParam(req, map[string]string{"revisionId": "rev-p3"})
	h.RequestPlatformFeatureFlagLiveRestore(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRequestPlatformFeatureFlagLiveRestore_HTTP_NilBundle(t *testing.T) {
	h := testPlatformFlagHTTPNoBundle()
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"changeSummary":"restore"}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/t1/platform/flags/revisions/rev-p3/live-restore", body)
	req.Header.Set("Content-Type", "application/json")
	req = chiParam(req, map[string]string{"revisionId": "rev-p3"})
	h.RequestPlatformFeatureFlagLiveRestore(rec, req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("nil-bundle: want 501 got %d", rec.Code)
	}
}
