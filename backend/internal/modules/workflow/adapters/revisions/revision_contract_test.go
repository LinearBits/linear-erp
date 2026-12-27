package revisions

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

var errRevisionRepoNotFound = errors.New("workflow: not found")

// recordingRevisionSvc records the reason or summary each action received and
// can be told to fail.
type recordingRevisionSvc struct {
	stubWorkflowRevisionSvc
	got     []string
	pending []coderevision.Revision
	err     error
}

func (s *recordingRevisionSvc) SubmitLogicForApproval(_ context.Context, key, summary string) (*coderevision.Revision, error) {
	s.got = append(s.got, "submit:"+summary)
	return &coderevision.Revision{ID: "rev-1", ResourceID: key}, s.err
}

func (s *recordingRevisionSvc) RejectLogicRevision(_ context.Context, _, id, reason string) (*coderevision.Revision, error) {
	s.got = append(s.got, "reject:"+reason)
	return &coderevision.Revision{ID: id}, s.err
}

func (s *recordingRevisionSvc) ListPendingLogicRevisions(context.Context) ([]coderevision.Revision, error) {
	return s.pending, s.err
}

func contractRouter(svc RevisionService) http.Handler {
	allow := func(context.Context) error { return nil }
	h := NewHTTP(HTTPDeps{
		Svc: svc, FlagBundles: stubFlagBundleService{},
		VerifyTenant:   func(*http.Request) error { return nil },
		CheckLogicView: allow, CheckLogicEdit: allow, CheckLogicPublish: allow, CheckLogicApprove: allow,
		CheckFlagWrite: allow, CheckWorkflowEdit: allow,
		RespondErr:  platformhttp.RespondError,
		DecodeJSON:  platformhttp.DecodeJSON,
		ErrNotFound: errRevisionRepoNotFound,
	})
	r := chi.NewRouter()
	r.Post("/logic/{logicKey}/submit", h.SubmitLogicForApproval)
	r.Post("/logic/{logicKey}/revisions/{revisionId}/approve", h.ApproveLogicRevision)
	r.Post("/logic/{logicKey}/revisions/{revisionId}/reject", h.RejectLogicRevision)
	r.Post("/logic/{logicKey}/revisions/{revisionId}/withdraw", h.WithdrawLogicRevision)
	r.Post("/logic/{logicKey}/revisions/{revisionId}/request-live-restore", h.RequestLogicLiveRestore)
	r.Get("/logic/revisions/pending", h.ListPendingLogicRevisions)
	r.Post("/workflows/{id}/submit", h.SubmitWorkflowForApproval)
	r.Post("/workflows/{id}/revisions/{revisionId}/reject", h.RejectWorkflowRevision)
	r.Post("/workflows/{id}/revisions/{revisionId}/request-live-restore", h.RequestWorkflowLiveRestore)
	r.Post("/feature-flags/submit", h.SubmitFeatureFlagBundle)
	r.Post("/feature-flags/revisions/{revisionId}/reject", h.RejectFeatureFlagRevision)
	r.Post("/platform/feature-flags/revisions/{revisionId}/request-live-restore", h.RequestPlatformFeatureFlagLiveRestore)
	return r
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// The body of every revision action is optional: only a reason or a change
// summary travels in it.
func TestRevisionActions_AcceptAMissingBody(t *testing.T) {
	router := contractRouter(&recordingRevisionSvc{})
	for _, path := range []string{
		"/logic/pricing.resolve/submit",
		"/logic/pricing.resolve/revisions/rev-1/approve",
		"/logic/pricing.resolve/revisions/rev-1/reject",
		"/logic/pricing.resolve/revisions/rev-1/withdraw",
		"/logic/pricing.resolve/revisions/rev-1/request-live-restore",
		"/workflows/wf-1/submit",
		"/workflows/wf-1/revisions/rev-1/reject",
		"/workflows/wf-1/revisions/rev-1/request-live-restore",
		"/feature-flags/submit",
		"/feature-flags/revisions/rev-1/reject",
		"/platform/feature-flags/revisions/rev-1/request-live-restore",
	} {
		for _, body := range []string{"", "  \n"} {
			if rec := do(router, http.MethodPost, path, body); rec.Code >= 300 {
				t.Errorf("POST %s with body %q: status=%d body=%s", path, body, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestRevisionActions_ReadTheBodyWhenThereIsOne(t *testing.T) {
	svc := &recordingRevisionSvc{}
	router := contractRouter(svc)

	do(router, http.MethodPost, "/logic/pricing.resolve/submit", `{"changeSummary":"tighten limits"}`)
	do(router, http.MethodPost, "/logic/pricing.resolve/revisions/rev-1/reject", `{"reason":"needs a second look"}`)
	if got := strings.Join(svc.got, "|"); got != "submit:tighten limits|reject:needs a second look" {
		t.Fatalf("got %q", got)
	}
	if rec := do(router, http.MethodPost, "/logic/pricing.resolve/submit", `{"changeSummary":`); rec.Code != http.StatusBadRequest {
		t.Fatalf("a malformed body must be a 400, got %d %s", rec.Code, rec.Body.String())
	}
	if len(svc.got) != 2 {
		t.Fatalf("a malformed request reached the service: %v", svc.got)
	}
}

func TestListPendingLogicRevisions_EmptyIsAnArray(t *testing.T) {
	rec := do(contractRouter(&recordingRevisionSvc{}), http.MethodGet, "/logic/revisions/pending", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"revisions":[]`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRevisionErrors_AreTypedClientErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		path       string
		wantStatus int
		wantInBody string
	}{
		{"bare not-found names the resource", errRevisionRepoNotFound, "/logic/pricing.resolve/revisions/rev-1/reject", http.StatusNotFound, "logic revision not found"},
		{"typed not-found keeps its message", apperr.NotFoundMsg("revision already withdrawn"), "/logic/pricing.resolve/revisions/rev-1/reject", http.StatusNotFound, "revision already withdrawn"},
		{"conflict", apperr.Conflict("revision number conflict, please retry"), "/logic/pricing.resolve/submit", http.StatusConflict, "revision number conflict"},
		{"validation", apperr.Validation("a revision is already pending approval for this resource"), "/logic/pricing.resolve/submit", http.StatusUnprocessableEntity, "already pending"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(contractRouter(&recordingRevisionSvc{err: tt.err}), http.MethodPost, tt.path, "")
			if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.wantInBody) {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

// A workflow revision endpoint ends in the workflow's steps being rewritten,
// so the right to publish or approve rules is not enough: the caller needs
// the workflow edit permission a save needs.
func TestWorkflowRevisionActions_NeedTheWorkflowEditPermission(t *testing.T) {
	allow := func(context.Context) error { return nil }
	for name, edit := range map[string]func(context.Context) error{
		"no workflow edit": func(context.Context) error { return apperr.Forbidden("no workflow edit") },
		"check not wired":  nil,
	} {
		h := NewHTTP(HTTPDeps{
			Svc: stubRevisionService{}, FlagBundles: stubFlagBundleService{},
			VerifyTenant:   func(*http.Request) error { return nil },
			CheckLogicView: allow, CheckLogicEdit: allow, CheckLogicPublish: allow, CheckLogicApprove: allow,
			CheckWorkflowEdit: edit,
			RespondErr:        platformhttp.RespondError,
			DecodeJSON:        platformhttp.DecodeJSON,
		})
		r := chi.NewRouter()
		r.Post("/workflows/{id}/submit", h.SubmitWorkflowForApproval)
		r.Post("/workflows/{id}/revisions/{revisionId}/approve", h.ApproveWorkflowRevision)
		r.Post("/workflows/{id}/revisions/{revisionId}/reject", h.RejectWorkflowRevision)
		r.Post("/workflows/{id}/revisions/{revisionId}/withdraw", h.WithdrawWorkflowRevision)
		r.Post("/workflows/{id}/revisions/{revisionId}/request-live-restore", h.RequestWorkflowLiveRestore)
		for _, path := range []string{"/workflows/wf-1/submit", "/workflows/wf-1/revisions/rev-1/approve",
			"/workflows/wf-1/revisions/rev-1/reject", "/workflows/wf-1/revisions/rev-1/withdraw",
			"/workflows/wf-1/revisions/rev-1/request-live-restore"} {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s, %s: status=%d, want 403", name, path, rec.Code)
			}
		}
	}
}
