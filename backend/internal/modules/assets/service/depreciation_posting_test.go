package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestComputeMonthlyCharge(t *testing.T) {
	cases := []struct {
		name     string
		method   string
		cost     float64
		salvage  float64
		months   int64
		posted   float64
		periods  int64
		want     float64
		complete bool
		wantErr  bool
	}{
		{"straight line", "straight_line", 1200, 0, 12, 0, 0, 100, false, false},
		{"straight line with salvage", "straight_line", 1300, 100, 12, 0, 0, 100, false, false},
		{"last period is capped at the remaining base", "straight_line", 1000, 0, 3, 666.66, 2, 333.34, true, false},
		{"declining balance uses twice the rate on book value", "declining_balance", 1200, 0, 24, 0, 0, 100, false, false},
		{"declining balance never passes salvage", "declining_balance", 1000, 900, 12, 90, 9, 10, true, false},
		{"declining balance switches to straight line late in life", "declining_balance", 1200, 0, 12, 900, 9, 100, false, false},
		{"declining balance ends at salvage in the last month", "declining_balance", 1200, 100, 12, 1044.7, 11, 55.3, true, false},
		{"fully depreciated", "straight_line", 1000, 0, 10, 1000, 10, 0, true, false},
		{"salvage above cost", "straight_line", 100, 150, 12, 0, 0, 0, false, true},
		{"salvage NaN", "straight_line", 100, math.NaN(), 12, 0, 0, 0, false, true},
		{"salvage infinite", "straight_line", 100, math.Inf(1), 12, 0, 0, 0, false, true},
		{"posted NaN", "straight_line", 100, 0, 12, math.NaN(), 0, 0, false, true},
		{"posted negative", "straight_line", 100, 0, 12, -1, 0, 0, false, true},
		{"unknown method", "other", 100, 0, 12, 0, 0, 0, false, true},
		{"no cost", "straight_line", 0, 0, 12, 0, 0, 0, false, true},
		{"monthly charge below one cent", "straight_line", 1, 0, 300, 0, 0, 0, false, true},
		{"monthly charge rounds to one cent but is below one cent", "straight_line", 1.5, 0, 300, 0, 0, 0, false, true},
		{"depreciable base below one cent", "straight_line", 1, 0.999, 1, 0, 0, 0, false, true},
		{"historically completed small schedule stays complete", "straight_line", 1, 0, 300, 1, 1, 0, true, false},
		{"declining balance can reach high salvage in one period", "declining_balance", 1000, 999, 300, 0, 0, 1, true, false},
		{"declining balance can close a remaining cent", "declining_balance", 3, 0, 300, 2.99, 1, 0.01, true, false},
		{"one cent monthly is valid", "straight_line", 3, 0, 300, 0, 0, 0.01, false, false},
		{"straight line spreads rounding across remaining periods", "straight_line", 4.5, 0, 300, 0.02, 1, 0.01, false, false},
		{"long life does not write off early", "straight_line", 3, 0, 300, 1.5, 150, 0.01, false, false},
	}
	for _, tc := range cases {
		got, err := ComputeMonthlyCharge(tc.method, tc.cost, tc.salvage, tc.months, tc.posted, tc.periods, 2)
		if (err != nil) != tc.wantErr {
			t.Fatalf("%s: err=%v", tc.name, err)
		}
		if tc.wantErr {
			continue
		}
		if got.Amount != tc.want || got.FullyDepreciated != tc.complete {
			t.Fatalf("%s: got %+v, want amount %v complete %v", tc.name, got, tc.want, tc.complete)
		}
	}
}

func TestStraightLineDepreciationSpreadsCentsAcrossUsefulLife(t *testing.T) {
	const months = 300
	posted := 0.0
	for period := int64(0); period < months; period++ {
		charge, err := ComputeMonthlyCharge("straight_line", 4.5, 0, months, posted, period, 2)
		if err != nil {
			t.Fatalf("period %d: %v", period+1, err)
		}
		if charge.Amount < 0.01 || charge.Amount > 0.02 || charge.FullyDepreciated != (period == months-1) {
			t.Fatalf("period %d: unexpected charge %+v", period+1, charge)
		}
		posted = money.Round(posted+charge.Amount, 2)
	}
	if posted != 4.5 {
		t.Fatalf("total depreciation = %v, want 4.5", posted)
	}
}

