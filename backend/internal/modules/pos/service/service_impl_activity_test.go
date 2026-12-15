package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func activityTestService(t *testing.T) Service {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	deps := POSTestDeps(crud.NewCRUDPort(repo))
	deps.TxMgr = testutil.NoOpTxManager{}
	return NewService(deps, testPOSRepo(repo))
}

func TestDefaultService_RecordPosProductClick(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})
	svc := activityTestService(t)
	resp, err := svc.RecordPosProductClick(ctx, types.RecordPosProductClickRequest{ProductID: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	if resp == nil || !resp.Success {
		t.Fatalf("resp=%+v", resp)
	}
}
