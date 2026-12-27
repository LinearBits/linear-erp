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

type stubPromotionRevisionService struct{}

func (stubPromotionRevisionService) SubmitLogicForApproval(_ context.Context, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}

func (stubPromotionRevisionService) ApproveLogicRevision(_ context.Context, logicKey, revisionID string) (any, error) {
	return map[string]any{"logicKey": logicKey, "revisionId": revisionID, "status": "approved"}, nil
}

func (stubPromotionRevisionService) WithdrawLogicRevision(_ context.Context, _, revisionID, reason string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: revisionID, Status: coderevision.StatusRejected, RejectionReason: reason}, nil
}

func (stubPromotionRevisionService) RejectLogicRevision(_ context.Context, logicKey, revisionID, reason string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: revisionID, ResourceID: logicKey, Status: "rejected", RejectionReason: reason}, nil
}

func (stubPromotionRevisionService) RollbackLogic(_ context.Context, logicKey, revisionID string) (any, error) {
	return map[string]any{"logicKey": logicKey, "revisionId": revisionID, "restored": true}, nil
}

func (stubPromotionRevisionService) RequestLogicLiveRestore(_ context.Context, _, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}

func (stubPromotionRevisionService) ListPendingLogicRevisions(_ context.Context) ([]coderevision.Revision, error) {
	return nil, nil
}

func (stubPromotionRevisionService) SubmitWorkflowForApproval(_ context.Context, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}

func (stubPromotionRevisionService) ApproveWorkflowRevision(_ context.Context, _, _ string) (any, error) {
	return nil, nil
}

func (stubPromotionRevisionService) RejectWorkflowRevision(_ context.Context, _, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}

func (stubPromotionRevisionService) WithdrawWorkflowRevision(_ context.Context, _, revisionID, reason string) (*coderevision.Revision, error) {
	return &coderevision.Revision{ID: revisionID, Status: coderevision.StatusRejected, RejectionReason: reason}, nil
}

func (stubPromotionRevisionService) RollbackWorkflow(_ context.Context, _, _ string, _ time.Time) (any, error) {
	return nil, nil
}

func (stubPromotionRevisionService) RequestWorkflowLiveRestore(_ context.Context, _, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}

var _ RevisionService = stubPromotionRevisionService{}

func testPromotionRevisionHTTP() *HTTP {
	return NewHTTP(HTTPDeps{
		Svc:               stubPromotionRevisionService{},
		VerifyTenant:      func(*http.Request) error { return nil },
		CheckLogicApprove: func(context.Context) error { return nil },
		CheckLogicEdit:    func(context.Context) error { return nil },
		RespondErr:        platformhttp.RespondError,
		DecodeJSON:        platformhttp.DecodeJSON,
	})
}

func TestApproveLogicRevision_HTTP(t *testing.T) {
	h := testPromotionRevisionHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/approve", h.ApproveLogicRevision)

	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/demo/revisions/rev-1/approve", nil)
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
	if env.Data["status"] != "approved" {
		t.Fatalf("unexpected payload: %#v", env.Data)
	}
}

func TestRejectLogicRevision_HTTP(t *testing.T) {
	h := testPromotionRevisionHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/reject", h.RejectLogicRevision)

	body := bytes.NewBufferString(`{"reason":"needs changes"}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/demo/revisions/rev-2/reject", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestWithdrawLogicRevision_HTTP(t *testing.T) {
	h := testPromotionRevisionHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/withdraw", h.WithdrawLogicRevision)

	body := bytes.NewBufferString(`{"reason":"not ready"}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/demo/revisions/rev-4/withdraw", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"rejectionReason":"not ready"`)) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRestoreLogicDraftRevision_HTTP(t *testing.T) {
	h := testPromotionRevisionHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/restore-draft", h.RestoreLogicDraftRevision)

	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/demo/revisions/rev-3/restore-draft", nil)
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
	if env.Data["restored"] != true {
		t.Fatalf("unexpected rollback payload: %#v", env.Data)
	}
}
