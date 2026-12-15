package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
)

func TestProbeVariantAdjust(t *testing.T) {
	svc, repo, _ := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true}})
	repo.Seed("ProductVariant", map[string]any{"id": "v1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "name": "M"})
	_, err := svc.AdjustStock(adjustmentCtx("u1"), types.AdjustStockRequest{
		ID: "adj-v", ProductID: "p1", VariantID: "v1", WarehouseID: "w1", AdjustmentType: "receive", Quantity: 5, Reason: "t",
	})
	t.Logf("err=%v", err)
}
