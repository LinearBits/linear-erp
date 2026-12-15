package revisions

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

type stubFlagBundleService struct{}

func (stubFlagBundleService) ListFlagBundleRevisions(_ context.Context) ([]coderevision.Revision, error) {
	return []coderevision.Revision{{ID: "rev-ff-1", Status: "pending"}}, nil
}

func (stubFlagBundleService) SubmitFlagBundle(_ context.Context, flags map[string]bool, _ string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: "rev-ff-new", Status: "pending", ResourceID: "flags"}, nil
}

func (stubFlagBundleService) SubmitCurrentFlagBundle(_ context.Context, _ string) (*coderevision.Revision, error) {
	return nil, nil
}

func (stubFlagBundleService) ApproveFlagBundleRevision(_ context.Context, _ string) (*coderevision.Revision, error) {
	return nil, nil
}

func (stubFlagBundleService) RejectFlagBundleRevision(_ context.Context, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}

func (stubFlagBundleService) RequestFlagBundleLiveRestore(_ context.Context, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}

var _ FlagBundleService = stubFlagBundleService{}

func testFlagHTTP() *HTTP {
	return NewHTTP(HTTPDeps{
		FlagBundles:       stubFlagBundleService{},
		VerifyTenant:      func(*http.Request) error { return nil },
		CheckLogicView:    func(context.Context) error { return nil },
		CheckLogicPublish: func(context.Context) error { return nil },
		CheckFlagWrite:    func(context.Context) error { return nil },
		RespondErr:        platformhttp.RespondError,
		DecodeJSON:        platformhttp.DecodeJSON,
		ErrNotFound:       apperr.NotFoundMsg("not found"),
	})
}

func TestListFeatureFlagRevisions_HTTP(t *testing.T) {
	h := testFlagHTTP()
	r := chi.NewRouter()
	r.Get("/tenants/{tenantId}/feature-flags/revisions", h.ListFeatureFlagRevisions)

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/feature-flags/revisions", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	revisions, ok := env.Data["revisions"].([]any)
	if !ok || len(revisions) != 1 {
		t.Fatalf("unexpected revisions: %#v", env.Data)
	}
}

func TestSubmitFeatureFlagBundle_HTTP(t *testing.T) {
	h := testFlagHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/feature-flags/submit", h.SubmitFeatureFlagBundle)

	body := bytes.NewBufferString(`{"flags":{"newCheckout":true},"changeSummary":"enable checkout"}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/feature-flags/submit", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// A flag write applies to every company of the tenant, so publishing logic is
// not enough: a tenant or company administrator holds that grant. Without the
// flag-write grant (a platform operator's) the write is refused before the
// service runs, on the tenant route and the platform route alike.
func TestFeatureFlagWrites_NeedTheFlagWriteGrant(t *testing.T) {
	var ran bool
	svc := recordingFlagBundles{ran: &ran}
	for _, wired := range []bool{true, false} {
		deps := HTTPDeps{
			FlagBundles:       svc,
			VerifyTenant:      func(*http.Request) error { return nil },
			CheckLogicView:    func(context.Context) error { return nil },
			CheckLogicPublish: func(context.Context) error { return nil },
			CheckLogicApprove: func(context.Context) error { return nil },
			RespondErr:        platformhttp.RespondError,
			DecodeJSON:        platformhttp.DecodeJSON,
		}
		if wired {
			deps.CheckFlagWrite = func(context.Context) error { return apperr.Forbidden("platform only") }
		}
		h := NewHTTP(deps)
		r := chi.NewRouter()
		r.Post("/tenants/{tenantId}/feature-flags/submit", h.SubmitFeatureFlagBundle)
		r.Post("/tenants/{tenantId}/feature-flags/revisions/{revisionId}/approve", h.ApproveFeatureFlagRevision)
		r.Post("/tenants/{tenantId}/feature-flags/revisions/{revisionId}/reject", h.RejectFeatureFlagRevision)
		r.Post("/tenants/{tenantId}/feature-flags/revisions/{revisionId}/request-live-restore", h.RequestFeatureFlagLiveRestore)
		r.Post("/platform/feature-flags/submit", h.SubmitPlatformFeatureFlagBundle)
		r.Post("/platform/feature-flags/revisions/{revisionId}/request-live-restore", h.RequestPlatformFeatureFlagLiveRestore)
		r.Get("/tenants/{tenantId}/feature-flags/revisions", h.ListFeatureFlagRevisions)
		for _, path := range []string{
			"/tenants/t1/feature-flags/submit",
			"/tenants/t1/feature-flags/revisions/rev-1/approve",
			"/tenants/t1/feature-flags/revisions/rev-1/reject",
			"/tenants/t1/feature-flags/revisions/rev-1/request-live-restore",
			"/platform/feature-flags/submit",
			"/platform/feature-flags/revisions/rev-1/request-live-restore",
		} {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{"flags":{"pos_returns":false}}`)))
			if rec.Code != http.StatusForbidden {
				t.Errorf("wired=%v POST %s: status=%d, want 403", wired, path, rec.Code)
			}
		}
		if ran {
			t.Fatalf("wired=%v: the flag service ran for a caller without the flag-write grant", wired)
		}
		// Reading the history stays open to whoever may view logic.
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tenants/t1/feature-flags/revisions", nil))
		if rec.Code != http.StatusOK {
			t.Errorf("wired=%v list: status=%d, want 200", wired, rec.Code)
		}
	}
}

type recordingFlagBundles struct {
	stubFlagBundleService
	ran *bool
}

func (s recordingFlagBundles) SubmitFlagBundle(context.Context, map[string]bool, string) (*coderevision.Revision, error) {
	*s.ran = true
	return &coderevision.Revision{ID: "rev"}, nil
}

func (s recordingFlagBundles) ApproveFlagBundleRevision(context.Context, string) (*coderevision.Revision, error) {
	*s.ran = true
	return &coderevision.Revision{ID: "rev"}, nil
}

func (s recordingFlagBundles) RejectFlagBundleRevision(context.Context, string, string) (*coderevision.Revision, error) {
	*s.ran = true
	return &coderevision.Revision{ID: "rev"}, nil
}

func (s recordingFlagBundles) RequestFlagBundleLiveRestore(context.Context, string, string) (*coderevision.Revision, error) {
	*s.ran = true
	return &coderevision.Revision{ID: "rev"}, nil
}
