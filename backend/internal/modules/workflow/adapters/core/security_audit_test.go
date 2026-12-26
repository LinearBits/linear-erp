package core

import (
	"context"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubWSService struct {
	Service
	wf *wftypes.Workflow
}

func (s stubWSService) GetWorkflow(context.Context, string) (*wftypes.Workflow, error) {
	return s.wf, nil
}

func TestWSAuthorizeChecksCompanyAccess(t *testing.T) {
	h := &HTTP{deps: HTTPDeps{
		Svc: stubWSService{wf: &wftypes.Workflow{ID: "wf-1", CompanyID: "c1"}},
		CheckViewByCtx: func(context.Context) error {
			return nil
		},
		CompanyAccess: func(_ context.Context, userID, companyID, tenantID string) (bool, error) {
			return userID == "u-ok" && companyID == "c1" && tenantID == "t1", nil
		},
	}}

	revokedCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-revoked", Role: "staff"})
	if _, refusal := h.wsAuthorize(revokedCtx, "wf-1", "c1", "staff"); refusal == nil || refusal.Code != "access_denied" {
		t.Fatalf("revoked user: got refusal=%+v, want access_denied", refusal)
	}

	okCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-ok", Role: "staff"})
	if _, refusal := h.wsAuthorize(okCtx, "wf-1", "c1", "staff"); refusal != nil {
		t.Fatalf("allowed user: unexpected refusal=%+v", refusal)
	}
}
