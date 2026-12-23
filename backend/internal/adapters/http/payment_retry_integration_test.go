//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A payment resent after its answer was lost stays one payment with one
// journal: under the same Idempotency-Key header after a restart, and under the
// same idempotency_key with a new header, which is what a reloaded page sends.
func TestResentPaymentIsRecordedOnce(t *testing.T) {
	db, ctx, cancel := openAppSessionFlowDB(t)
	defer cancel()
	repo := repository.NewPostgresEntityRepository(db)
	port := crud.NewCRUDPort(repo)
	tx := typedrepo.NewTxManager(db)
	deps := httpTestDepsWith(port, pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: tx, DB: db, Audit: crud.NewRepoAuditWriter(repo)})
	fin := financeservice.NewService(deps, finrepo.NewRepository(db))
	registerIntegrationFinancePosting(deps.Registry, fin, port, db, tx)
	registerIntegrationCorePorts(deps)
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	reg := crud.NewServiceRegistry()
	financemodule.RegisterCRUDServices(reg.Binder(), fin)
	routes := adaptershttp.NewEntityHandler(port, tx, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).WithRegistry(reg).Routes()

	type shop struct {
		tenantID, companyID, customerID string
		handler                         http.Handler
	}
	// Every call builds the middleware again, as a restarted server does.
	open := func(tenantID string) shop {
		t.Helper()
		s := shop{tenantID: tenantID, companyID: uuid.NewString(), customerID: uuid.NewString()}
		testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, s.companyID, "Retry Tenant", "Retry Co")
		scope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: s.companyID, Role: "tenant_admin", UserID: "it-retry"})
		if _, err := fin.SeedChartOfAccounts(scope, financetypes.SeedChartOfAccountsRequest{}); err != nil {
			t.Fatal(err)
		}
		if _, err := port.Create(scope, "Customer", map[string]any{"id": s.customerID, "tenant_id": tenantID, "company_id": s.companyID, "full_name": "Regular"}); err != nil {
			t.Fatal(err)
		}
		return s
	}
	post := func(s shop, headerKey string, body map[string]any) (int, map[string]any) {
		payload := map[string]any{
			"payment_type": "receipt", "payment_method": "cash", "status": "completed",
			"paid_at": "2026-12-20T10:00:00Z", "amount": 40, "customer_id": s.customerID,
		}
		for k, v := range body {
			payload[k] = v
		}
		b, err := json.Marshal(payload)
		if err != nil {
			t.Error(err)
			return 0, nil
		}
		req := httptest.NewRequest(http.MethodPost, "/Payment/", bytes.NewReader(b)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		if headerKey != "" {
			req.Header.Set(platformhttp.IdempotencyKeyHeader, headerKey)
		}
		h := testutil.NewIntegrationScopeMiddleware(s.tenantID, s.companyID, "it-retry", "tenant_admin")(
			platformhttp.IdempotencyMiddleware(nil, db)(routes))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if data, ok := out["data"].(map[string]any); ok {
			out = data
		}
		return rec.Code, out
	}
	books := func(s shop) (payments, journals int) {
		t.Helper()
		if err := db.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM payments WHERE company_id = $1),
			       (SELECT count(*) FROM journals WHERE company_id = $1 AND reference_type = 'payment')`, s.companyID).Scan(&payments, &journals); err != nil {
			t.Fatal(err)
		}
		return payments, journals
	}
	expect := func(s shop, wantPayments, wantJournals int) {
		t.Helper()
		if p, j := books(s); p != wantPayments || j != wantJournals {
			t.Fatalf("%d payments and %d journals, want %d and %d", p, j, wantPayments, wantJournals)
		}
	}

	s := open(uuid.NewString())
	header := uuid.NewString()
	for range 2 {
		if code, body := post(s, header, nil); code != http.StatusCreated {
			t.Fatalf("header key: %d %v", code, body)
		}
	}
	expect(s, 1, 1)

	key := uuid.NewString()
	code, first := post(s, uuid.NewString(), map[string]any{"idempotency_key": key})
	if code != http.StatusCreated || first["id"] == nil {
		t.Fatalf("keyed payment: %d %v", code, first)
	}
	code, again := post(s, uuid.NewString(), map[string]any{"idempotency_key": key})
	if code != http.StatusCreated || again["id"] != first["id"] || again["payment_number"] != first["payment_number"] {
		t.Fatalf("resent payment: %d %v, first %v", code, again, first)
	}
	expect(s, 2, 2)
	if code, body := post(s, uuid.NewString(), map[string]any{"idempotency_key": key, "amount": 41}); code != http.StatusConflict {
		t.Fatalf("another amount under the key: %d %v", code, body)
	}
	if code, body := post(s, "", map[string]any{"idempotency_key": key, "id": uuid.NewString()}); code < 400 || code >= 500 {
		t.Fatalf("an id next to the key: %d %v", code, body)
	}
	expect(s, 2, 2)

	// The series numbers one racing group; the other brings its own number, so
	// only the primary key stands between its requests.
	for i, extra := range []map[string]any{{}, {"payment_number": "OWN-1"}} {
		racing := uuid.NewString()
		var wg sync.WaitGroup
		codes := make([]int, 5)
		for n := range codes {
			body := map[string]any{"idempotency_key": racing}
			maps.Copy(body, extra)
			wg.Go(func() { codes[n], _ = post(s, uuid.NewString(), body) })
		}
		wg.Wait()
		for _, c := range codes {
			if c != http.StatusCreated {
				t.Fatalf("racing requests answered %v", codes)
			}
		}
		expect(s, 3+i, 3+i)
	}

	// Voiding reverses the journal; the key still names the voided payment.
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: s.tenantID, CompanyID: s.companyID, Role: "tenant_admin", UserID: "it-retry"})
	paymentID, _ := first["id"].(string)
	if _, err := fin.VoidPaymentAccounting(scope, financetypes.VoidPaymentAccountingRequest{PaymentID: paymentID, Reason: "entered twice"}); err != nil {
		t.Fatal(err)
	}
	code, voided := post(s, uuid.NewString(), map[string]any{"idempotency_key": key})
	if code != http.StatusCreated || voided["id"] != paymentID || voided["status"] != "voided" {
		t.Fatalf("resent after a void: %d %v", code, voided)
	}
	var net float64
	if err := db.QueryRow(ctx, `SELECT coalesce(sum(l.debit - l.credit), 0) FROM transaction_ledgers l JOIN journals j ON j.id = l.journal_id
		JOIN chart_of_accounts a ON a.id = l.account_id WHERE j.company_id = $1 AND a.account_subtype = 'accounts_receivable'`, s.companyID).Scan(&net); err != nil {
		t.Fatal(err)
	}
	if net != -120 {
		t.Fatalf("receivables moved by %v, want three payments of 40", net)
	}

	for _, neighbour := range []shop{open(s.tenantID), open(uuid.NewString())} {
		code, theirs := post(neighbour, uuid.NewString(), map[string]any{"idempotency_key": key})
		if code != http.StatusCreated || theirs["id"] == paymentID {
			t.Fatalf("another company under the same key: %d %v", code, theirs)
		}
		expect(neighbour, 1, 1)
	}
}
