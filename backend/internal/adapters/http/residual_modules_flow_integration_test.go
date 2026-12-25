//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	b2bservice "github.com/LinearBits/linear-erp/internal/modules/b2b/service"
	bookingsservice "github.com/LinearBits/linear-erp/internal/modules/bookings/service"
	catalogmodule "github.com/LinearBits/linear-erp/internal/modules/catalog"
	commissionsservice "github.com/LinearBits/linear-erp/internal/modules/commissions/service"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard"
	dashboardservice "github.com/LinearBits/linear-erp/internal/modules/dashboard/service"
	exporthttp "github.com/LinearBits/linear-erp/internal/modules/export/handlers/http"
	exportservice "github.com/LinearBits/linear-erp/internal/modules/export/service"
	forecastingservice "github.com/LinearBits/linear-erp/internal/modules/forecasting/service"
	giftcardsmodule "github.com/LinearBits/linear-erp/internal/modules/giftcards"
	giftcardsrepo "github.com/LinearBits/linear-erp/internal/modules/giftcards/repository"
	giftcardsservice "github.com/LinearBits/linear-erp/internal/modules/giftcards/service"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	reservationsservice "github.com/LinearBits/linear-erp/internal/modules/reservations/service"
	rmaservice "github.com/LinearBits/linear-erp/internal/modules/rma/service"
	timesheetsservice "github.com/LinearBits/linear-erp/internal/modules/timesheets/service"
	vendorsmodule "github.com/LinearBits/linear-erp/internal/modules/vendors"
	vendorsservice "github.com/LinearBits/linear-erp/internal/modules/vendors/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// residualFunctionHandler builds a scoped function HTTP handler for residual module smoke tests.
func residualFunctionHandler(
	t *testing.T,
	tenantID, companyID, userSuffix string,
	entityRepo repository.EntityRepository,
	register func(*functions.Registry),
) http.Handler {
	t.Helper()
	registry := functions.NewRegistry()
	register(registry)
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo:     entityRepo,
		Registry: registry,
		Authz:    permissiveIntegrationAuthPort{},
	})
	if err != nil {
		t.Fatalf("new function handler: %v", err)
	}
	return testutil.NewIntegrationScopeMiddleware(tenantID, companyID, uuid.NewSHA1(uuid.NameSpaceOID, []byte("it-"+userSuffix)).String(), "tenant_admin")(fh.Routes())
}

// lifecycleFlowHandler stores row as entity in the integration tenant,
// registers entity's CRUD service, and serves module's functions built by
// register over the same deps. It returns the handler and the row's id.
func lifecycleFlowHandler(
	t *testing.T,
	module, entity string,
	row map[string]any,
	register func(*functions.Registry, pluginkit.ServiceDeps),
) (http.Handler, string) {
	t.Helper()
	db, ctx, cancel := openFlowIntegrationDB(t)
	t.Cleanup(cancel)
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	crud.RegisterEntity(entity, module, deps)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	row["tenant_id"], row["company_id"] = tenantID, companyID
	stored, err := entityRepo.Create(scoped, entity, row)
	if err != nil {
		t.Fatalf("store %s: %v", entity, err)
	}
	handler := residualFunctionHandler(t, tenantID, companyID, module, entityRepo, func(reg *functions.Registry) {
		register(reg, deps)
	})
	return handler, conv.AsString(stored["id"])
}

func doFunctionPostIT(t *testing.T, handler http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decodeFunctionData(t *testing.T, rec *httptest.ResponseRecorder, op string) map[string]any {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status=%d body=%s", op, rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode %s: %v", op, err)
	}
	data, ok := resp["data"].(map[string]any)
	if !ok {
		t.Fatalf("%s: expected data object, got %#v", op, resp)
	}
	return data
}