func TestScheduleProgressRejectsMalformedPostedAmount(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("DepreciationEntry", map[string]any{
		"id": "entry-1", "tenant_id": "t1", "company_id": "c1", "schedule_id": "sch-1", "asset_id": "asset-1",
		"status": "posted", "amount": "NaN",
	})
	svc := &Service{crud: crud.NewCRUDPort(mock)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	schedule := map[string]any{"id": "sch-1", "asset_id": "asset-1"}
	if _, err := svc.scheduleProgress(ctx, tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}, schedule, 2); err == nil {
		t.Fatal("malformed posted amount was accepted")
	}
}

func TestPostDepreciationEntryRejectsMalformedSalvageBeforeJournal(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc, fin, port := newPostingTestService(t, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), "active")
	if _, err := port.Update(ctx, "DepreciationSchedule", "sch-1", map[string]any{"salvage_value": "NaN"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PostDepreciationEntry(ctx, "sch-1"); err == nil || len(fin.requests) != 0 {
		t.Fatalf("invalid salvage posted a journal: err=%v journals=%d", err, len(fin.requests))
	}
}

func newPostingTestService(t *testing.T, now time.Time, assetStatus string) (*Service, *fakeFinancePost, plugincaps.CRUDPort) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	mock.Seed("FixedAsset", map[string]any{"id": "asset-1", "tenant_id": "t1", "company_id": "c1",
		"purchase_cost": 300.0, "current_value": 300.0, "status": assetStatus})
	mock.Seed("DepreciationSchedule", map[string]any{"id": "sch-1", "tenant_id": "t1", "company_id": "c1", "name": "Laptop",
		"asset_id": "asset-1", "method": "straight_line", "useful_life_months": 3, "salvage_value": 0.0,
		"start_date": "2026-01-10", "status": "active"})
	fin := &fakeFinancePost{}
	port := crud.NewCRUDPort(mock)
	svc := &Service{crud: port, finance: fin,
		txMgr: passTx{}, now: func() time.Time { return now }}
	return svc, fin, port
}

type depreciationCommitFailure struct{ passTx }

func (depreciationCommitFailure) WithTx(ctx context.Context, fn db.TxFunc) error {
	if err := fn(ctx, nil); err != nil {
		return err
	}
	return errors.New("depreciation commit failed")
}

func TestRunDepreciationExcludesUncommittedEntries(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc, fin, _ := newPostingTestService(t, time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC), "active")
	svc.txMgr = depreciationCommitFailure{}
	out, err := svc.RunDepreciation(ctx, RunDepreciationRequest{})
	if err != nil {
		t.Fatal(err)
	}
	posted := out["posted"].([]map[string]any)
	failed := out["failed"].([]map[string]any)
	if len(fin.requests) != 2 || len(posted) != 0 || len(failed) != 1 || failed[0]["error"] != unexpectedRunFailure {
		t.Fatalf("journal attempts=%d posted=%v failed=%v", len(fin.requests), posted, failed)
	}
}

func TestRunDepreciationReportsAssetNotInServiceByItsMessage(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc, _, _ := newPostingTestService(t, time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC), "draft")
	svc.txMgr = wrappingTx{}
	out, err := svc.RunDepreciation(ctx, RunDepreciationRequest{})
	if err != nil {
		t.Fatal(err)
	}
	failed := out["failed"].([]map[string]any)
	want := "the schedule's asset is not in service: acquire it first, and a disposed asset no longer depreciates"
	if len(failed) != 1 || failed[0]["error"] != want {
		t.Fatalf("failed=%v", failed)
	}
}

type wrappingTx struct{ passTx }

func (wrappingTx) WithTx(ctx context.Context, fn db.TxFunc) error {
	if err := fn(ctx, nil); err != nil {
		return fmt.Errorf("transaction failed: %w", err)
	}
	return nil
}

type depreciationLockRecorder struct {
	plugincaps.CRUDPort
	entities []string
}

