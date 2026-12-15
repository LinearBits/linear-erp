package service

import "testing"

func TestDisposeAsset_RefusesADateBeforePostedDepreciation(t *testing.T) {
	svc, fin, port, ctx := assetTestService(t, map[string]any{"name": "Van", "status": "active", "purchase_cost": 1200.0, "current_value": 900.0})
	for i, period := range []string{"2026-04", "2026-05", "2026-06"} {
		if _, err := port.Create(ctx, "DepreciationEntry", map[string]any{
			"id": "dep-" + period, "tenant_id": "t1", "company_id": "c1", "asset_id": "asset-1",
			"status": "posted", "amount": 100.0, "period_label": period, "entry_date": period + "-28",
		}); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
	if _, err := svc.DisposeAsset(ctx, DisposeAssetRequest{ID: "asset-1", Proceeds: 500, DisposalDate: "2026-03-15"}); err == nil {
		t.Fatal("a disposal dated before posted depreciation months was accepted")
	}
	if len(fin.requests) != 0 {
		t.Fatalf("refused disposal posted %d journal(s)", len(fin.requests))
	}
	if stored, _ := port.Get(ctx, "FixedAsset", "asset-1"); stored["status"] != "active" {
		t.Fatalf("asset = %+v", stored)
	}

	out, err := svc.DisposeAsset(ctx, DisposeAssetRequest{ID: "asset-1", Proceeds: 500, DisposalDate: "2026-06-20"})
	if err != nil {
		t.Fatalf("disposal in the last depreciated month: %v", err)
	}
	// Book value 1200 - 300 = 900; sold for 500.
	if out["gain_loss"] != -400.0 {
		t.Fatalf("gain_loss = %v, want -400", out["gain_loss"])
	}
}
