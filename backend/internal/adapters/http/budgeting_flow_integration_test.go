//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	budgetingservice "github.com/LinearBits/linear-erp/internal/modules/budgeting/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestBudgetingHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("approve budget and lines, lock, close", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		budgetID, lineID := testutil.SeedBudgetLineFixture(ctx, t, db, tenantID, companyID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		budgetingSvc := budgetingservice.New(httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config()}))

		registry := functions.NewRegistry()
		budgetingservice.RegisterFunctions(registry, budgetingSvc)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-budget-user", "tenant_admin")(fh.Routes())

		// The frontend sends only the id; the stored row is transitioned.
		call := func(fn, id string) (int, map[string]any) {
			body, _ := json.Marshal(map[string]any{"id": id})
			req := httptest.NewRequest(http.MethodPost, "/"+fn, bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			var resp map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &resp)
			data, _ := resp["data"].(map[string]any)
			return rec.Code, data
		}
		steps := []struct {
			fn, id, want string
		}{
			{"approveBudgetLine", lineID, "approved"},
			{"approveBudget", budgetID, "approved"},
			{"lockBudgetLine", lineID, "locked"},
			{"closeBudget", budgetID, "closed"},
		}
		for _, st := range steps {
			code, data := call(st.fn, st.id)
			if code != http.StatusOK || data["status"] != st.want {
				t.Fatalf("%s: status=%d data=%#v, want %s", st.fn, code, data, st.want)
			}
		}
		if code, _ := call("approveBudget", budgetID); code == http.StatusOK {
			t.Fatal("a closed budget was approved again")
		}

		var lineStatus, budgetStatus string
		var total float64
		if err := db.QueryRow(ctx, `SELECT bl.status, b.status, b.total_amount::float8 FROM budget_lines bl
			JOIN budgets b ON b.id = bl.budget_id WHERE bl.id = $1`, lineID).Scan(&lineStatus, &budgetStatus, &total); err != nil {
			t.Fatalf("fetch persisted budget: %v", err)
		}
		if lineStatus != "locked" || budgetStatus != "closed" || total != 5000 {
			t.Fatalf("persisted line %q budget %q total %v", lineStatus, budgetStatus, total)
		}
	})

	t.Run("lockBudgetLine rejects draft budget line", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		_, lineID := testutil.SeedBudgetLineFixture(ctx, t, db, tenantID, companyID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		budgetingSvc := budgetingservice.New(httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config()}))

		registry := functions.NewRegistry()
		budgetingservice.RegisterFunctions(registry, budgetingSvc)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-budget-user", "tenant_admin")(fh.Routes())

		body, _ := json.Marshal(map[string]any{"id": lineID})
		req := httptest.NewRequest(http.MethodPost, "/lockBudgetLine", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code == http.StatusOK {
			t.Fatalf("expected lockBudgetLine to fail for draft line, got 200 body=%s", rec.Body.String())
		}
	})
}