func (r *depreciationLockRecorder) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	r.entities = append(r.entities, entity)
	return r.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

func TestDepreciationLocksTheAssetBeforeTheSchedule(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, run := range []bool{false, true} {
		svc, _, port := newPostingTestService(t, time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC), "active")
		recorder := &depreciationLockRecorder{CRUDPort: port}
		svc.crud = recorder
		var err error
		if run {
			_, err = svc.RunDepreciation(ctx, RunDepreciationRequest{})
		} else {
			_, err = svc.PostDepreciationEntry(ctx, "sch-1")
		}
		if err != nil || !slices.Equal(recorder.entities, []string{"FixedAsset", "DepreciationSchedule"}) {
			t.Errorf("run=%v: lock order %v, want asset before schedule: %v", run, recorder.entities, err)
		}
	}
}

func TestPostDepreciationEntry_PostsSequentialPeriodsAndClosesWhenDone(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc, fin, port := newPostingTestService(t, time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC), "active")

	want := []struct {
		period, entryDate string
		bookValue         float64
	}{
		{"2026-01", "2026-01-31", 200},
		{"2026-02", "2026-02-28", 100},
		// The current month posts dated today, not at its future month end.
		{"2026-03", "2026-03-15", 0},
	}
	for _, w := range want {
		// A client-sent date or period is ignored: the next due month posts.
		out, err := svc.PostDepreciationEntry(ctx, "sch-1")
		if err != nil {
			t.Fatalf("%s: %v", w.period, err)
		}
		if out["period"] != w.period || out["entry_date"] != w.entryDate || out["amount"] != 100.0 || out["book_value"] != w.bookValue {
			t.Fatalf("%s: out = %v", w.period, out)
		}
		asset, _ := port.Get(ctx, "FixedAsset", "asset-1")
		if asset["current_value"] != w.bookValue {
			t.Fatalf("%s: asset book value = %v, want %v", w.period, asset["current_value"], w.bookValue)
		}
	}
	sch, _ := port.Get(ctx, "DepreciationSchedule", "sch-1")
	if sch["status"] != "posted" {
		t.Fatalf("fully depreciated schedule status = %v", sch["status"])
	}
	if _, err := svc.PostDepreciationEntry(ctx, "sch-1"); err == nil {
		t.Fatal("a closed schedule must not post again")
	}
	if len(fin.requests) != 3 {
		t.Fatalf("journals posted = %d, want 3", len(fin.requests))
	}
	for _, r := range fin.requests {
		if r.Lines[0].Debit != r.Lines[1].Credit || r.Lines[0].AccountID != "depreciation_expense" ||
			r.Lines[1].AccountID != "accumulated_depreciation" {
			t.Fatalf("journal lines = %+v", r.Lines)
		}
	}
}

// A second schedule for an asset depreciates only what the first left: the
// asset's total depreciation never passes its cost, and its book value keeps
// falling from where the first schedule stopped.
func TestPostDepreciationEntry_ContinuesFromEarlierSchedules(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc, fin, port := newPostingTestService(t, time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC), "active")
	if _, err := port.Create(ctx, "DepreciationEntry", map[string]any{
		"id": "old-1", "tenant_id": "t1", "company_id": "c1", "schedule_id": "sch-old", "asset_id": "asset-1",
		"period_label": "2025-12", "amount": 120.0, "status": "posted",
	}); err != nil {
		t.Fatal(err)
	}
	for i, wantBook := range []float64{120, 60, 0} {
		out, err := svc.PostDepreciationEntry(ctx, "sch-1")
		if err != nil {
			t.Fatalf("post %d: %v", i, err)
		}
		if out["amount"] != 60.0 || out["book_value"] != wantBook || out["fully_depreciated"] != (wantBook == 0) {
			t.Fatalf("post %d: out = %v, want 60 leaving a book value of %v", i, out, wantBook)
		}
	}
	var total float64
	for _, r := range fin.requests {
		total += r.Lines[0].Debit
	}
	if total != 180 {
		t.Fatalf("second schedule posted %v, want the 180 left of a 300 asset", total)
	}
}