// runResidualEntityCreateList creates then lists an entity via the shared entity handler.
func runResidualEntityCreateList(t *testing.T, entity string, createBody map[string]any) {
	t.Helper()
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	if id, ok := createBody["id"].(string); ok && id != "" {
		if table, ok := entityregistry.GetTableName(entity); ok {
			_, _ = db.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id = $1`, table), id)
		}
	}

	handler := flowEntityHandler(tenantID, companyID, repository.NewPostgresEntityRepository(db))
	createResp := doEntityPostIT(t, handler, "/"+entity+"/", createBody)
	if def, ok := entityregistry.Get(entity); ok && def.ReadOnly {
		if createResp.Code != http.StatusMethodNotAllowed {
			t.Fatalf("create %s: expected 405 (read-only entity), got %d body=%s", entity, createResp.Code, createResp.Body.String())
		}
	} else if createResp.Code != http.StatusCreated && createResp.Code != http.StatusOK {
		t.Fatalf("create %s: expected 201/200, got %d body=%s", entity, createResp.Code, createResp.Body.String())
	}
	listResp := doEntityPostIT(t, handler, "/"+entity+"/list", nil)
	if listResp.Code != http.StatusOK {
		t.Fatalf("list %s: expected 200, got %d body=%s", entity, listResp.Code, listResp.Body.String())
	}
}

// runResidualEntityRejects asserts invalid entity name and invalid JSON body fail.
func runResidualEntityRejects(t *testing.T, entity string) {
	t.Helper()
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	handler := flowEntityHandler(tenantID, companyID, repository.NewPostgresEntityRepository(db))

	badEntity := doEntityPostIT(t, handler, "/NotAReal"+entity+"Entity/", map[string]any{"name": "nope"})
	if badEntity.Code == http.StatusOK || badEntity.Code == http.StatusCreated {
		t.Fatalf("expected invalid entity to fail, got %d body=%s", badEntity.Code, badEntity.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/"+entity+"/", bytes.NewReader([]byte(`{not-json`)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK || rec.Code == http.StatusCreated {
		t.Fatalf("expected invalid JSON body to fail, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRecruitmentHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Run("create and list JobPosting", func(t *testing.T) {
		runResidualEntityCreateList(t, "JobPosting", map[string]any{
			"id": "c1000020-0020-4020-8020-000000000007", "name": "Backend Engineer", "status": "active",
		})
	})
	t.Run("rejects invalid entity and invalid body", func(t *testing.T) {
		runResidualEntityRejects(t, "JobPosting")
	})
}

func TestTipsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	// Tip entries are booked by sales and paid by payoutTips (see
	// TestTipPayoutIntegration): generic creates are refused, lists work.
	t.Run("TipEntry is read-only through generic CRUD", func(t *testing.T) {
		runResidualEntityCreateList(t, "TipEntry", map[string]any{
			"id": "c1000020-0020-4020-8020-000000000008", "employee_id": "emp-1", "amount": 5, "status": "unpaid",
		})
	})
}

func TestCommissionsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("calculateCommission returns result payload", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		entityRepo := repository.NewPostgresEntityRepository(db)
		handler := residualFunctionHandler(t, tenantID, companyID, "commissions", entityRepo, func(reg *functions.Registry) {
			commissionsservice.RegisterFunctions(reg, commissionsservice.New(httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config()})))
		})
		data := decodeFunctionData(t, doFunctionPostIT(t, handler, "/calculateCommission", map[string]any{
			"employee_id": "emp-flow-1", "sale_id": "sale-flow-1", "sale_total": 250.0,
		}), "calculateCommission")
		if _, ok := data["commission_amount"]; !ok {
			t.Fatalf("expected commission_amount, got %#v", data)
		}
	})

	t.Run("calculateCommission rejects invalid JSON body", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		entityRepo := repository.NewPostgresEntityRepository(db)
		handler := residualFunctionHandler(t, tenantID, companyID, "commissions", entityRepo, func(reg *functions.Registry) {
			commissionsservice.RegisterFunctions(reg, commissionsservice.New(httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config()})))
		})
		req := httptest.NewRequest(http.MethodPost, "/calculateCommission", bytes.NewReader([]byte(`{not-json`)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assertFlowHTTPFailure(t, rec, "calculateCommission")
	})
}

// TestForecastingHTTPFlow: a draft demand model over one product and
// warehouse is trained from the stock movements of the last complete months
// (sales and production consumption minus returns and void reversals), which
// stores one prediction per forecast month with the in-sample accuracy;
// retraining replaces them, publishing needs a trained model, and a generic
// write cannot set a function-only status.
func TestForecastingHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

	run := uuid.NewString()[:8]
	warehouseID, otherWarehouseID := uuid.NewString(), uuid.NewString()
	productID, otherProductID := uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = db.Exec(bg, `DELETE FROM forecast_predictions WHERE product_id = $1`, productID)
		_, _ = db.Exec(bg, `DELETE FROM forecast_models WHERE product_id = $1`, productID)
		_, _ = db.Exec(bg, `DELETE FROM stock_movements WHERE product_id IN ($1, $2)`, productID, otherProductID)
		_, _ = db.Exec(bg, `DELETE FROM products WHERE id IN ($1, $2)`, productID, otherProductID)
		_, _ = db.Exec(bg, `DELETE FROM warehouses WHERE id IN ($1, $2)`, warehouseID, otherWarehouseID)
	})
	for _, w := range []string{warehouseID, otherWarehouseID} {
		if _, err := db.Exec(ctx, `INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, $4)`,
			w, tenantID, companyID, "Forecast "+run+" "+w[:4]); err != nil {
			t.Fatalf("warehouse: %v", err)
		}
	}
	for _, p := range []string{productID, otherProductID} {
		if _, err := db.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, sku, price)
			VALUES ($1, $2, $3, $4, $5, 10)`, p, tenantID, companyID, "Rice "+run, "FC-"+run+"-"+p[:4]); err != nil {
			t.Fatalf("product: %v", err)
		}
	}
	// Net monthly demand June..August = 10, 20, 30; everything else is ignored.
	for _, m := range []struct {
		product, warehouse, movementType, day string
		qty                                   float64
	}{
		{productID, warehouseID, "sale", "2026-05-15", -99},          // before the history
		{productID, warehouseID, "sale", "2026-06-15", -10},          // June 10
		{productID, warehouseID, "sale", "2026-07-15", -25},          // July 25
		{productID, warehouseID, "return_restock", "2026-07-20", 5},  // - 5 returned
		{productID, warehouseID, "sale", "2026-08-10", -40},          // August 40
		{productID, warehouseID, "void_reversal", "2026-08-14", 10},  // - 10 voided
		{productID, warehouseID, "adjustment", "2026-08-15", -100},   // not demand
		{productID, warehouseID, "goods_receipt", "2026-08-16", 500}, // not demand
		{productID, otherWarehouseID, "sale", "2026-08-17", -7},      // other warehouse
		{otherProductID, warehouseID, "sale", "2026-08-18", -40},     // other product
		{productID, warehouseID, "sale", "2026-09-05", -99},          // current month, incomplete
	} {
		movedAt, _ := time.Parse("2006-01-02 15:04", m.day+" 12:00")
		if _, err := db.Exec(ctx, `INSERT INTO stock_movements (id, tenant_id, company_id, product_id, warehouse_id, movement_type, quantity, moved_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			uuid.NewString(), tenantID, companyID, m.product, m.warehouse, m.movementType, m.qty, movedAt); err != nil {
			t.Fatalf("movement: %v", err)
		}
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	entities := flowEntityHandler(tenantID, companyID, entityRepo)
	created := doEntityPostIT(t, entities, "/ForecastModel/", map[string]any{
		"name": "Rice " + run, "product_id": productID, "warehouse_id": warehouseID,
		"model_type": "exponential_smoothing", "period": "month",
		"history_periods": 3, "horizon_periods": 2, "smoothing_alpha": 0.5,
	})
	if created.Code != http.StatusOK && created.Code != http.StatusCreated {
		t.Fatalf("create model: %d %s", created.Code, created.Body.String())
	}
	modelID, _ := decodeFlowData(t, created)["id"].(string)
	if modelID == "" {
		t.Fatalf("create model returned no id: %s", created.Body.String())
	}
	// Only the functions set trained/published.
	req := httptest.NewRequest(http.MethodPatch, "/ForecastModel/"+modelID, bytes.NewReader([]byte(`{"status":"trained"}`)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	entities.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("generic status=trained: expected 403, got %d %s", rec.Code, rec.Body.String())
	}

	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{
		Config: testutil.Config(),
		DB:     db, TxMgr: typedrepo.NewTxManager(db),
		Clock: pluginkit.FixedClock{Fixed: time.Date(2026, 9, 20, 9, 0, 0, 0, time.UTC)},
	})
	// Training confirms the model's product through catalog.product_reads,
	// which the catalog module registers at boot; without it every model is
	// refused.
	deps.Registry.Register(plugincaps.CapCatalogProductReads, catalogmodule.NewProductReadsPort(db))
	register := func(reg *functions.Registry) {
		forecastingservice.RegisterFunctions(reg, forecastingservice.New(deps))
	}
	handler := residualFunctionHandler(t, tenantID, companyID, "forecasting", entityRepo, register)
	ref := map[string]any{"id": modelID}

	assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/publishForecast", ref), "publishForecast(draft)")

	type prediction struct {
		start, end, name, warehouse string
		value, confidence           float64
	}
	predictions := func() []prediction {
		t.Helper()
		rows, err := db.Query(ctx, `SELECT period_start::text, period_end::text, name, COALESCE(warehouse_id, ''),
				predicted_value::float8, COALESCE(confidence, -1)::float8
			FROM forecast_predictions WHERE model_id = $1 AND product_id = $2 ORDER BY period_start`, modelID, productID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []prediction
		for rows.Next() {
			var p prediction
			if err := rows.Scan(&p.start, &p.end, &p.name, &p.warehouse, &p.value, &p.confidence); err != nil {
				t.Fatal(err)
			}
			out = append(out, p)
		}
		return out
	}
	// SES (alpha 0.5) over 10, 20, 30 levels at 22.5; one-step forecasts 10
	// and 15 miss July and August by 50%, so accuracy is 50.
	want := []prediction{
		{"2026-09-01", "2026-09-30", "Rice " + run + " 2026-09", warehouseID, 22.5, 50},
		{"2026-10-01", "2026-10-31", "Rice " + run + " 2026-10", warehouseID, 22.5, 50},
	}
	train := func(op string) map[string]any {
		t.Helper()
		out := decodeFunctionData(t, doFunctionPostIT(t, handler, "/trainForecastModel", ref), op)
		model, _ := out["model"].(map[string]any)
		if model["status"] != "trained" || conv.ToFloat64(model["accuracy"]) != 50 || model["trained_at"] == nil {
			t.Fatalf("%s model = %#v", op, model)
		}
		if got, _ := out["predictions"].([]any); len(got) != 2 {
			t.Fatalf("%s returned %d predictions", op, len(got))
		}
		if got := predictions(); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s predictions = %+v, want %+v", op, got, want)
		}
		return model
	}
	trained := train("trainForecastModel")
	train("trainForecastModel(retrain)") // replaces, no duplicates

	// Training records the method it used and what the fit measured, and gives
	// each prediction a range around it that widens with the horizon.
	summary, _ := trained["fit_summary"].(map[string]any)
	if trained["selected_model_type"] != "exponential_smoothing" || summary["method"] != "exponential_smoothing" {
		t.Fatalf("trained method = %v, summary = %#v", trained["selected_model_type"], summary)
	}
	if history, _ := summary["history"].([]any); len(history) != 3 {
		t.Fatalf("fit_summary history = %#v, want the three fitted months", summary["history"])
	} else if june, _ := history[0].(map[string]any); june["label"] != "2026-06" || conv.ToFloat64(june["demand"]) != 10 || june["fitted"] != nil {
		t.Fatalf("fit_summary first month = %#v, want June's 10 with no forecast before it", june)
	}
	var lower1, upper1, lower2, upper2 float64
	if err := db.QueryRow(ctx, `SELECT a.lower_bound::float8, a.upper_bound::float8, b.lower_bound::float8, b.upper_bound::float8
		FROM forecast_predictions a JOIN forecast_predictions b ON b.model_id = a.model_id
		WHERE a.model_id = $1 AND a.period_start = '2026-09-01' AND b.period_start = '2026-10-01'`, modelID).
		Scan(&lower1, &upper1, &lower2, &upper2); err != nil {
		t.Fatalf("prediction ranges: %v", err)
	}
	if !(lower1 < 22.5 && 22.5 < upper1 && lower2 <= lower1 && upper2 > upper1 && lower2 >= 0) {
		t.Fatalf("ranges = [%v, %v] then [%v, %v], want 22.5 inside and the second wider", lower1, upper1, lower2, upper2)
	}

	// The outlook sets each prediction against the demand recorded since: on
	// 20 September the month has sold 99 so far and nothing has closed.
	outlook := decodeFunctionData(t, doFunctionPostIT(t, handler, "/getForecastOutlook", ref), "getForecastOutlook")
	periods, _ := outlook["periods"].([]any)
	if len(periods) != 2 || outlook["tracking"] != nil {
		t.Fatalf("outlook = %#v, want two open periods and no tracking yet", outlook)
	}
	september, _ := periods[0].(map[string]any)
	october, _ := periods[1].(map[string]any)
	if september["label"] != "2026-09" || conv.ToFloat64(september["actual"]) != 99 || september["closed"] != false ||
		conv.ToFloat64(september["predicted"]) != 22.5 || october["actual"] != nil {
		t.Fatalf("outlook periods = %#v", periods)
	}
	if model, _ := outlook["model"].(map[string]any); model["id"] != modelID {
		t.Fatalf("outlook model = %#v", outlook["model"])
	}

	published := decodeFunctionData(t, doFunctionPostIT(t, handler, "/publishForecast", ref), "publishForecast")
	if published["status"] != "published" {
		t.Fatalf("publish status = %v", published["status"])
	}
	assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/publishForecast", ref), "publishForecast(published)")
	train("trainForecastModel(published)") // retraining a published model returns it to trained

	// Legacy embedded payloads are rejected, and another company cannot see the model.
	assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/trainForecastModel",
		map[string]any{"forecastModel": map[string]any{"id": modelID}}), "trainForecastModel(legacy payload)")
	other := residualFunctionHandler(t, tenantID, testutil.FlowTestCompanyID2, "forecasting", entityRepo, register)
	if rec := doFunctionPostIT(t, other, "/trainForecastModel", ref); rec.Code != http.StatusNotFound {
		t.Fatalf("other company train: expected 404, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := doFunctionPostIT(t, other, "/getForecastOutlook", ref); rec.Code != http.StatusNotFound {
		t.Fatalf("other company outlook: expected 404, got %d %s", rec.Code, rec.Body.String())
	}

	// An automatic model picks its method by replaying the history and says
	// which one it kept; a seasonal model without two seasons is refused.
	patch := func(body string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/ForecastModel/"+modelID, bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		entities.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("patch %s: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	patch(`{"model_type":"auto","selected_model_type":"croston"}`)
	auto := decodeFunctionData(t, doFunctionPostIT(t, handler, "/trainForecastModel", ref), "trainForecastModel(auto)")
	autoModel, _ := auto["model"].(map[string]any)
	autoSummary, _ := autoModel["fit_summary"].(map[string]any)
	candidates, _ := autoSummary["candidates"].([]any)
	if autoModel["model_type"] != "auto" || autoModel["selected_model_type"] != autoSummary["method"] ||
		autoModel["selected_model_type"] == "auto" || autoModel["selected_model_type"] == "croston" || len(candidates) == 0 {
		t.Fatalf("auto model = %v / %v, candidates %#v", autoModel["model_type"], autoModel["selected_model_type"], candidates)
	}
	if first, _ := candidates[0].(map[string]any); first["selected"] != true || first["method"] != autoSummary["method"] {
		t.Fatalf("first candidate = %#v, want the selected method", candidates[0])
	}
	patch(`{"model_type":"holt_winters","season_length":12}`)
	if rec := doFunctionPostIT(t, handler, "/trainForecastModel", ref); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("seasonal model over 3 months: expected 422, got %d %s", rec.Code, rec.Body.String())
	}
}

// TestReplenishmentPlanHTTPFlow: a published forecast is planned against its
// product's stock, open purchase orders and buying terms. One unit a day with
// 10 on hand and a 5-day lead time must be ordered at the next review; an
// open order that lands in time covers it; a trained forecast that is not
// published is counted and left out.
func TestReplenishmentPlanHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

	run := uuid.NewString()[:8]
	warehouseID, productID, vendorID, orderID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	southID := uuid.NewString()
	t.Cleanup(func() {
		bg := context.Background()
		defer func() { _, _ = db.Exec(bg, `DELETE FROM warehouses WHERE id = $1`, southID) }()
		_, _ = db.Exec(bg, `DELETE FROM purchase_order_items WHERE purchase_order_id = $1`, orderID)
		_, _ = db.Exec(bg, `DELETE FROM purchase_orders WHERE id = $1`, orderID)
		_, _ = db.Exec(bg, `DELETE FROM forecast_predictions WHERE product_id = $1`, productID)
		_, _ = db.Exec(bg, `DELETE FROM forecast_models WHERE product_id = $1`, productID)
		_, _ = db.Exec(bg, `DELETE FROM stock_levels WHERE product_id = $1`, productID)
		_, _ = db.Exec(bg, `DELETE FROM stock_movements WHERE product_id = $1`, productID)
		_, _ = db.Exec(bg, `DELETE FROM products WHERE id = $1`, productID)
		_, _ = db.Exec(bg, `DELETE FROM vendors WHERE id = $1`, vendorID)
		_, _ = db.Exec(bg, `DELETE FROM warehouses WHERE id = $1`, warehouseID)
	})
	exec := func(what, sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	exec("warehouse", `INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, $4)`,
		warehouseID, tenantID, companyID, "Plan "+run)
	exec("vendor", `INSERT INTO vendors (id, tenant_id, company_id, name, currency) VALUES ($1, $2, $3, $4, 'USD')`,
		vendorID, tenantID, companyID, "Mill "+run)
	exec("product", `INSERT INTO products (id, tenant_id, company_id, name, sku, price, cost_price, supplier_id, lead_time_days, reorder_quantity)
		VALUES ($1, $2, $3, $4, $5, 10, 2.5, $6, 5, 24)`,
		productID, tenantID, companyID, "Rice "+run, "RP-"+run, vendorID)
	exec("stock", `INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_reserved)
		VALUES ($1, $2, $3, $4, $5, 11, 1)`, uuid.NewString(), tenantID, companyID, productID, warehouseID)
	// 30 a month for June, July and August: one unit a day.
	for _, day := range []string{"2026-06-15", "2026-07-15", "2026-08-15"} {
		movedAt, _ := time.Parse("2006-01-02 15:04", day+" 12:00")
		exec("movement", `INSERT INTO stock_movements (id, tenant_id, company_id, product_id, warehouse_id, movement_type, quantity, moved_at)
			VALUES ($1, $2, $3, $4, $5, 'sale', -30, $6)`, uuid.NewString(), tenantID, companyID, productID, warehouseID, movedAt)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	entities := flowEntityHandler(tenantID, companyID, entityRepo)
	created := doEntityPostIT(t, entities, "/ForecastModel/", map[string]any{
		"name": "Rice plan " + run, "product_id": productID, "model_type": "moving_average",
		"period": "month", "history_periods": 3, "horizon_periods": 3, "smoothing_window": 3,
	})
	if created.Code != http.StatusOK && created.Code != http.StatusCreated {
		t.Fatalf("create model: %d %s", created.Code, created.Body.String())
	}
	modelID, _ := decodeFlowData(t, created)["id"].(string)

	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{
		Config: testutil.Config(),
		DB:     db, TxMgr: typedrepo.NewTxManager(db),
		Clock: pluginkit.FixedClock{Fixed: time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)},
	})
	deps.Registry.Register(plugincaps.CapCatalogProductReads, catalogmodule.NewProductReadsPort(db))
	register := func(reg *functions.Registry) {
		forecastingservice.RegisterFunctions(reg, forecastingservice.New(deps))
	}
	handler := residualFunctionHandler(t, tenantID, companyID, "forecasting", entityRepo, register)
	ref := map[string]any{"id": modelID}

	// The fixtures' company may hold other published forecasts: find ours.
	plan := func(op string, payload map[string]any) (map[string]any, map[string]any) {
		t.Helper()
		out := decodeFunctionData(t, doFunctionPostIT(t, handler, "/planReplenishment", payload), op)
		items, _ := out["items"].([]any)
		for _, raw := range items {
			if item, _ := raw.(map[string]any); item["model_id"] == modelID {
				return out, item
			}
		}
		return out, nil
	}

	decodeFunctionData(t, doFunctionPostIT(t, handler, "/trainForecastModel", ref), "trainForecastModel")
	out, item := plan("planReplenishment(trained)", map[string]any{})
	if item != nil || conv.ToFloat64(out["unpublished"]) < 1 {
		t.Fatalf("a trained forecast must be counted and left out: item %#v, unpublished %v", item, out["unpublished"])
	}

	decodeFunctionData(t, doFunctionPostIT(t, handler, "/publishForecast", ref), "publishForecast")
	out, item = plan("planReplenishment", map[string]any{})
	if item == nil {
		t.Fatalf("the published forecast is missing from the plan: %#v", out)
	}
	if out["as_of"] != "2026-09-01" || conv.ToFloat64(out["service_level"]) != 95 ||
		conv.ToFloat64(out["review_days"]) != 7 || conv.ToFloat64(out["cycle_days"]) != 30 {
		t.Fatalf("plan settings = %#v", out)
	}
	// 10 available at 1 a day: the buffer (the three months matched exactly, so
	// none) is breached on day 11, an order takes 5 days, and the next review
	// is too late. Lead time + review + cycle is 42 days: September's 30 units
	// and 12 days of October at 30 over 31 days. 41.61 − 10 rounds up to 32 at 2.50.
	if item["product_name"] != "Rice "+run || item["supplier_id"] != vendorID || item["lead_time_set"] != true ||
		conv.ToFloat64(item["lead_time_days"]) != 5 || item["stale"] != false {
		t.Fatalf("item facts = %#v", item)
	}
	if conv.ToFloat64(item["on_hand"]) != 11 || conv.ToFloat64(item["reserved"]) != 1 || conv.ToFloat64(item["available"]) != 10 ||
		conv.ToFloat64(item["daily_demand"]) != 1 || conv.ToFloat64(item["reorder_point"]) != 12 || conv.ToFloat64(item["order_up_to"]) != 41.6129 {
		t.Fatalf("item levels = %#v", item)
	}
	if item["urgency"] != "order_now" || conv.ToFloat64(item["suggested_quantity"]) != 32 ||
		conv.ToFloat64(item["suggested_value"]) != 80 || item["stockout"] != "2026-09-11" || item["order_by"] != "2026-09-06" {
		t.Fatalf("item action = %#v", item)
	}
	if projection, _ := item["projection"].([]any); len(projection) != 3 {
		t.Fatalf("projection = %#v, want the three forecast months", item["projection"])
	}

	// A longer cycle orders more (72 days: 30 + 30 + 11 of November, less the
	// 10 available); a warehouse with no forecast of its own plans nothing of ours.
	if _, longer := plan("planReplenishment(cycle 60)", map[string]any{"cycle_days": 60}); longer == nil || conv.ToFloat64(longer["suggested_quantity"]) != 61 {
		t.Fatalf("60-day cycle = %#v, want 61", longer)
	}
	if _, scoped := plan("planReplenishment(warehouse)", map[string]any{"warehouse_id": warehouseID}); scoped != nil {
		t.Fatalf("an all-warehouse forecast must not appear in one warehouse's plan: %#v", scoped)
	}
	if rec := doFunctionPostIT(t, handler, "/planReplenishment", map[string]any{"service_level": 100}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("service level 100: expected 422, got %d %s", rec.Code, rec.Body.String())
	}

	// An open order that lands before the shelf empties covers the plan.
	exec("purchase order", `INSERT INTO purchase_orders (id, tenant_id, company_id, supplier_id, status, expected_at)
		VALUES ($1, $2, $3, $4, 'approved', $5)`, orderID, tenantID, companyID, vendorID, time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC))
	exec("purchase order line", `INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, product_id, quantity, received_quantity, unit_price, line_total)
		VALUES ($1, $2, $3, $4, $5, 120, 20, 2.5, 300)`, uuid.NewString(), tenantID, companyID, orderID, productID)
	_, covered := plan("planReplenishment(on order)", map[string]any{})
	if covered == nil || covered["urgency"] != "covered" || conv.ToFloat64(covered["on_order"]) != 100 ||
		conv.ToFloat64(covered["suggested_quantity"]) != 0 || covered["stockout"] != nil {
		t.Fatalf("with 100 on order = %#v, want covered", covered)
	}
	if conv.ToFloat64(covered["on_order_share"]) != 1 || covered["spread_unknown"] != false ||
		conv.ToFloat64(covered["overdue_on_order"]) != 0 || conv.ToFloat64(covered["undated_on_order"]) != 0 {
		t.Fatalf("an only forecast counts the whole order, on its day: %#v", covered)
	}

	// Two warehouses forecast the product, one selling three times the other.
	// A purchase order names no warehouse: each counts its share of the 100,
	// not all of it.
	exec("second warehouse", `INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, $4)`,
		southID, tenantID, companyID, "Plan south "+run)
	for _, day := range []string{"2026-06-16", "2026-07-16", "2026-08-16"} {
		movedAt, _ := time.Parse("2006-01-02 15:04", day+" 12:00")
		exec("south movement", `INSERT INTO stock_movements (id, tenant_id, company_id, product_id, warehouse_id, movement_type, quantity, moved_at)
			VALUES ($1, $2, $3, $4, $5, 'sale', -10, $6)`, uuid.NewString(), tenantID, companyID, productID, southID, movedAt)
	}
	publishFor := func(name, warehouse string) string {
		t.Helper()
		rec := doEntityPostIT(t, entities, "/ForecastModel/", map[string]any{
			"name": name + " " + run, "product_id": productID, "warehouse_id": warehouse, "model_type": "moving_average",
			"period": "month", "history_periods": 3, "horizon_periods": 3, "smoothing_window": 3,
		})
		if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
			t.Fatalf("create %s model: %d %s", name, rec.Code, rec.Body.String())
		}
		id, _ := decodeFlowData(t, rec)["id"].(string)
		decodeFunctionData(t, doFunctionPostIT(t, handler, "/trainForecastModel", map[string]any{"id": id}), "trainForecastModel("+name+")")
		decodeFunctionData(t, doFunctionPostIT(t, handler, "/publishForecast", map[string]any{"id": id}), "publishForecast("+name+")")
		return id
	}
	northModel, southModel := publishFor("North", warehouseID), publishFor("South", southID)
	itemOf := func(op, model string, payload map[string]any) map[string]any {
		t.Helper()
		out := decodeFunctionData(t, doFunctionPostIT(t, handler, "/planReplenishment", payload), op)
		items, _ := out["items"].([]any)
		for _, raw := range items {
			if it, _ := raw.(map[string]any); it["model_id"] == model {
				return it
			}
		}
		return nil
	}
	north, south := itemOf("plan(north)", northModel, map[string]any{}), itemOf("plan(south)", southModel, map[string]any{})
	if north == nil || conv.ToFloat64(north["on_order_share"]) != 0.75 || conv.ToFloat64(north["on_order"]) != 75 {
		t.Fatalf("north = %#v, want three quarters of the 100 on order", north)
	}
	if south == nil || conv.ToFloat64(south["on_order_share"]) != 0.25 || conv.ToFloat64(south["on_order"]) != 25 {
		t.Fatalf("south = %#v, want a quarter of the 100 on order", south)
	}
	// The plan of one warehouse counts the same share as the plan of all.
	if alone := itemOf("plan(north only)", northModel, map[string]any{"warehouse_id": warehouseID}); alone == nil ||
		conv.ToFloat64(alone["on_order"]) != 75 {
		t.Fatalf("north in its own plan = %#v, want 75 on order", alone)
	}

	// A model trained before its errors were measured holds no buffer, and says so.
	exec("forget the fit", `UPDATE forecast_models SET fit_summary = NULL WHERE id = $1`, northModel)
	if legacy := itemOf("plan(no fit summary)", northModel, map[string]any{}); legacy == nil || legacy["spread_unknown"] != true ||
		conv.ToFloat64(legacy["safety_stock"]) != 0 {
		t.Fatalf("a model without a measured spread = %#v", legacy)
	}
	// A model moved to other stock after training has no predictions for it:
	// it is left out and counted, and the product's orders go to who is left.
	exec("move the model", `UPDATE forecast_models SET warehouse_id = NULL WHERE id = $1`, southModel)
	moved := decodeFunctionData(t, doFunctionPostIT(t, handler, "/planReplenishment", map[string]any{}), "plan(moved model)")
	if conv.ToFloat64(moved["outdated"]) < 1 {
		t.Fatalf("outdated = %v, want the moved model counted", moved["outdated"])
	}
	if gone := itemOf("plan(moved model)", southModel, map[string]any{}); gone != nil {
		t.Fatalf("a model with predictions for other stock is planned: %#v", gone)
	}
	if only := itemOf("plan(north alone)", northModel, map[string]any{}); only == nil || conv.ToFloat64(only["on_order"]) != 100 {
		t.Fatalf("north once south is out = %#v, want the whole order", only)
	}

	other := residualFunctionHandler(t, tenantID, testutil.FlowTestCompanyID2, "forecasting", entityRepo, register)
	otherOut := decodeFunctionData(t, doFunctionPostIT(t, other, "/planReplenishment", map[string]any{}), "planReplenishment(other company)")
	otherItems, _ := otherOut["items"].([]any)
	for _, raw := range otherItems {
		if it, _ := raw.(map[string]any); it["model_id"] == modelID {
			t.Fatal("another company must not see this forecast in its plan")
		}
	}
}

func TestExportHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config()})
	exportRoutes := func(maxRows int64) http.Handler {
		r := chi.NewRouter()
		r.Route("/export", func(r chi.Router) {
			exporthttp.NewRoutes(exportservice.NewService(deps, maxRows), permissiveIntegrationAuthPort{}).Mount(r)
		})
		return testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-export", "tenant_admin")(r)
	}
	post := func(h http.Handler, body map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/export/", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	rec := post(exportRoutes(100000), map[string]any{"entity_name": "Product", "format": "csv"})
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("export Product csv: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := post(exportRoutes(100000), map[string]any{"entity_name": "", "format": "csv"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("export without entity: status=%d", rec.Code)
	}
	// More rows than the limit: refused, nothing written.
	if _, err := db.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, sku) VALUES ($1, $2, $3, 'Export limit A', $4), ($5, $2, $3, 'Export limit B', $6)`,
		uuid.NewString(), tenantID, companyID, "EXP-"+uuid.NewString()[:8], uuid.NewString(), "EXP-"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed products: %v", err)
	}
	if rec := post(exportRoutes(1), map[string]any{"entity_name": "Product", "format": "csv"}); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("over-limit export: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDashboardHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("listWidgetTypes returns catalog payload", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		entityRepo := repository.NewPostgresEntityRepository(db)
		deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config()})
		dashSvc := dashboardservice.NewService(deps)
		cfgSvc := dashboardservice.NewConfigService(deps, dashSvc)
		handler := residualFunctionHandler(t, tenantID, companyID, "dashboard", entityRepo, func(reg *functions.Registry) {
			dashboard.RegisterFunctions(reg, dashSvc, cfgSvc)
		})
		rec := doFunctionPostIT(t, handler, "/listWidgetTypes", map[string]any{
			"tenant_id": tenantID,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("listWidgetTypes status=%d body=%s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode listWidgetTypes response: %v", err)
		}
		data, ok := resp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data in listWidgetTypes response, got %#v", resp)
		}
		types, ok := data["types"].([]any)
		if !ok || len(types) == 0 {
			t.Fatalf("expected non-empty widget types, got %#v", data)
		}
	})

	t.Run("listWidgetTypes rejects invalid JSON body", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		entityRepo := repository.NewPostgresEntityRepository(db)
		deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config()})
		dashSvc := dashboardservice.NewService(deps)
		cfgSvc := dashboardservice.NewConfigService(deps, dashSvc)
		handler := residualFunctionHandler(t, tenantID, companyID, "dashboard", entityRepo, func(reg *functions.Registry) {
			dashboard.RegisterFunctions(reg, dashSvc, cfgSvc)
		})
		req := httptest.NewRequest(http.MethodPost, "/listWidgetTypes", bytes.NewReader([]byte(`{not-json`)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assertFlowHTTPFailure(t, rec, "listWidgetTypes")
	})
}

func TestHRHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("createLeaveRequest for in-scope employee", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

		mockRepo := testutil.NewMockEntityRepository()
		mockRepo.Seed("Employee", map[string]any{
			"id": "emp-hr-flow-1", "tenant_id": tenantID, "company_id": companyID, "name": "Alex",
		})
		mockRepo.Seed("LeaveType", map[string]any{"id": "lt-1", "tenant_id": tenantID, "company_id": companyID, "name": "Annual", "is_paid": true, "days_per_year": 21})
		mockRepo.Seed("Company", map[string]any{"id": companyID, "tenant_id": tenantID})
		mockRepo.ListFilterFunc = func(entity string, filters map[string]any, items []map[string]any) []map[string]any {
			return items
		}
		deps := httpTestDepsWith(crud.NewCRUDPort(mockRepo), pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: typedrepo.NewTxManager(db)})
		entityRepo := repository.NewPostgresEntityRepository(db)
		handler := residualFunctionHandler(t, tenantID, companyID, "hr", entityRepo, func(reg *functions.Registry) {
			hrservice.RegisterFunctions(reg, hrservice.NewService(deps))
		})

		start := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
		rec := doFunctionPostIT(t, handler, "/createLeaveRequest", map[string]any{
			"employee_id": "emp-hr-flow-1", "leave_type_id": "lt-1",
			"start_date": start, "end_date": start.AddDate(0, 0, 2), "reason": "flow-test",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("createLeaveRequest status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("createLeaveRequest rejects missing employee_id", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		mockRepo := testutil.NewMockEntityRepository()
		deps := httpTestDepsWith(crud.NewCRUDPort(mockRepo), pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: typedrepo.NewTxManager(db)})
		entityRepo := repository.NewPostgresEntityRepository(db)
		handler := residualFunctionHandler(t, tenantID, companyID, "hr", entityRepo, func(reg *functions.Registry) {
			hrservice.RegisterFunctions(reg, hrservice.NewService(deps))
		})
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/createLeaveRequest", map[string]any{
			"leave_type_id": "lt-1", "reason": "missing employee",
		}), "createLeaveRequest")
	})
}

func TestGiftCardsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	// The entity API saves a card through the gift card service, as the app
	// wires it: the card starts empty and the server dates the issue.
	t.Run("create and list GiftCard", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
		svc := giftcardsservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: typedrepo.NewTxManager(db), DB: db}),
			giftcardsrepo.NewRepository(db),
		)
		reg := crud.NewServiceRegistry()
		giftcardsmodule.RegisterCRUDServices(reg.Binder(), svc)
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-giftcards", "tenant_admin")(
			adaptershttp.NewEntityHandler(crudPort, testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).WithRegistry(reg).Routes(),
		)
		cardID := uuid.NewString()
		cardNumber := "GC-FLOW-" + cardID[:8]
		t.Cleanup(func() {
			bg := context.Background()
			_, _ = db.Exec(bg, `DELETE FROM gift_card_transactions WHERE gift_card_id = $1`, cardID)
			_, _ = db.Exec(bg, `DELETE FROM gift_cards WHERE id = $1`, cardID)
		})

		funded := doEntityPostIT(t, handler, "/GiftCard/", map[string]any{
			"id": uuid.NewString(), "card_number": cardNumber, "initial_balance": 50.0, "balance": 50.0, "status": "active", "currency": "USD",
		})
		if funded.Code != http.StatusUnprocessableEntity {
			t.Fatalf("create a funded GiftCard: expected 422, got %d body=%s", funded.Code, funded.Body.String())
		}
		created := doEntityPostIT(t, handler, "/GiftCard/", map[string]any{
			"id": cardID, "card_number": cardNumber, "status": "active", "currency": "USD",
		})
		if created.Code != http.StatusCreated && created.Code != http.StatusOK {
			t.Fatalf("create GiftCard: expected 201/200, got %d body=%s", created.Code, created.Body.String())
		}
		var status string
		var balance float64
		var issued *time.Time
		if err := db.QueryRow(ctx, `SELECT status, balance::float8, issued_date FROM gift_cards WHERE id = $1`, cardID).Scan(&status, &balance, &issued); err != nil {
			t.Fatalf("read card: %v", err)
		}
		if status != "ACTIVE" || balance != 0 || issued == nil || time.Since(*issued) > time.Minute {
			t.Fatalf("stored card = %s / %v / issued %v, want ACTIVE, empty and issued now", status, balance, issued)
		}
		if list := doEntityPostIT(t, handler, "/GiftCard/list", nil); list.Code != http.StatusOK {
			t.Fatalf("list GiftCard: expected 200, got %d body=%s", list.Code, list.Body.String())
		}
	})
	t.Run("rejects invalid entity and invalid body", func(t *testing.T) {
		runResidualEntityRejects(t, "GiftCard")
	})
}

func TestVendorsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	// The lifecycle functions persist through Vendor's CRUD service in the
	// process-wide entity registry, which the module binds when its routes
	// mount. Bind it on a registry of this test's own: that registry keeps the
	// first service per entity, and without one activateVendor is a 500.
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	vendorsmodule.NewModule(deps).RegisterRoutes(chi.NewRouter())
	svc := vendorsservice.New(deps)
	handler := residualFunctionHandler(t, tenantID, companyID, "vendors", entityRepo, func(reg *functions.Registry) {
		vendorsservice.RegisterFunctions(reg, svc)
	})
	// Vendor names are unique per company and the fixture company is shared
	// across runs.
	vendorID := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO vendors (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, $4, 'inactive')`,
		vendorID, tenantID, companyID, "IT Vendor "+vendorID[:8]); err != nil {
		t.Fatalf("seed vendor: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DELETE FROM vendors WHERE id = $1`, vendorID) })
	status := func() string {
		t.Helper()
		var s string
		if err := db.QueryRow(ctx, `SELECT status FROM vendors WHERE id = $1`, vendorID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	ref := map[string]any{"id": vendorID}

	t.Run("activate, suspend and reactivate a stored vendor", func(t *testing.T) {
		for _, step := range []struct{ fn, want string }{
			{"activateVendor", "active"}, {"suspendVendor", "suspended"}, {"activateVendor", "active"},
		} {
			out := decodeFunctionData(t, doFunctionPostIT(t, handler, "/"+step.fn, ref), step.fn)
			if out["status"] != step.want || status() != step.want {
				t.Fatalf("%s: result %v, stored %s, want %s", step.fn, out["status"], status(), step.want)
			}
		}
	})

	t.Run("activateVendor rejects an already active vendor", func(t *testing.T) {
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/activateVendor", ref), "activateVendor")
	})

	t.Run("a contract's vendor must be a vendor of the company", func(t *testing.T) {
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
		if err := svc.NormalizeContractCreate(scoped, map[string]any{"contract_number": "C-IT", "vendor_id": vendorID}); err != nil {
			t.Fatalf("known vendor: %v", err)
		}
		if err := svc.NormalizeContractCreate(scoped, map[string]any{"contract_number": "C-IT", "vendor_id": uuid.NewString()}); err == nil {
			t.Fatal("an unknown vendor must be refused")
		}
	})
}

func TestB2BHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	customerID := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name)
		VALUES ($1, $2, $3, 'B2B contract lifecycle')`, customerID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	run := customerID[:8]

	t.Run("activateContract then terminateContract", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "b2b", "B2bContract", map[string]any{
			"contract_number": "B2B-FLOW-" + run, "customer_id": customerID, "status": "draft",
		}, func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
			b2bservice.RegisterFunctions(reg, b2bservice.New(deps))
		})
		active := decodeFunctionData(t, doFunctionPostIT(t, handler, "/activateContract", map[string]any{"id": id}), "activateContract")
		if active["status"] != "active" {
			t.Fatalf("expected status active, got %#v", active["status"])
		}
		terminated := decodeFunctionData(t, doFunctionPostIT(t, handler, "/terminateContract", map[string]any{
			"id": id, "reason": "expired",
		}), "terminateContract")
		if terminated["status"] != "terminated" {
			t.Fatalf("expected status terminated, got %#v", terminated["status"])
		}
	})

	t.Run("activateContract rejects active contract", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "b2b", "B2bContract", map[string]any{
			"contract_number": "B2B-ACTIVE-" + run, "customer_id": customerID, "status": "active",
		}, func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
			b2bservice.RegisterFunctions(reg, b2bservice.New(deps))
		})
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/activateContract", map[string]any{"id": id}), "activateContract")
	})
}

func TestBookingsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	register := func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
		bookingsservice.RegisterFunctions(reg, bookingsservice.New(deps))
	}

	t.Run("confirmBooking then cancelBooking", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "bookings", "Appointment", map[string]any{
			"appointment_start": "2026-07-01T10:00:00Z", "status": "draft",
		}, register)
		confirmed := decodeFunctionData(t, doFunctionPostIT(t, handler, "/confirmBooking", map[string]any{"id": id}), "confirmBooking")
		if confirmed["status"] != "confirmed" {
			t.Fatalf("expected status confirmed, got %#v", confirmed["status"])
		}
		cancelled := decodeFunctionData(t, doFunctionPostIT(t, handler, "/cancelBooking", map[string]any{
			"id": id, "reason": "reschedule",
		}), "cancelBooking")
		if cancelled["status"] != "cancelled" {
			t.Fatalf("expected status cancelled, got %#v", cancelled["status"])
		}
	})

	t.Run("confirmBooking rejects completed appointment", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "bookings", "Appointment", map[string]any{
			"appointment_start": "2026-07-01T10:00:00Z", "status": "completed",
		}, register)
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/confirmBooking", map[string]any{"id": id}), "confirmBooking")
	})
}

func TestReservationsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	register := func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
		reservationsservice.RegisterFunctions(reg, reservationsservice.New(deps))
	}

	t.Run("confirmReservation then cancelReservation", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "reservations", "Reservation", map[string]any{
			"reservation_time": "2026-07-01T19:00:00Z", "party_size": 4, "status": "pending",
		}, register)
		confirmed := decodeFunctionData(t, doFunctionPostIT(t, handler, "/confirmReservation", map[string]any{"id": id}), "confirmReservation")
		if confirmed["status"] != "confirmed" {
			t.Fatalf("expected status confirmed, got %#v", confirmed["status"])
		}
		cancelled := decodeFunctionData(t, doFunctionPostIT(t, handler, "/cancelReservation", map[string]any{
			"id": id, "reason": "guest request",
		}), "cancelReservation")
		if cancelled["status"] != "cancelled" {
			t.Fatalf("expected status cancelled, got %#v", cancelled["status"])
		}
	})

	t.Run("confirmReservation rejects confirmed reservation", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "reservations", "Reservation", map[string]any{
			"reservation_time": "2026-07-01T19:00:00Z", "party_size": 2, "status": "confirmed",
		}, register)
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/confirmReservation", map[string]any{"id": id}), "confirmReservation")
	})
}

func TestRMAHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	register := func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
		rmaservice.RegisterFunctions(reg, rmaservice.New(deps))
	}

	t.Run("submit then approve RMA request", func(t *testing.T) {
		requestID := uuid.NewString()
		handler, id := lifecycleFlowHandler(t, "rma", "RmaRequest", map[string]any{
			"id": requestID, "reason": "defective", "status": "draft",
		}, func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
			tenantID, companyID := testutil.FlowTestTenantUUID, testutil.FlowTestCompanyID
			ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: tenantID, CompanyID: companyID})
			productID := uuid.NewString()
			if _, err := deps.CRUD.Create(ctx, "Product", map[string]any{
				"id": productID, "tenant_id": tenantID, "company_id": companyID, "name": "Defective item", "sku": productID,
			}); err != nil {
				t.Fatal(err)
			}
			item := map[string]any{
				"tenant_id": tenantID, "company_id": companyID, "rma_request_id": requestID,
				"product_id": productID, "product_name": "Defective item", "quantity": 1, "unit_price": 12,
			}
			if err := rmaservice.NormalizeRmaItemCreate(ctx, item); err != nil {
				t.Fatal(err)
			}
			if _, err := deps.CRUD.Create(ctx, "RmaItem", item); err != nil {
				t.Fatal(err)
			}
			register(reg, deps)
		})
		submitted := decodeFunctionData(t, doFunctionPostIT(t, handler, "/submitRmaRequest", map[string]any{"id": id}), "submitRmaRequest")
		if submitted["status"] != "submitted" {
			t.Fatalf("expected status submitted, got %#v", submitted["status"])
		}
		approved := decodeFunctionData(t, doFunctionPostIT(t, handler, "/approveRmaRequest", map[string]any{"id": id}), "approveRmaRequest")
		if approved["status"] != "approved" {
			t.Fatalf("expected status approved, got %#v", approved["status"])
		}
	})

	t.Run("approveRmaRequest rejects draft request", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "rma", "RmaRequest", map[string]any{"reason": "defective", "status": "draft"}, register)
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/approveRmaRequest", map[string]any{"id": id}), "approveRmaRequest")
	})
}

func TestTimesheetsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	register := func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
		timesheetsservice.RegisterFunctions(reg, timesheetsservice.New(deps))
	}

	t.Run("submit then approve timesheet", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "timesheets", "Timesheet", map[string]any{"name": "Week 28", "status": "draft"}, register)
		submitted := decodeFunctionData(t, doFunctionPostIT(t, handler, "/submitTimesheet", map[string]any{"id": id}), "submitTimesheet")
		if submitted["status"] != "submitted" {
			t.Fatalf("expected status submitted, got %#v", submitted["status"])
		}
		approved := decodeFunctionData(t, doFunctionPostIT(t, handler, "/approveTimesheet", map[string]any{"id": id}), "approveTimesheet")
		if approved["status"] != "approved" {
			t.Fatalf("expected status approved, got %#v", approved["status"])
		}
	})

	t.Run("submitTimesheet rejects already submitted timesheet", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "timesheets", "Timesheet", map[string]any{"name": "Week 28", "status": "submitted"}, register)
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/submitTimesheet", map[string]any{"id": id}), "submitTimesheet")
	})
}
