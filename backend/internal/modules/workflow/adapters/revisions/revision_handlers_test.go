package revisions

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

type stubRevisionService struct{}

func (stubRevisionService) SubmitLogicForApproval(_ context.Context, logicKey, _ string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: "rev-1", ResourceID: logicKey}, nil
}
func (stubRevisionService) ApproveLogicRevision(_ context.Context, _, _ string) (any, error) {
	return nil, nil
}
func (stubRevisionService) WithdrawLogicRevision(_ context.Context, _, revisionID, reason string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: revisionID, Status: coderevision.StatusRejected, RejectionReason: reason}, nil
}

func (stubRevisionService) RejectLogicRevision(_ context.Context, _, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}
func (stubRevisionService) RollbackLogic(_ context.Context, _, _ string) (any, error) {
	return nil, nil
}
func (stubRevisionService) RequestLogicLiveRestore(_ context.Context, _, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}
func (stubRevisionService) ListPendingLogicRevisions(_ context.Context) ([]coderevision.Revision, error) {
	return nil, nil
}
func (stubRevisionService) SubmitWorkflowForApproval(_ context.Context, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}
func (stubRevisionService) ApproveWorkflowRevision(_ context.Context, _, _ string) (any, error) {
	return nil, nil
}
func (stubRevisionService) RejectWorkflowRevision(_ context.Context, _, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}
func (stubRevisionService) WithdrawWorkflowRevision(_ context.Context, _, revisionID, reason string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: revisionID, Status: coderevision.StatusRejected, RejectionReason: reason}, nil
}
func (stubRevisionService) RollbackWorkflow(_ context.Context, _, _ string, _ time.Time) (any, error) {
	return nil, nil
}
func (stubRevisionService) RequestWorkflowLiveRestore(_ context.Context, _, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}

var _ RevisionService = stubRevisionService{}

func testRevisionHTTP() *HTTP {
	return NewHTTP(HTTPDeps{
		Svc:               stubRevisionService{},
		VerifyTenant:      func(*http.Request) error { return nil },
		CheckLogicPublish: func(context.Context) error { return nil },
		CheckLogicApprove: func(context.Context) error { return nil },
		RespondErr:        platformhttp.RespondError,
		DecodeJSON:        platformhttp.DecodeJSON,
	})
}

func TestRevisionServiceInterface(t *testing.T) {
	var _ RevisionService = stubRevisionService{}
}

func TestSubmitLogicForApproval_routeRegistered(t *testing.T) {
	h := testRevisionHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/submit", h.SubmitLogicForApproval)

	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/demo/submit", bytes.NewBufferString(`{"changeSummary":"init"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatal("submit route not registered")
	}
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	rev, ok := env.Data["revision"].(map[string]any)
	if !ok || rev["id"] != "rev-1" {
		t.Fatalf("unexpected revision payload: %#v", env.Data)
	}
}

func TestRevisionHandlersCoverage_ApproveRouteRegistered(t *testing.T) {
	h := testRevisionHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/approve", h.ApproveLogicRevision)

	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/demo/revisions/rev-1/approve", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("tenantId", "tenant-1")
	rctx.URLParams.Add("logicKey", "demo")
	rctx.URLParams.Add("revisionId", "rev-1")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatal("approve revision route not registered")
	}
}
