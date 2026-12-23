//go:build integration

package http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The screens list tax payments and opening balances through the entity
// endpoint, and count the posted set for the setup checklist; both are written
// only by their functions.
func TestTaxPaymentsAndOpeningBalancesAreListedAndReadOnly(t *testing.T) {
	f := newOpeningFixture(t, testPlatformAuthPort{})
	posted := f.post(openingBooks())
	b := f.financeBooks
	b.issue("2026-02-10", 1000, map[string]any{"customer_id": f.customer})
	filed := crud.Stringify(b.generateReturn("2026-01-01", "2026-03-31")["id"])
	b.mustCall("submitTaxReport", map[string]any{"id": filed})
	b.mustCall("payTaxReturn", map[string]any{"id": filed, "idempotency_key": uuid.NewString(), "amount": 40, "payment_account_id": "1010", "reference": "T-1", "payment_date": "2026-04-10"})

	reg := crud.NewServiceRegistry()
	financemodule.RegisterCRUDServices(reg.Binder(), b.fin)
	serve := func(tenantID, companyID, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-accountant", "tenant_admin")(
			adaptershttp.NewEntityHandler(b.crud, b.deps.TxMgr, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).WithRegistry(reg).Routes(),
		)
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(b.ctx)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	list := func(tenantID, companyID, entity, filters string) []map[string]any {
		t.Helper()
		rec := serve(tenantID, companyID, http.MethodPost, "/"+entity+"/list", `{"size":20,"filters":`+filters+`}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("list %s: %d %s", entity, rec.Code, rec.Body.String())
		}
		var page struct {
			Items []map[string]any `json:"items"`
			Data  []map[string]any `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatalf("list %s: %v in %s", entity, err, rec.Body.String())
		}
		return append(page.Items, page.Data...)
	}

	if rows := list(b.tenantID, b.companyID, "OpeningBalance", `{"status":"posted"}`); len(rows) != 1 || rows[0]["id"] != posted["id"] {
		t.Fatalf("posted opening balances = %+v, want the one set", rows)
	}
	if rows := list(b.tenantID, b.companyID, "OpeningBalance", `{"status":"draft"}`); len(rows) != 0 {
		t.Fatalf("draft opening balances = %+v, want none", rows)
	}
	if rows := list(b.tenantID, b.companyID, "TaxPayment", `{"tax_report_id":"`+filed+`"}`); len(rows) != 1 || amount(rows[0], "amount") != 40 {
		t.Fatalf("tax payments = %+v, want the one of 40", rows)
	}
	other := newFinanceBooks(t, testPlatformAuthPort{})
	for _, entity := range []string{"OpeningBalance", "TaxPayment"} {
		if rows := list(other.tenantID, other.companyID, entity, `{}`); len(rows) != 0 {
			t.Fatalf("another tenant lists %s = %+v", entity, rows)
		}
		if rec := serve(b.tenantID, b.companyID, http.MethodPost, "/"+entity+"/", `{"status":"posted","amount":1}`); rec.Code < 400 || rec.Code >= 500 {
			t.Fatalf("a direct write of %s = %d %s, want it refused", entity, rec.Code, rec.Body.String())
		}
	}
}