func TestPostDepreciationEntry_Refusals(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	tests := []struct {
		name        string
		now         time.Time
		assetStatus string
		posts       int // successful posts expected before the refusal
	}{
		{name: "a future month is not due", now: time.Date(2026, 2, 3, 0, 0, 0, 0, time.UTC), assetStatus: "active", posts: 2},
		{name: "nothing is due before the start month", now: time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC), assetStatus: "active"},
		{name: "a disposed asset does not depreciate", now: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), assetStatus: "disposed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, fin, _ := newPostingTestService(t, tt.now, tt.assetStatus)
			for i := 0; i < tt.posts; i++ {
				if _, err := svc.PostDepreciationEntry(ctx, "sch-1"); err != nil {
					t.Fatalf("post %d: %v", i, err)
				}
			}
			if _, err := svc.PostDepreciationEntry(ctx, "sch-1"); err == nil {
				t.Fatal("expected a refusal")
			}
			if len(fin.requests) != tt.posts {
				t.Fatalf("journals = %d, want %d", len(fin.requests), tt.posts)
			}
		})
	}
}

func TestActivateDepreciationSchedule(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	schedule := func(extra map[string]any) map[string]any {
		d := map[string]any{"id": "sch-new", "tenant_id": "t1", "company_id": "c1", "name": "Laptop",
			"asset_id": "asset-1", "method": "straight_line", "useful_life_months": 12, "salvage_value": 0.0, "status": "draft"}
		for k, v := range extra {
			d[k] = v
		}
		return d
	}
	tests := []struct {
		name        string
		data        map[string]any
		assetStatus string
		otherActive bool
		priorPosted float64 // depreciation an earlier schedule posted for the asset
		purchased   string  // the asset's purchase date
		wantErr     bool
	}{
		{name: "draft becomes active dated today", data: schedule(nil), assetStatus: "active"},
		{name: "asset partly depreciated by an earlier schedule", data: schedule(nil), assetStatus: "active", priorPosted: 120},
		{name: "asset fully depreciated by an earlier schedule", data: schedule(nil), assetStatus: "active", priorPosted: 300, wantErr: true},
		{name: "earlier schedule already reached this salvage value", data: schedule(map[string]any{"salvage_value": 180.0}), assetStatus: "active", priorPosted: 120, wantErr: true},
		{name: "salvage equals cost", data: schedule(map[string]any{"salvage_value": 300.0}), assetStatus: "active", wantErr: true},
		{name: "already active", data: schedule(map[string]any{"status": "active"}), assetStatus: "active", wantErr: true},
		{name: "salvage above cost", data: schedule(map[string]any{"salvage_value": 400.0}), assetStatus: "active", wantErr: true},
		{name: "monthly amount below one cent", data: schedule(map[string]any{"useful_life_months": 60000}), assetStatus: "active", wantErr: true},
		{name: "disposed asset", data: schedule(nil), assetStatus: "disposed", wantErr: true},
		{name: "unknown asset", data: schedule(map[string]any{"asset_id": "nope"}), assetStatus: "active", wantErr: true},
		{name: "asset already scheduled", data: schedule(nil), assetStatus: "active", otherActive: true, wantErr: true},
		{name: "starts the month the asset was bought", data: schedule(map[string]any{"start_date": "2026-03-15"}), assetStatus: "active", purchased: "2026-03-20"},
		{name: "starts before the asset was bought", data: schedule(map[string]any{"start_date": "2026-01-01"}), assetStatus: "active", purchased: "2026-03-01", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _, _ := newPostingTestService(t, time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC), tt.assetStatus)
			if !tt.otherActive {
				if _, err := svc.crud.Update(ctx, "DepreciationSchedule", "sch-1", map[string]any{"status": "draft"}); err != nil {
					t.Fatal(err)
				}
			}
			if tt.purchased != "" {
				if _, err := svc.crud.Update(ctx, "FixedAsset", "asset-1", map[string]any{"purchase_date": tt.purchased}); err != nil {
					t.Fatal(err)
				}
			}
			if tt.priorPosted > 0 {
				if _, err := svc.crud.Create(ctx, "DepreciationEntry", map[string]any{
					"id": "old-1", "tenant_id": "t1", "company_id": "c1", "schedule_id": "sch-old", "asset_id": "asset-1",
					"amount": tt.priorPosted, "status": "posted",
				}); err != nil {
					t.Fatal(err)
				}
			}
			err := svc.ActivateDepreciationSchedule(ctx, tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && (tt.data["status"] != "active" || tt.data["start_date"] != "2026-03-15") {
				t.Fatalf("activated = %v", tt.data)
			}
		})
	}
}

