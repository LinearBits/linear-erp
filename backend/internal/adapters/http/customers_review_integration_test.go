//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/customers"
	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestCustomerNumbersAndPurchaseFigures: a new customer gets the next number
// of its company's series (an imported one keeps its own), and a profile save
// cannot rewrite the purchase figures the sales history keeps.
func TestCustomerNumbersAndPurchaseFigures(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	svc := customersservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)}))
	reg := crud.NewServiceRegistry()
	customers.RegisterCRUDServices(reg.Binder(), svc)
	handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-customers-user", "tenant_admin")(
		adaptershttp.NewEntityHandler(crudPort, typedrepo.NewTxManager(db), nil, testutil.BusOutbox{}, testPlatformAuthPort{}).WithRegistry(reg).Routes(),
	)
	send := func(method, path string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	var ids []string
	t.Cleanup(func() { _, _ = db.Exec(ctx, `DELETE FROM customers WHERE id = ANY($1)`, ids) })
	create := func(body map[string]any) map[string]any {
		t.Helper()
		rec := send(http.MethodPost, "/Customer", body)
		if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Fatalf("create customer: %d %s", rec.Code, rec.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if data, ok := out["data"].(map[string]any); ok {
			out = data
		}
		ids = append(ids, out["id"].(string))
		return out
	}
	number := func(id string) string {
		var n string
		if err := db.QueryRow(ctx, `SELECT COALESCE(customer_number,'') FROM customers WHERE id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	s := uuid.NewString()[:8]

	first := create(map[string]any{"full_name": "Numbered " + s, "total_purchases": 99999, "total_orders": 40})
	second := create(map[string]any{"full_name": "Numbered next " + s})
	a, b := number(first["id"].(string)), number(second["id"].(string))
	if !strings.HasPrefix(a, "CUS-") || !strings.HasPrefix(b, "CUS-") || a >= b {
		t.Fatalf("numbers %q then %q, want two CUS- numbers in order", a, b)
	}
	imported := create(map[string]any{"full_name": "Imported " + s, "customer_number": " OLD-" + s + " "})
	if got := number(imported["id"].(string)); got != "OLD-"+s {
		t.Fatalf("imported customer number = %q, want its own", got)
	}

	var orders int
	var purchases float64
	if err := db.QueryRow(ctx, `SELECT COALESCE(total_orders,0), COALESCE(total_purchases,0) FROM customers WHERE id = $1`, first["id"]).Scan(&orders, &purchases); err != nil {
		t.Fatal(err)
	}
	if orders != 0 || purchases != 0 {
		t.Fatalf("a create set the purchase figures: %d orders, %.2f", orders, purchases)
	}
	if rec := send(http.MethodPut, "/Customer/"+first["id"].(string), map[string]any{"full_name": "Numbered " + s, "total_purchases": 5, "last_purchase_date": "2026-01-01T00:00:00Z"}); rec.Code >= 300 {
		t.Fatalf("update: %d %s", rec.Code, rec.Body.String())
	}
	var last *string
	if err := db.QueryRow(ctx, `SELECT COALESCE(total_purchases,0), last_purchase_date::text FROM customers WHERE id = $1`, first["id"]).Scan(&purchases, &last); err != nil {
		t.Fatal(err)
	}
	if purchases != 0 || last != nil {
		t.Fatalf("a profile save rewrote the purchase figures: %.2f, %v", purchases, last)
	}
}
