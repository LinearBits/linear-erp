//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	budgetingservice "github.com/LinearBits/linear-erp/internal/modules/budgeting/service"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/stockfacts"
	"github.com/LinearBits/linear-erp/internal/modules/customers/accountsport"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	loyaltymodule "github.com/LinearBits/linear-erp/internal/modules/loyalty"
	loyaltyrepo "github.com/LinearBits/linear-erp/internal/modules/loyalty/repository"
	loyaltyservice "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	posmodule "github.com/LinearBits/linear-erp/internal/modules/pos"
	taxmodule "github.com/LinearBits/linear-erp/internal/modules/tax"
	taxrepo "github.com/LinearBits/linear-erp/internal/modules/tax/repository"
	taxservice "github.com/LinearBits/linear-erp/internal/modules/tax/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// assertFlowHTTPFailure expects a non-200 status, or a 200 body that reports
// success:false / an error field (soft-failure shape used by some functions).
func assertFlowHTTPFailure(t *testing.T, rec *httptest.ResponseRecorder, op string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		return
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("expected %s to fail, got 200 with undecodable body=%s", op, rec.Body.String())
	}
	if success, ok := body["success"].(bool); ok && !success {
		return
	}
	if body["error"] != nil {
		return
	}
	if data, ok := body["data"].(map[string]any); ok {
		if success, ok := data["success"].(bool); ok && !success {
			return
		}
		if data["error"] != nil {
			return
		}
	}
	t.Fatalf("expected %s to fail, got 200 body=%s", op, rec.Body.String())
}

func openFlowIntegrationDB(t *testing.T) (*pgxpool.Pool, context.Context, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	return testutil.OpenIntegrationPool(t, ctx), ctx, cancel
}

func ensureFlowIntegrationFixtures(ctx context.Context, t *testing.T, db *pgxpool.Pool) (tenantID, companyID string) {
	t.Helper()
	return testutil.SeedDefaultFlowTenantAndCompany(ctx, t, db)
}

// seedOpenRegisterSession opens a cashier session on a register of its own
// (a register holds one open session, and the shared fixture register's is
// the one SeedMinimalSaleFixtures opens), and closes it when the test ends.
func seedOpenRegisterSession(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID string) (registerID, sessionID string) {
	t.Helper()
	return seedCashierRegisterSession(ctx, t, db, tenantID, companyID, testutil.SaleFixtureCashierID)
}

