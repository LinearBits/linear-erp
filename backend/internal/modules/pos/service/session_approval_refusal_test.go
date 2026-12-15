package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A refused session approval says why: a replay and an approval for another
// register each get a message the cashier can act on.
func TestVerifySessionApproval_RefusalMessages(t *testing.T) {
	approval.SetSigningSecret("pos-session-refusal-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })

	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, approverAuthz{allowed: "mgr-1"})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg, TxMgr: testutil.NoOpTxManager{}}), testPOSRepo(testutil.NewMockEntityRepository())).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier"})
	mint := func(b approval.Binding) string {
		tok, err := approval.Issue("mgr-1", "t1", "c1", b, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}

	used := mint(openBinding)
	if _, err := svc.verifySessionApproval(ctx, used, "", openBinding); err != nil {
		t.Fatalf("first use: %v", err)
	}
	for name, tc := range map[string]struct {
		token string
		want  string
	}{
		"other register": {mint(openSessionBinding("reg-2", 1500)), "different operation"},
		"replayed":       {used, "already been used"},
	} {
		_, err := svc.verifySessionApproval(ctx, tc.token, "", openBinding)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err=%v, want it to mention %q", name, err, tc.want)
		}
	}
}
