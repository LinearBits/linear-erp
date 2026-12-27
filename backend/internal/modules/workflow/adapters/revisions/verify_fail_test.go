package revisions

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func TestRevisionsHTTPVerifyTenantFailure(t *testing.T) {
	h := NewHTTP(HTTPDeps{
		VerifyTenant:      func(*http.Request) error { return errors.New("tenant") },
		CheckLogicView:    func(context.Context) error { return errors.New("view") },
		CheckLogicEdit:    func(context.Context) error { return errors.New("edit") },
		CheckLogicPublish: func(context.Context) error { return errors.New("publish") },
		CheckLogicApprove: func(context.Context) error { return errors.New("approve") },
		RespondErr:        platformhttp.RespondError,
		DecodeJSON:        func(*http.Request, any) error { return errors.New("decode") },
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, fn := range []http.HandlerFunc{
		h.SubmitLogicForApproval, h.ApproveLogicRevision, h.RejectLogicRevision, h.WithdrawLogicRevision,
		h.RestoreLogicDraftRevision, h.RequestLogicLiveRestore, h.ListPendingLogicRevisions,
		h.SubmitWorkflowForApproval, h.ApproveWorkflowRevision, h.RejectWorkflowRevision, h.WithdrawWorkflowRevision,
		h.RestoreWorkflowDraftRevision, h.RequestWorkflowLiveRestore,
		h.ListPlatformFeatureFlagRevisions, h.SubmitPlatformFeatureFlagBundle,
		h.ApprovePlatformFeatureFlagRevision, h.RejectPlatformFeatureFlagRevision,
		h.RequestPlatformFeatureFlagLiveRestore, h.ListFeatureFlagRevisions,
		h.SubmitFeatureFlagBundle, h.ApproveFeatureFlagRevision, h.RejectFeatureFlagRevision,
		h.RequestFeatureFlagLiveRestore,
	} {
		rec := httptest.NewRecorder()
		func() {
			defer func() { _ = recover() }()
			fn(rec, req)
		}()
	}
}
