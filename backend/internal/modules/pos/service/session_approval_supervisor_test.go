package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// actionAuthz grants each user exactly the pos actions listed for them.
type actionAuthz struct {
	authztest.DenyAll
	grants map[string]string
}

func (a actionAuthz) Authorize(_ context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: req.Resource == posSessionManageResource && a.grants[req.UserID] == req.Action}
}

// A supervisor holds pos:approve (not pos:admin) and may approve session
// exceptions; a manager's pos:admin still does; anyone else is refused.
func TestVerifySessionApproval_AcceptsPosApproveOrAdmin(t *testing.T) {
	approval.SetSigningSecret("pos-session-supervisor-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })

	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, actionAuthz{grants: map[string]string{
		"sup-1": plugincaps.ActionApprove,
		"mgr-1": plugincaps.ActionAdmin,
		"csh-2": plugincaps.ActionView,
	}})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg, TxMgr: testutil.NoOpTxManager{}}), testPOSRepo(testutil.NewMockEntityRepository())).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier"})

	for approver, wantOK := range map[string]bool{"sup-1": true, "mgr-1": true, "csh-2": false} {
		tok, err := approval.Issue(approver, "t1", "c1", openBinding, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		got, err := svc.verifySessionApproval(ctx, tok, "", openBinding)
		if wantOK && (err != nil || got != approver) {
			t.Errorf("%s: got (%q, %v), want approval", approver, got, err)
		}
		if !wantOK && err == nil {
			t.Errorf("%s: approval accepted without pos approve/admin", approver)
		}
	}
}
