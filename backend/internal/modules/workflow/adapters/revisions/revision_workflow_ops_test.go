package revisions

// GAP-145: increase workflow revision handler test coverage to above 50%.
// Covers: SubmitWorkflowForApproval, ApproveWorkflowRevision, RejectWorkflowRevision,
//         RestoreWorkflowDraftRevision, RequestWorkflowLiveRestore,
//         RequestLogicLiveRestore, ListPendingLogicRevisions.

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// --- workflow revision stub ---

type stubWorkflowRevisionSvc struct{}

func (stubWorkflowRevisionSvc) SubmitLogicForApproval(_ context.Context, logicKey, _ string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: "rev-1", ResourceID: logicKey}, nil
}
func (stubWorkflowRevisionSvc) ApproveLogicRevision(_ context.Context, _, revID string) (any, error) {
	return map[string]any{"revisionId": revID, "status": "approved"}, nil
}
func (stubWorkflowRevisionSvc) WithdrawLogicRevision(_ context.Context, _, revisionID, reason string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: revisionID, Status: coderevision.StatusRejected, RejectionReason: reason}, nil
}

func (stubWorkflowRevisionSvc) RejectLogicRevision(_ context.Context, _, revID, reason string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: revID, Status: "rejected", RejectionReason: reason}, nil
}
func (stubWorkflowRevisionSvc) RollbackLogic(_ context.Context, _, revID string) (any, error) {
	return map[string]any{"revisionId": revID, "restored": true}, nil
}
func (stubWorkflowRevisionSvc) RequestLogicLiveRestore(_ context.Context, logicKey, revID, _ string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: revID, ResourceID: logicKey, Status: "pending"}, nil
}
func (stubWorkflowRevisionSvc) ListPendingLogicRevisions(_ context.Context) ([]coderevision.Revision, error) {
	return []coderevision.Revision{{ID: "rev-pending", Status: "pending"}}, nil
}
func (stubWorkflowRevisionSvc) SubmitWorkflowForApproval(_ context.Context, id, _ string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: "wf-rev-1", ResourceID: id, Status: "pending"}, nil
}
func (stubWorkflowRevisionSvc) ApproveWorkflowRevision(_ context.Context, id, revID string) (any, error) {
	return map[string]any{"workflowId": id, "revisionId": revID, "status": "approved"}, nil
}
func (stubWorkflowRevisionSvc) RejectWorkflowRevision(_ context.Context, _, revID, reason string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: revID, Status: "rejected", RejectionReason: reason}, nil
}
func (stubWorkflowRevisionSvc) WithdrawWorkflowRevision(_ context.Context, _, revisionID, reason string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: revisionID, Status: coderevision.StatusRejected, RejectionReason: reason}, nil
}
func (stubWorkflowRevisionSvc) RollbackWorkflow(_ context.Context, _, revID string, _ time.Time) (any, error) {
	return map[string]any{"revisionId": revID, "restored": true}, nil
}
func (stubWorkflowRevisionSvc) RequestWorkflowLiveRestore(_ context.Context, id, revID, _ string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: revID, ResourceID: id, Status: "pending"}, nil
}

var _ RevisionService = stubWorkflowRevisionSvc{}

func testWorkflowRevisionHTTP() *HTTP {
	return NewHTTP(HTTPDeps{
		Svc:               stubWorkflowRevisionSvc{},
		VerifyTenant:      func(*http.Request) error { return nil },
		CheckLogicPublish: func(context.Context) error { return nil },
		CheckLogicApprove: func(context.Context) error { return nil },
		CheckLogicView:    func(context.Context) error { return nil },
		CheckLogicEdit:    func(context.Context) error { return nil },
		CheckWorkflowEdit: func(context.Context) error { return nil },
		RespondErr:        platformhttp.RespondError,
		DecodeJSON:        platformhttp.DecodeJSON,
	})
}

