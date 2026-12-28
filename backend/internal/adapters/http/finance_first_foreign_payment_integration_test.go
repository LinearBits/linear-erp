//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestFirstForeignInvoicePaymentHTTP(t *testing.T) {
	db, ctx, cancel := openAppSessionFlowDB(t)
	defer cancel()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Payment Tenant", "Payment Co")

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
	handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-payments", "tenant_admin")(
		adaptershttp.NewEntityHandler(port, tx, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).WithRegistry(reg).Routes(),
	)
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "tenant_admin", UserID: "it-payments"})
	if _, err := fin.SeedChartOfAccounts(scope, financetypes.SeedChartOfAccountsRequest{}); err != nil {
		t.Fatal(err)
	}
	_, err := port.Update(scope, "Company", companyID, map[string]any{"settings": map[string]any{"document_currencies": []string{"KWD"}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO exchange_rates (id, tenant_id, company_id, from_currency, to_currency, rate, effective_date) VALUES ($1,$3,$4,'KWD','USD',1,'2026-01-01'),($2,$3,$4,'KWD','USD',1.20,'2026-01-15')`, uuid.NewString(), uuid.NewString(), tenantID, companyID)
	if err != nil {
		t.Fatal(err)
	}
	post := func(path string, body map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/"+path+"/", bytes.NewReader(b)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	for _, tc := range []struct{ kind, doc, party, field, name, control string }{
		{"receipt", "sales", "Customer", "customer_id", "full_name", "accounts_receivable"},
		{"disbursement", "purchase", "Vendor", "supplier_id", "name", "accounts_payable"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			partyID, docID := uuid.NewString(), uuid.NewString()
			_, err := port.Create(scope, tc.party, map[string]any{"id": partyID, "tenant_id": tenantID, "company_id": companyID, tc.name: "First counterparty"})
			if err != nil {
				t.Fatal(err)
			}
			rec := post("Invoice", map[string]any{"id": docID, tc.field: partyID, "invoice_type": tc.doc, "currency": "KWD", "status": "sent", "invoice_date": "2026-01-10", "items": []any{map[string]any{"description": "Service", "quantity": 1, "unit_price": 100}}})
			if rec.Code != http.StatusCreated {
				t.Fatalf("issue document: %d %s", rec.Code, rec.Body.String())
			}
			for _, pay := range []struct {
				amount   float64
				currency string
				accepted bool
			}{
				{10, "USD", false}, {1.2345, "", false}, {10.125, "", true}, {89.875, "", true},
			} {
				paymentID := uuid.NewString()
				row := map[string]any{"id": paymentID, "payment_type": tc.kind, "payment_method": "bank_transfer", "paid_at": "2026-01-20T10:00:00Z", "amount": pay.amount, "reference_type": "invoice", "reference_id": docID, "status": "completed"}
				if pay.currency != "" {
					row["currency"] = pay.currency
				}
				got := post("Payment", row)
				if !pay.accepted {
					if got.Code != http.StatusUnprocessableEntity {
						t.Fatalf("invalid payment %v: %d %s", pay, got.Code, got.Body.String())
					}
					continue
				}
				if got.Code != http.StatusCreated {
					t.Fatalf("pay %v: %d %s", pay.amount, got.Code, got.Body.String())
				}
				var currency string
				var exchange float64
				if err := db.QueryRow(ctx, `SELECT currency, exchange_rate FROM payments WHERE id=$1`, paymentID).Scan(&currency, &exchange); err != nil || currency != "KWD" || exchange != 1.2 {
					t.Fatalf("payment: currency %s rate %v error %v", currency, exchange, err)
				}
			}
			var status string
			var due, paid, control, exchange float64
			var payments int
			if err := db.QueryRow(ctx, `SELECT status,balance_due,amount_paid FROM invoices WHERE id=$1`, docID).Scan(&status, &due, &paid); err != nil || status != "paid" || due != 0 || paid != 100 {
				t.Fatalf("%s due %v paid %v err %v", status, due, paid, err)
			}
			err = db.QueryRow(ctx, `
				SELECT count(DISTINCT p.id), coalesce(sum(l.credit-l.debit) FILTER (WHERE a.account_subtype=$2),0),
					coalesce(sum(l.credit-l.debit) FILTER (WHERE a.account_subtype='exchange_gain_loss'),0)
				FROM payments p JOIN journals j ON j.reference_id=p.id AND j.reference_type='payment'
				JOIN transaction_ledgers l ON l.journal_id=j.id JOIN chart_of_accounts a ON a.id=l.account_id
				WHERE p.reference_id=$1`, docID, tc.control).Scan(&payments, &control, &exchange)
			sign := 1.0
			if tc.kind == "disbursement" {
				sign = -1
			}
			if err != nil || payments != 2 || control != sign*100 || exchange != sign*20 {
				t.Fatalf("journals: posted payments %d control %v FX %v error %v", payments, control, exchange, err)
			}
		})
	}
}
