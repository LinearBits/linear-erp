package service

import (
	"context"
	"math"
	"testing"
	"time"

	assetstypes "github.com/LinearBits/linear-erp/internal/modules/assets/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type fakeFinancePost struct {
	plugincaps.FinancePostPort
	requests []plugincaps.JournalEntryRequest
}

func (f *fakeFinancePost) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	f.requests = append(f.requests, req)
	return plugincaps.JournalPostResult{Posted: true, EntryID: "j-" + req.DedupeKey}, nil
}

type passTx struct{}

func (passTx) WithTx(ctx context.Context, fn db.TxFunc) error { return fn(ctx, nil) }
func (passTx) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, nil)
}

func assetTestService(t *testing.T, asset map[string]any, depreciation ...float64) (*Service, *fakeFinancePost, plugincaps.CRUDPort, context.Context) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	asset["id"], asset["tenant_id"], asset["company_id"] = "asset-1", "t1", "c1"
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	mock.Seed("FixedAsset", asset)
	for i, amt := range depreciation {
		mock.Seed("DepreciationEntry", map[string]any{"id": "dep-" + string(rune('a'+i)), "tenant_id": "t1", "company_id": "c1",
			"asset_id": "asset-1", "amount": amt, "status": "posted"})
	}
	fin := &fakeFinancePost{}
	port := crud.NewCRUDPort(mock)
	svc := &Service{crud: port, finance: fin, txMgr: passTx{},
		now: func() time.Time { return time.Date(2026, 9, 20, 10, 0, 0, 0, time.UTC) }}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	return svc, fin, port, ctx
}

func netByAccount(lines []plugincaps.JournalLine) map[string]float64 {
	out := map[string]float64{}
	var sum float64
	for _, l := range lines {
		out[l.AccountID] += l.Debit - l.Credit
		sum += l.Debit - l.Credit
	}
	out["__balance"] = math.Round(sum*100) / 100
	return out
}

func TestAcquireAsset_CapitalisesAtCost(t *testing.T) {
	for _, method := range []string{"", "bank"} {
		t.Run("method "+method, func(t *testing.T) {
			svc, fin, port, ctx := assetTestService(t, map[string]any{"name": "Forklift", "status": "draft", "purchase_cost": 1200.0, "purchase_date": "2026-09-01"})
			out, err := svc.AcquireAsset(ctx, AcquireAssetRequest{ID: "asset-1", PaymentMethod: method})
			if err != nil {
				t.Fatal(err)
			}
			if len(fin.requests) != 1 {
				t.Fatalf("journals = %d", len(fin.requests))
			}
			req := fin.requests[0]
			net := netByAccount(req.Lines)
			if net["fixed_asset"] != 1200 || net["bank"] != -1200 || net["__balance"] != 0 || req.Date.Format("2006-01-02") != "2026-09-01" {
				t.Fatalf("journal = %+v", req)
			}
			stored, _ := port.Get(ctx, "FixedAsset", "asset-1")
			if stored["status"] != "active" || stored["current_value"] != 1200.0 || out["journal_id"] == nil {
				t.Fatalf("asset = %+v", stored)
			}
			// Acquiring again posts nothing more.
			if _, err := svc.AcquireAsset(ctx, AcquireAssetRequest{ID: "asset-1"}); err != nil || len(fin.requests) != 1 {
				t.Fatalf("second acquire: %v, journals %d", err, len(fin.requests))
			}
		})
	}
}

func TestAcquireAsset_Refusals(t *testing.T) {
	cases := []struct {
		name  string
		asset map[string]any
		req   AcquireAssetRequest
	}{
		{"no cost", map[string]any{"status": "draft"}, AcquireAssetRequest{ID: "asset-1"}},
		{"disposed", map[string]any{"status": "disposed", "purchase_cost": 10.0}, AcquireAssetRequest{ID: "asset-1"}},
		{"bad method", map[string]any{"status": "draft", "purchase_cost": 10.0}, AcquireAssetRequest{ID: "asset-1", PaymentMethod: "cash"}},
		{"on credit", map[string]any{"status": "draft", "purchase_cost": 10.0}, AcquireAssetRequest{ID: "asset-1", PaymentMethod: "credit"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, fin, _, ctx := assetTestService(t, c.asset)
			if _, err := svc.AcquireAsset(ctx, c.req); err == nil || !apperr.IsBadRequest(err) || len(fin.requests) != 0 {
				t.Fatalf("err = %v, journals %d", err, len(fin.requests))
			}
		})
	}
}