// seedCashierRegisterSession is seedOpenRegisterSession for a given cashier.
func seedCashierRegisterSession(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID, cashierID string) (registerID, sessionID string) {
	t.Helper()
	registerID, sessionID = uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, status) VALUES ($1, $2, $3, $4, 'Session Fixture Register', 'open')`,
		registerID, tenantID, companyID, testutil.SaleFixtureWarehouseID); err != nil {
		t.Fatalf("seed register: %v", err)
	}
	// cashier_sessions_close_contract_chk: a session has an opening balance, and
	// a closed one a closing time.
	if _, err := db.Exec(ctx, `INSERT INTO cashier_sessions (id, tenant_id, company_id, register_id, cashier_id, status, opening_balance) VALUES ($1, $2, $3, $4, $5, 'open', 0)`,
		sessionID, tenantID, companyID, registerID, cashierID); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `UPDATE cashier_sessions SET status = 'closed', closed_at = now() WHERE id = $1 AND status = 'open'`, sessionID)
	})
	return registerID, sessionID
}

// integrationTaxPort is the tax module's engine on the test database, so the
// flows tax with the rules they configure (none: every line untaxed).
func integrationTaxPort(pool *pgxpool.Pool) plugincaps.TaxCalculationPort {
	deps := httpTestDeps(crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)))
	// As in production, a tax read inside a transaction is part of it; on the
	// bare pool it would wait for a second connection.
	repo := taxrepo.NewPostgresRepository(db.NewRLSPool(pool, db.WithBypassPool(pool)), nil)
	return taxmodule.NewTaxCalculationPort(taxservice.NewService(deps, repo), deps.CRUD)
}

// integrationLoyaltyPointsPort is the loyalty module's points ledger on the
// test database, so a void or return reverses the points its sale earned; the
// customers module mirrors the balance onto the customer as in production.
func integrationLoyaltyPointsPort(db *pgxpool.Pool) plugincaps.LoyaltyPointsPort {
	deps := httpTestDepsWith(crud.NewCRUDPort(repository.NewPostgresEntityRepository(db)), pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: typedrepo.NewTxManager(db), DB: db})
	return loyaltymodule.NewLoyaltyPointsPort(loyaltyservice.NewService(deps, loyaltyrepo.NewPostgresRepository(db, accountsport.New(db))), loyaltyservice.NewDomain(deps))
}

type integrationWorkflowPort struct{}

func (integrationWorkflowPort) ExecuteByTrigger(ctx context.Context, req plugincaps.WorkflowExecutionRequest) (plugincaps.WorkflowExecutionResult, error) {
	return plugincaps.WorkflowExecutionResult{ExecutionID: "it-exec", Queued: true}, nil
}
func (integrationWorkflowPort) GetExecutionStatus(ctx context.Context, executionID string) (map[string]any, error) {
	return nil, nil
}

// registerIntegrationSalesPorts registers the tax engine on db and a workflow
// port that queues every trigger, the ports the sale flows call.
func registerIntegrationSalesPorts(reg pluginkit.ServiceRegistry, db *pgxpool.Pool) {
	reg.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	reg.Register(plugincaps.CapWorkflow, integrationWorkflowPort{})
}

// registerIntegrationCorePorts registers the budgeting and loyalty modules over
// deps.DB, always-on providers the finance and sale flows call, where deps does
// not already hold them.
func registerIntegrationCorePorts(deps pluginkit.ServiceDeps) {
	if !deps.Registry.Has(plugincaps.CapBudgeting) {
		deps.Registry.Register(plugincaps.CapBudgeting, budgetingservice.New(deps))
	}
	if !deps.Registry.Has(plugincaps.CapLoyaltyPoints) {
		loyaltySvc := loyaltyservice.NewService(deps, loyaltyrepo.NewPostgresRepository(deps.DB, accountsport.New(deps.DB)))
		deps.Registry.Register(plugincaps.CapLoyaltyPoints, loyaltymodule.NewLoyaltyPointsPort(loyaltySvc, loyaltyservice.NewDomain(deps)))
	}
}

// integrationStockFacts is catalog's product facts on the test database, the
// source inventory's tracking rules read serial and batch flags from.
func integrationStockFacts(db *pgxpool.Pool) inventoryservice.StockFactsSource {
	port := stockfacts.New(db)
	return func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) { return port, true, nil }
}

// registerIntegrationFinancePosting registers finance.post and, over it,
// finance's journal request ledger, which sales hands its sale, void and
// return journals to: without the ledger they are deferred to the outbox and
// never reach the ledger in the test.
func registerIntegrationFinancePosting(reg pluginkit.ServiceRegistry, financeSvc financeservice.Service, crudPort plugincaps.CRUDPort, db *pgxpool.Pool, txMgr *typedrepo.TxManager) {
	post := financemodule.NewFinancePostPort(financeSvc, crudPort)
	reg.Register(plugincaps.CapFinancePost, post)
	reg.Register(plugincaps.CapJournalRequests, financemodule.NewJournalRequestsPort(post, crudPort, db, txMgr, nil))
}

// registerIntegrationReceivingPorts wires what a goods receipt asks other
// suites for: POS for the receiving register's warehouse, finance for the
// receipt's bill, and finance's Invoice service, which drafts the bill and
// which receiving finds in the process-wide entity registry, where the app
// binds it at boot. That registry keeps the first service bound per entity,
// so binding into it would leave the bill to whichever test bound Invoice
// first; financeSvc is bound on a registry of its own for t instead. Build
// financeSvc on deps that carry finance.tax: finance requires it to price
// any invoice.
func registerIntegrationReceivingPorts(t *testing.T, reg pluginkit.ServiceRegistry, db *pgxpool.Pool, financeSvc financeservice.Service) {
	t.Helper()
	reg.Register(plugincaps.CapPOSRegisters, posmodule.NewRegistersPort(db))
	reg.Register(plugincaps.CapFinanceDocuments, finrepo.NewDocumentsPort(db))
	entities := crud.NewServiceRegistry()
	financemodule.RegisterCRUDServices(entities.Binder(), financeSvc)
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(entities)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
}