func TestActivateSchedule_RejectsArchivedAndInvalidStartDate(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc, _, port := newPostingTestService(t, time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC), "active")
	if _, err := port.Update(ctx, "DepreciationSchedule", "sch-1", map[string]any{"status": "draft"}); err != nil {
		t.Fatal(err)
	}
	archivedSch := map[string]any{
		"id": "sch-arch", "tenant_id": "t1", "company_id": "c1", "name": "Old",
		"asset_id": "asset-1", "method": "straight_line", "useful_life_months": 12,
		"salvage_value": 0.0, "status": "draft", "archived": true,
	}
	if err := svc.ActivateDepreciationSchedule(ctx, archivedSch); err == nil {
		t.Fatal("archived schedule must not activate")
	}
	if _, err := port.Update(ctx, "FixedAsset", "asset-1", map[string]any{"archived": true}); err != nil {
		t.Fatal(err)
	}
	if err := svc.ActivateDepreciationSchedule(ctx, map[string]any{
		"id": "sch-2", "tenant_id": "t1", "company_id": "c1", "name": "Laptop",
		"asset_id": "asset-1", "method": "straight_line", "useful_life_months": 12,
		"salvage_value": 0.0, "status": "draft",
	}); err == nil {
		t.Fatal("schedule on archived asset must not activate")
	}
	if _, err := port.Update(ctx, "FixedAsset", "asset-1", map[string]any{"archived": false}); err != nil {
		t.Fatal(err)
	}
	if err := svc.ActivateDepreciationSchedule(ctx, map[string]any{
		"id": "sch-3", "tenant_id": "t1", "company_id": "c1", "name": "Laptop",
		"asset_id": "asset-1", "method": "straight_line", "useful_life_months": 12,
		"salvage_value": 0.0, "status": "draft", "start_date": "bad-date",
	}); err == nil {
		t.Fatal("invalid start_date must fail activation")
	}
}

func TestDepreciateThrough_ClosesExhaustedScheduleAndRoundsCost(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc, _, port := newPostingTestService(t, time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC), "active")
	// Prior posted entry on sch-1 already reaches cost (300) -> depreciateThrough closes sch-1 to posted.
	if _, err := port.Create(ctx, "DepreciationEntry", map[string]any{
		"id": "dep-done", "tenant_id": "t1", "company_id": "c1", "schedule_id": "sch-1", "asset_id": "asset-1",
		"period_label": "2026-01", "amount": 300.0, "status": "posted",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.depreciateThrough(ctx, tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}, "sch-1", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), 2); err != nil {
		t.Fatalf("depreciateThrough = %v", err)
	}
	sch, _ := port.Get(ctx, "DepreciationSchedule", "sch-1")
	if sch["status"] != "posted" {
		t.Fatalf("exhausted schedule status = %v, want posted", sch["status"])
	}

	// With progress.prior == 0, postPeriod rounds purchase_cost (100.004 -> 100.00) matching salvage 100.0.
	svc2, _, port2 := newPostingTestService(t, time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC), "active")
	if _, err := port2.Update(ctx, "FixedAsset", "asset-1", map[string]any{"purchase_cost": 100.004}); err != nil {
		t.Fatal(err)
	}
	if _, err := port2.Update(ctx, "DepreciationSchedule", "sch-1", map[string]any{"salvage_value": 100.0}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc2.PostDepreciationEntry(ctx, "sch-1"); err == nil {
		t.Fatal("sub-cent purchase_cost excess above salvage must fail instead of slipping unrounded into ComputeMonthlyCharge")
	}
}
