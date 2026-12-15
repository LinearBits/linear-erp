//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	assetsservice "github.com/LinearBits/linear-erp/internal/modules/assets/service"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// assetsFlowDeps wires the assets service to finance's real journal posting.
func assetsFlowDeps(db *pgxpool.Pool) pluginkit.ServiceDeps {
	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	fin := financeservice.NewService(deps, finrepo.NewRepository(db))
	reg.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(fin, crudPort))
	return deps
}

// assetsFlowHandler serves the assets functions with finance's real journal
// posting behind them.
func assetsFlowHandler(t *testing.T, db *pgxpool.Pool, tenantID, companyID string) http.Handler {
	t.Helper()
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := assetsFlowDeps(db)

	registry := functions.NewRegistry()
	assetsservice.RegisterFunctions(registry, assetsservice.New(deps))
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo:     entityRepo,
		Registry: registry,
		Authz:    permissiveIntegrationAuthPort{},
	})
	if err != nil {
		t.Fatalf("new function handler: %v", err)
	}
	return testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-assets-user", "tenant_admin")(fh.Routes())
}

func postAssetFunction(t *testing.T, handler http.Handler, name string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/"+name, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestAssetsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("acquire then dispose posts both journals", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedFixedAssetFixture(ctx, t, db, tenantID, companyID)
		handler := assetsFlowHandler(t, db, tenantID, companyID)

		if rec := postAssetFunction(t, handler, "disposeAsset", map[string]any{"id": testutil.FixedAssetID}); rec.Code == http.StatusOK {
			t.Fatalf("a draft asset must not be disposed: %s", rec.Body.String())
		}
		if rec := postAssetFunction(t, handler, "acquireAsset", map[string]any{"id": testutil.FixedAssetID}); rec.Code != http.StatusOK {
			t.Fatalf("acquireAsset status=%d body=%s", rec.Code, rec.Body.String())
		}
		if rec := postAssetFunction(t, handler, "disposeAsset", map[string]any{"id": testutil.FixedAssetID, "proceeds": 2500}); rec.Code != http.StatusOK {
			t.Fatalf("disposeAsset status=%d body=%s", rec.Code, rec.Body.String())
		}

		var status string
		var acquired, disposed bool
		if err := db.QueryRow(ctx, `
			SELECT status, acquired_at IS NOT NULL, disposed_at IS NOT NULL
			FROM fixed_assets WHERE id = $1`, testutil.FixedAssetID).Scan(&status, &acquired, &disposed); err != nil {
			t.Fatalf("fetch fixed asset: %v", err)
		}
		if status != "disposed" || !acquired || !disposed {
			t.Fatalf("fixed asset = status %q acquired %t disposed %t", status, acquired, disposed)
		}
		var journals int
		if err := db.QueryRow(ctx, `
			SELECT count(*) FROM journals
			WHERE company_id = $1 AND dedupe_key IN ($2, $3)`,
			companyID, "fixed-asset-acquire:"+testutil.FixedAssetID, "fixed-asset-dispose:"+testutil.FixedAssetID).Scan(&journals); err != nil {
			t.Fatalf("count journals: %v", err)
		}
		if journals != 2 {
			t.Fatalf("posted journals = %d, want acquisition and disposal", journals)
		}
	})
	// An asset depreciates only once capitalised; the period-end run posts
	// every due month once, and disposal mid-month first posts that month's
	// share, closes the schedule and books the gain on the book value.
	t.Run("depreciation runs monthly and disposal posts the partial month", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedFixedAssetFixture(ctx, t, db, tenantID, companyID)
		handler := assetsFlowHandler(t, db, tenantID, companyID)

		today := time.Now().UTC()
		start := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -2, 0)
		assetID, scheduleID, secondID := uuid.NewString(), uuid.NewString(), uuid.NewString()
		t.Cleanup(func() {
			bg := context.Background()
			_, _ = db.Exec(bg, `DELETE FROM depreciation_entries WHERE schedule_id = $1`, scheduleID)
			_, _ = db.Exec(bg, `DELETE FROM depreciation_schedules WHERE id IN ($1, $2)`, scheduleID, secondID)
		})
		// Asset codes are unique per company and the fixture company is
		// shared across runs.
		if _, err := db.Exec(ctx, `INSERT INTO fixed_assets (id, tenant_id, company_id, name, asset_code, status, purchase_cost, purchase_date)
			VALUES ($1, $2, $3, 'Forklift', 'FA-DEP-1-' || left($1, 8), 'draft', 1200, $4)`, assetID, tenantID, companyID, start); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{scheduleID, secondID} {
			if _, err := db.Exec(ctx, `INSERT INTO depreciation_schedules
				(id, tenant_id, company_id, name, asset_id, method, useful_life_months, salvage_value, currency, start_date, status)
				VALUES ($1, $2, $3, 'Forklift', $4, 'straight_line', 12, 0, 'USD', $5, 'draft')`,
				id, tenantID, companyID, assetID, start); err != nil {
				t.Fatalf("seed schedule: %v", err)
			}
		}
		ref := func(id string) map[string]any {
			return map[string]any{"id": id}
		}
		// A draft asset was never capitalised: nothing to depreciate.
		assertFlowHTTPFailure(t, postAssetFunction(t, handler, "activateDepreciationSchedule", ref(scheduleID)), "activate(draft asset)")
		if rec := postAssetFunction(t, handler, "acquireAsset", map[string]any{"id": assetID}); rec.Code != http.StatusOK {
			t.Fatalf("acquireAsset status=%d body=%s", rec.Code, rec.Body.String())
		}
		if rec := postAssetFunction(t, handler, "activateDepreciationSchedule", ref(scheduleID)); rec.Code != http.StatusOK {
			t.Fatalf("activate status=%d body=%s", rec.Code, rec.Body.String())
		}
		// One active schedule per asset.
		assertFlowHTTPFailure(t, postAssetFunction(t, handler, "activateDepreciationSchedule", ref(secondID)), "activate(second)")

		// Through last month: the two complete months, once.
		for run := 0; run < 2; run++ {
			rec := postAssetFunction(t, handler, "runDepreciation", map[string]any{})
			out := decodeFunctionData(t, rec, "runDepreciation")
			posted, _ := out["posted"].([]any)
			failed, _ := out["failed"].([]any)
			if want := 2 - 2*run; len(posted) != want || len(failed) != 0 {
				t.Fatalf("run %d posted %d (want %d), failed %v", run, len(posted), want, failed)
			}
		}

		disposal := today.Format("2006-01-02")
		share := float64(today.Day()) / float64(time.Date(today.Year(), today.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day())
		partial := math.Round(100*share*100) / 100
		rec := postAssetFunction(t, handler, "disposeAsset", map[string]any{"id": assetID, "proceeds": 1000, "disposal_date": disposal})
		out := decodeFunctionData(t, rec, "disposeAsset")
		if gain, want := out["gain_loss"], math.Round((1000-(1200-200-partial))*100)/100; gain != want {
			t.Fatalf("gain_loss = %v, want %v", gain, want)
		}

		var entries int
		var total float64
		var scheduleStatus string
		if err := db.QueryRow(ctx, `SELECT count(*), COALESCE(sum(amount), 0)::float8 FROM depreciation_entries WHERE schedule_id = $1`,
			scheduleID).Scan(&entries, &total); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(ctx, `SELECT status FROM depreciation_schedules WHERE id = $1`, scheduleID).Scan(&scheduleStatus); err != nil {
			t.Fatal(err)
		}
		if entries != 3 || math.Abs(total-(200+partial)) > 0.001 || scheduleStatus != "posted" {
			t.Fatalf("entries=%d total=%v schedule=%s, want 3 entries of %v and a closed schedule", entries, total, scheduleStatus, 200+partial)
		}
		var accumulated float64
		if err := db.QueryRow(ctx, `
			SELECT COALESCE(sum(l.credit - l.debit), 0)::float8 FROM transaction_ledgers l
			JOIN posting_accounts p ON p.account_id = l.account_id AND p.company_id = l.company_id
			WHERE l.company_id = $1 AND p.symbol = 'accumulated_depreciation'
			  AND l.journal_id IN (SELECT id FROM journals WHERE company_id = $1
			    AND (dedupe_key LIKE 'depreciation:' || $2 || ':%' OR dedupe_key = $3))`,
			companyID, scheduleID, "fixed-asset-dispose:"+assetID).Scan(&accumulated); err != nil {
			t.Fatal(err)
		}
		if math.Abs(accumulated) > 0.001 {
			t.Fatalf("accumulated depreciation left after disposal = %v, want 0", accumulated)
		}
	})
	// The daily job depreciates every company through last month, as the
	// system (no user), and a rerun posts nothing more.
	t.Run("the daily job posts last month's depreciation", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedFixedAssetFixture(ctx, t, db, tenantID, companyID)
		lastMonth := time.Date(time.Now().UTC().Year(), time.Now().UTC().Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
		assetID, scheduleID := uuid.NewString(), uuid.NewString()
		t.Cleanup(func() {
			bg := context.Background()
			_, _ = db.Exec(bg, `DELETE FROM depreciation_entries WHERE schedule_id = $1`, scheduleID)
			_, _ = db.Exec(bg, `DELETE FROM depreciation_schedules WHERE id = $1`, scheduleID)
		})
		if _, err := db.Exec(ctx, `INSERT INTO fixed_assets (id, tenant_id, company_id, name, asset_code, status, purchase_cost, current_value, purchase_date)
			VALUES ($1, $2, $3, 'Printer', 'FA-DEP-2-' || left($1, 8), 'active', 600, 600, $4)`, assetID, tenantID, companyID, lastMonth); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO depreciation_schedules
			(id, tenant_id, company_id, name, asset_id, method, useful_life_months, salvage_value, currency, start_date, status)
			VALUES ($1, $2, $3, 'Printer', $4, 'straight_line', 6, 0, 'USD', $5, 'active')`,
			scheduleID, tenantID, companyID, assetID, lastMonth); err != nil {
			t.Fatal(err)
		}
		job := assetsservice.NewDepreciationJob(db, assetsservice.New(assetsFlowDeps(db)), nil)
		for run := 0; run < 2; run++ {
			// The run spans every company in the shared database; only this
			// company's schedule is asserted.
			if err := job.RunDaily(ctx); err != nil {
				t.Logf("run %d: %v", run, err)
			}
			var entries int
			var bookValue float64
			if err := db.QueryRow(ctx, `SELECT count(*) FROM depreciation_entries WHERE schedule_id = $1`, scheduleID).Scan(&entries); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(ctx, `SELECT current_value::float8 FROM fixed_assets WHERE id = $1`, assetID).Scan(&bookValue); err != nil {
				t.Fatal(err)
			}
			if entries != 1 || bookValue != 500 {
				t.Fatalf("run %d: entries=%d book value=%v, want last month's 100 posted once", run, entries, bookValue)
			}
		}
	})
}
