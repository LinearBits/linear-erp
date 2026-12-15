package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The ledger holds whole minor units of the company currency: asset journals
// round to its decimals, not to cents.

func TestAcquireAsset_KeepsAThreeDecimalCost(t *testing.T) {
	svc, fin, port, ctx := assetTestService(t, map[string]any{"name": "Till", "status": "draft", "purchase_cost": 1.255})
	if _, err := port.Update(ctx, "Company", "c1", map[string]any{"currency": "KWD"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AcquireAsset(ctx, AcquireAssetRequest{ID: "asset-1"}); err != nil {
		t.Fatal(err)
	}
	if got := fin.requests[0].Lines[0].Debit; got != 1.255 {
		t.Fatalf("capitalised at %v, want 1.255 KWD", got)
	}
	if stored, _ := port.Get(ctx, "FixedAsset", "asset-1"); stored["current_value"] != 1.255 {
		t.Fatalf("book value = %v, want 1.255", stored["current_value"])
	}
}

func TestPostDepreciationEntry_PostsWholeYen(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc, fin, port := newPostingTestService(t, time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), "active")
	if _, err := port.Update(ctx, "Company", "c1", map[string]any{"currency": "JPY"}); err != nil {
		t.Fatal(err)
	}
	if _, err := port.Update(ctx, "FixedAsset", "asset-1", map[string]any{"purchase_cost": 1000.0, "current_value": 1000.0}); err != nil {
		t.Fatal(err)
	}
	var total float64
	for _, want := range []float64{333, 334, 333} {
		out, err := svc.PostDepreciationEntry(ctx, "sch-1")
		if err != nil {
			t.Fatal(err)
		}
		if out["amount"] != want {
			t.Fatalf("posted %v, want %v yen", out["amount"], want)
		}
		total += want
	}
	for _, req := range fin.requests {
		for _, line := range req.Lines {
			if amount := line.Debit + line.Credit; amount != float64(int64(amount)) {
				t.Fatalf("journal line %v is not whole yen", amount)
			}
		}
	}
	if total != 1000 {
		t.Fatalf("depreciated %v, want the whole 1000", total)
	}
}
