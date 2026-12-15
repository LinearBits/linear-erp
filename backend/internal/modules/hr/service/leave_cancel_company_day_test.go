package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Half past midnight in Cairo on 3 March is still 2 March in UTC. Leave that
// starts on the 3rd has started for the company and can no longer be cancelled.
func TestCancelLeaveRequest_StartedLeaveByTheCompanysDay(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "approved", day(2030, 3, 3), day(2030, 3, 4))
	repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "currency": "EGP", "timezone": "Africa/Cairo"})
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Registry: registry, TxMgr: testTxManager{},
		Clock: pluginkit.FixedClock{Fixed: time.Date(2030, 3, 2, 22, 30, 0, 0, time.UTC)},
	}))

	if _, err := svc.CancelLeaveRequest(ctx, types.CancelLeaveRequest{ID: "lr1"}); err == nil {
		t.Fatal("leave that started today in the company's timezone was cancelled")
	}
}

// Half past midnight in Cairo on 3 March: a leaver created or moved without a
// termination date left on the company's 3 March, not UTC's 2 March.
func TestFillTerminationDate_UsesTheCompanysDay(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "approved", day(2030, 3, 3), day(2030, 3, 4))
	repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "currency": "EGP", "timezone": "Africa/Cairo"})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), TxMgr: testTxManager{},
		Clock: pluginkit.FixedClock{Fixed: time.Date(2030, 3, 2, 22, 30, 0, 0, time.UTC)},
	})).(*DefaultService)
	created := map[string]any{"employment_status": "resigned"}
	if err := svc.fillTerminationDate(ctx, "", created); err != nil || created["termination_date"] != "2030-03-03" {
		t.Fatalf("create: termination_date = %v (%v)", created["termination_date"], err)
	}
	active := map[string]any{"employment_status": "active"}
	if err := svc.fillTerminationDate(ctx, "", active); err != nil || active["termination_date"] != nil {
		t.Fatalf("active: termination_date = %v (%v)", active["termination_date"], err)
	}
}