func TestDisposeAsset_BooksGainOrLoss(t *testing.T) {
	cases := []struct {
		name      string
		proceeds  float64
		wantGain  float64
		wantLines map[string]float64
	}{
		// cost 1200, depreciation 300 + 200 = 500, book value 700
		{"sold at a gain", 900, 200, map[string]float64{"accumulated_depreciation": 500, "bank": 900, "fixed_asset": -1200, "asset_disposal_gain_loss": -200}},
		{"sold at a loss", 400, -300, map[string]float64{"accumulated_depreciation": 500, "bank": 400, "fixed_asset": -1200, "asset_disposal_gain_loss": 300}},
		{"sold at book value", 700, 0, map[string]float64{"accumulated_depreciation": 500, "bank": 700, "fixed_asset": -1200}},
		{"scrapped", 0, -700, map[string]float64{"accumulated_depreciation": 500, "fixed_asset": -1200, "asset_disposal_gain_loss": 700}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, fin, port, ctx := assetTestService(t, map[string]any{"name": "Forklift", "status": "active", "purchase_cost": 1200.0, "current_value": 700.0}, 300, 200)
			out, err := svc.DisposeAsset(ctx, DisposeAssetRequest{ID: "asset-1", Proceeds: c.proceeds, Reason: "sold", DisposalDate: "2026-09-15"})
			if err != nil {
				t.Fatal(err)
			}
			net := netByAccount(fin.requests[0].Lines)
			if net["__balance"] != 0 {
				t.Fatalf("unbalanced: %+v", fin.requests[0].Lines)
			}
			delete(net, "__balance")
			for acc, want := range c.wantLines {
				if net[acc] != want {
					t.Fatalf("%s = %v, want %v (%+v)", acc, net[acc], want, net)
				}
			}
			if len(net) != len(c.wantLines) || out["gain_loss"] != c.wantGain {
				t.Fatalf("lines %+v gain %v", net, out["gain_loss"])
			}
			stored, _ := port.Get(ctx, "FixedAsset", "asset-1")
			if stored["status"] != "disposed" || stored["current_value"] != 0 || stored["disposal_proceeds"] != c.proceeds {
				t.Fatalf("asset = %+v", stored)
			}
			if _, err := svc.DisposeAsset(ctx, DisposeAssetRequest{ID: "asset-1", Proceeds: c.proceeds}); err != nil || len(fin.requests) != 1 {
				t.Fatalf("second disposal: %v, journals %d", err, len(fin.requests))
			}
		})
	}
}

func TestDisposeAsset_Refusals(t *testing.T) {
	svc, fin, _, ctx := assetTestService(t, map[string]any{"status": "draft", "purchase_cost": 10.0})
	if _, err := svc.DisposeAsset(ctx, DisposeAssetRequest{ID: "asset-1"}); err == nil || len(fin.requests) != 0 {
		t.Fatalf("a draft asset cannot be disposed: %v", err)
	}
	svc, _, _, ctx = assetTestService(t, map[string]any{"status": "active", "purchase_cost": 10.0})
	if _, err := svc.DisposeAsset(ctx, DisposeAssetRequest{ID: "asset-1", Proceeds: -1}); err == nil {
		t.Fatal("negative proceeds must be refused")
	}
	if _, err := svc.DisposeAsset(ctx, DisposeAssetRequest{ID: "asset-1", DisposalDate: "2026-09-21"}); err == nil {
		t.Fatal("future disposal date must be refused")
	}
	svc, fin, port, ctx := assetTestService(t, map[string]any{"status": "active", "purchase_cost": 10.0})
	if _, err := port.Create(ctx, "DepreciationEntry", map[string]any{
		"id": "invalid-entry", "tenant_id": "t1", "company_id": "c1", "asset_id": "asset-1",
		"status": "posted", "amount": "NaN",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DisposeAsset(ctx, DisposeAssetRequest{ID: "asset-1"}); err == nil || len(fin.requests) != 0 {
		t.Fatalf("invalid posted depreciation reached disposal journal: err=%v journals=%d", err, len(fin.requests))
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := assetstypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}