func chiReq(method, path string, body []byte, params map[string]string) *http.Request {
	var req *http.Request
	if len(body) > 0 {
		req = httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if len(params) > 0 {
		rctx := chi.NewRouteContext()
		for k, v := range params {
			rctx.URLParams.Add(k, v)
		}
		req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	}
	return req
}

func TestSubmitWorkflowForApproval_HTTP(t *testing.T) {
	h := testWorkflowRevisionHTTP()
	rec := httptest.NewRecorder()
	body := []byte(`{"changeSummary":"initial release"}`)
	req := chiReq(http.MethodPost, "/tenants/t1/workflows/wf-1/submit", body, map[string]string{"id": "wf-1"})
	h.SubmitWorkflowForApproval(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestApproveWorkflowRevision_HTTP(t *testing.T) {
	h := testWorkflowRevisionHTTP()
	rec := httptest.NewRecorder()
	req := chiReq(http.MethodPost, "/tenants/t1/workflows/wf-1/revisions/rev-1/approve", nil, map[string]string{
		"id":         "wf-1",
		"revisionId": "rev-1",
	})
	h.ApproveWorkflowRevision(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRejectWorkflowRevision_HTTP(t *testing.T) {
	h := testWorkflowRevisionHTTP()
	rec := httptest.NewRecorder()
	body := []byte(`{"reason":"needs rework"}`)
	req := chiReq(http.MethodPost, "/tenants/t1/workflows/wf-1/revisions/rev-1/reject", body, map[string]string{
		"id":         "wf-1",
		"revisionId": "rev-1",
	})
	h.RejectWorkflowRevision(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestWithdrawWorkflowRevision_HTTP(t *testing.T) {
	h := testWorkflowRevisionHTTP()
	rec := httptest.NewRecorder()
	req := chiReq(http.MethodPost, "/tenants/t1/workflows/wf-1/revisions/rev-1/withdraw", nil, map[string]string{
		"id":         "wf-1",
		"revisionId": "rev-1",
	})
	h.WithdrawWorkflowRevision(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"status":"rejected"`)) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRestoreWorkflowDraftRevision_HTTP(t *testing.T) {
	h := testWorkflowRevisionHTTP()
	rec := httptest.NewRecorder()
	body := []byte(`{"version":"2026-10-05T10:00:00.123456Z"}`)
	req := chiReq(http.MethodPost, "/tenants/t1/workflows/wf-1/revisions/rev-1/restore-draft", body, map[string]string{
		"id":         "wf-1",
		"revisionId": "rev-1",
	})
	h.RestoreWorkflowDraftRevision(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// restoreRecorder records what a restore-draft passes to the service and
// answers with err.
type restoreRecorder struct {
	stubWorkflowRevisionSvc
	calls   int
	version time.Time
	err     error
}

func (s *restoreRecorder) RollbackWorkflow(_ context.Context, _, revID string, version time.Time) (any, error) {
	s.calls++
	s.version = version
	if s.err != nil {
		return nil, s.err
	}
	return map[string]any{"revisionId": revID}, nil
}

func restoreDraftHTTP(svc RevisionService, workflowEdit, logicEdit error) *HTTP {
	return NewHTTP(HTTPDeps{
		Svc:               svc,
		VerifyTenant:      func(*http.Request) error { return nil },
		CheckLogicEdit:    func(context.Context) error { return logicEdit },
		CheckWorkflowEdit: func(context.Context) error { return workflowEdit },
		RespondErr:        platformhttp.RespondError,
		ErrNotFound:       errBareNotFound,
	})
}

var errBareNotFound = errors.New("not found")

func restoreDraft(h *HTTP, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := chiReq(http.MethodPost, "/tenants/t1/workflows/wf-1/revisions/rev-1/restore-draft", []byte(body),
		map[string]string{"id": "wf-1", "revisionId": "rev-1"})
	h.RestoreWorkflowDraftRevision(rec, req)
	return rec
}

// A restore overwrites the draft, so like a save it must say which version it
// replaces; without one nothing is written.
func TestRestoreWorkflowDraftRevision_RequiresTheVersionItIsBasedOn(t *testing.T) {
	for name, body := range map[string]string{"no body": "", "empty object": `{}`, "null version": `{"version":null}`} {
		t.Run(name, func(t *testing.T) {
			svc := &restoreRecorder{}
			rec := restoreDraft(restoreDraftHTTP(svc, nil, nil), body)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "version is required") {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if svc.calls != 0 {
				t.Fatal("the draft was overwritten without a version")
			}
		})
	}

	svc := &restoreRecorder{}
	rec := restoreDraft(restoreDraftHTTP(svc, nil, nil), `{"version":"2026-10-05T10:00:00.123456Z"}`)
	want := time.Date(2026, 10, 5, 10, 0, 0, 123456000, time.UTC)
	if rec.Code != http.StatusOK || svc.calls != 1 || !svc.version.Equal(want) {
		t.Fatalf("status=%d calls=%d version=%s body=%s", rec.Code, svc.calls, svc.version, rec.Body.String())
	}
}

func TestRestoreWorkflowDraftRevision_ReportsConflictAndMissingRevision(t *testing.T) {
	const body = `{"version":"2026-10-05T10:00:00Z"}`
	conflict := apperr.Conflict("workflow was updated by another session").
		WithDetails(map[string]any{"version": "2026-10-05T11:00:00Z", "updatedBy": "user-2"})
	rec := restoreDraft(restoreDraftHTTP(&restoreRecorder{err: conflict}, nil, nil), body)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"updatedBy":"user-2"`) {
		t.Fatalf("a stale restore must answer 409 with the current version: status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = restoreDraft(restoreDraftHTTP(&restoreRecorder{err: errBareNotFound}, nil, nil), body)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "workflow revision not found") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// Restoring a draft writes the workflow, so it is the workflow edit permission
// that counts: the logic edit permission neither grants nor blocks it.
func TestRestoreWorkflowDraftRevision_TakesTheWorkflowEditPermission(t *testing.T) {
	const body = `{"version":"2026-10-05T10:00:00Z"}`
	denied := apperr.Forbidden("no")

	svc := &restoreRecorder{}
	rec := restoreDraft(restoreDraftHTTP(svc, denied, nil), body)
	if rec.Code != http.StatusForbidden || svc.calls != 0 {
		t.Fatalf("logic edit alone must not restore a workflow: status=%d calls=%d", rec.Code, svc.calls)
	}

	svc = &restoreRecorder{}
	rec = restoreDraft(restoreDraftHTTP(svc, nil, denied), body)
	if rec.Code != http.StatusOK || svc.calls != 1 {
		t.Fatalf("workflow edit must be enough: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRequestWorkflowLiveRestore_HTTP(t *testing.T) {
	h := testWorkflowRevisionHTTP()
	rec := httptest.NewRecorder()
	body := []byte(`{"changeSummary":"restore to live"}`)
	req := chiReq(http.MethodPost, "/tenants/t1/workflows/wf-1/revisions/rev-1/request-live-restore", body, map[string]string{
		"id":         "wf-1",
		"revisionId": "rev-1",
	})
	h.RequestWorkflowLiveRestore(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRequestLogicLiveRestore_HTTP(t *testing.T) {
	h := testWorkflowRevisionHTTP()
	rec := httptest.NewRecorder()
	body := []byte(`{"changeSummary":"restore logic to live"}`)
	req := chiReq(http.MethodPost, "/tenants/t1/logic/demo/revisions/rev-1/request-live-restore", body, map[string]string{
		"logicKey":   "demo",
		"revisionId": "rev-1",
	})
	h.RequestLogicLiveRestore(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestListPendingLogicRevisions_HTTP(t *testing.T) {
	h := testWorkflowRevisionHTTP()
	rec := httptest.NewRecorder()
	req := chiReq(http.MethodGet, "/tenants/t1/logic/revisions/pending", nil, nil)
	h.ListPendingLogicRevisions(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// --- via chi router to validate full route wiring ---

func TestWorkflowRevisionRoutes_ViaRouter(t *testing.T) {
	h := testWorkflowRevisionHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/workflows/{id}/submit", h.SubmitWorkflowForApproval)
	r.Post("/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/approve", h.ApproveWorkflowRevision)
	r.Post("/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/reject", h.RejectWorkflowRevision)
	r.Post("/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/restore-draft", h.RestoreWorkflowDraftRevision)
	r.Post("/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/request-live-restore", h.RequestWorkflowLiveRestore)
	r.Get("/tenants/{tenantId}/logic/revisions/pending", h.ListPendingLogicRevisions)

	cases := []struct {
		method string
		path   string
		body   string
		want   int
	}{
		{http.MethodPost, "/tenants/t1/workflows/wf-1/submit", `{"changeSummary":"v2"}`, http.StatusCreated},
		{http.MethodPost, "/tenants/t1/workflows/wf-1/revisions/rev-2/approve", "", http.StatusOK},
		{http.MethodPost, "/tenants/t1/workflows/wf-1/revisions/rev-3/reject", `{"reason":"nope"}`, http.StatusOK},
		{http.MethodPost, "/tenants/t1/workflows/wf-1/revisions/rev-4/restore-draft", `{"version":"2026-10-05T10:00:00Z"}`, http.StatusOK},
		{http.MethodPost, "/tenants/t1/workflows/wf-1/revisions/rev-5/request-live-restore", `{"changeSummary":"go live"}`, http.StatusCreated},
		{http.MethodGet, "/tenants/t1/logic/revisions/pending", "", http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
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
				t.Fatalf("route not found: %s %s", tc.method, tc.path)
			}
			if rec.Code != tc.want {
				t.Fatalf("want %d got %d body=%s", tc.want, rec.Code, rec.Body.String())
			}
		})
	}
}
