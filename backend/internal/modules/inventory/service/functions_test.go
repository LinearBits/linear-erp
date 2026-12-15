package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestInventoryFunctions_GetInventoryHubStats(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	reg := functions.NewRegistry()

	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	svc := NewService(inventoryTestDepsWith(repo, events.NewBus(), testutil.NoOpTxManager{}))
	RegisterFunctions(reg, svc)

	payload, _ := json.Marshal(map[string]any{})
	got, err := reg.Dispatch(ctx, "getInventoryHubStats", payload)
	if err != nil {
		t.Fatal(err)
	}
	res := got.(*types.GetInventoryHubStatsResponse)
	if res.TotalProducts != 0 {
		t.Fatal("expected zero products")
	}
	if !res.StatsIncomplete {
		t.Fatal("expected StatsIncomplete when read pool is nil")
	}
}
