//go:build integration

package http_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	posmodule "github.com/LinearBits/linear-erp/internal/modules/pos"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestDiscardOfflineSaleRacesItsReplay: a till's replay of an offline sale and
// a supervisor's discard of it meet on the sale's idempotency key. Whichever
// commits first decides: the sale is booked and the discard says so, or it is
// discarded and the replay is refused.
func TestDiscardOfflineSaleRacesItsReplay(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	if _, err := db.Exec(ctx, `UPDATE products SET cost_price = 4, track_inventory = true, allow_negative_stock = true, product_type = NULL WHERE id = $1`, testutil.SaleFixtureProductID); err != nil {
		t.Fatalf("set product cost: %v", err)
	}
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1000", "Cash on Hand", "asset", "cash"},
		{"1030", "Card Clearing", "asset", "card_clearing"},
		{"1100", "Accounts Receivable", "asset", "accounts_receivable"},
		{"1200", "Inventory", "asset", "inventory"},
		{"2200", "Sales Tax Payable", "liability", "current_liability"},
		{"4000", "Sales Revenue", "revenue", "sales_revenue"},
		{"5000", "Cost of Goods Sold", "expense", "cost_of_goods_sold"},
	})
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	entityRepo := repository.NewPostgresEntityRepository(db)
	txMgr := typedrepo.NewTxManager(db)
	eventBus := events.NewBus()
	crudPort := crud.NewCRUDPort(entityRepo)
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, Outbox: outbox.NewPostgresOutbox(db), Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: txMgr, DB: db})
	invSvc := inventoryservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}))
	financeSvc := financeservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}), finrepo.NewRepository(db))
	posSvc := posservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: txMgr}), posrepo.NewRepository(db))
	deps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(invSvc))
	deps.Registry.Register(plugincaps.CapPOSLookup, posmodule.NewPOSLookupPort(posSvc))
	deps.Registry.Register(plugincaps.CapPOSSessionOps, posmodule.NewSessionOpsPort(posSvc))
	registerIntegrationFinancePosting(deps.Registry, financeSvc, crudPort, db, txMgr)
	deps.Registry.Register(plugincaps.CapFinanceReceivables, financemodule.NewFinanceReceivablesPort(financeSvc))
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	deps.Registry.Register(plugincaps.CapWorkflow, integrationWorkflowPort{})
	deps.Registry.Register(plugincaps.CapSalesPolicy, salesmodule.NewPolicyPort())
	salesSvc := salesservice.NewService(deps)
	discarder, ok := salesSvc.(interface {
		DiscardOfflineSale(context.Context, salesservice.DiscardOfflineSaleRequest) (*salesservice.DiscardOfflineSaleResponse, error)
	})
	if !ok {
		t.Fatal("sales service does not discard offline sales")
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-discard-cashier", Role: "tenant_admin", BaseRoleType: "tenant_admin"})

	for name, tc := range map[string]struct{ replayFirst, sessionClosed bool }{
		"replay first":                     {replayFirst: true},
		"replay first on a closed session": {replayFirst: true, sessionClosed: true},
		"discard first":                    {},
	} {
		t.Run(name, func(t *testing.T) {
			register, session := seedOpenRegisterSession(ctx, t, db, tenantID, companyID)
			queuedAt := time.Now().UTC().Add(-time.Hour)
			if _, err := db.Exec(ctx, `UPDATE cashier_sessions SET opened_at = now() - interval '3 hours' WHERE id = $1`, session); err != nil {
				t.Fatal(err)
			}
			if tc.sessionClosed {
				if _, err := db.Exec(ctx, `UPDATE cashier_sessions SET status = 'force_closed', closed_at = now() WHERE id = $1`, session); err != nil {
					t.Fatal(err)
				}
			}
			key := uuid.NewString()
			total := 20.0
			token, err := approval.Issue("it-discard-supervisor", tenantID, companyID,
				approval.Binding{Action: approval.ActionDiscardOfflineSale, ResourceID: key, Amount: &total}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			var booked *salestypes.ProcessSaleResponse
			var discarded *salesservice.DiscardOfflineSaleResponse
			replay := func() (err error) {
				booked, err = salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
					SessionID: session, RegisterID: register, TenantID: tenantID, CompanyID: companyID,
					IdempotencyKey: key, QueuedAt: &queuedAt,
					CustomerID: testutil.SaleFixtureCustomerID, WarehouseID: testutil.SaleFixtureWarehouseID,
					Items: []salestypes.ProcessSaleItem{{
						ProductID: testutil.SaleFixtureProductID, Quantity: 2,
						UnitPrice: decimal.NewFromInt(10), LineTotal: decimal.NewFromInt(20),
					}},
					PaymentMethod: "cash", Subtotal: decimal.NewFromInt(20), Total: decimal.NewFromInt(20), AmountReceived: decimal.NewFromInt(20),
				})
				return err
			}
			discard := func() (err error) {
				discarded, err = discarder.DiscardOfflineSale(scoped, salesservice.DiscardOfflineSaleRequest{
					IdempotencyKey: key, ApprovalToken: token, Amount: &total, Reason: "price changed",
					RegisterID: register, SessionID: session,
				})
				return err
			}
			first, second := discard, replay
			if tc.replayFirst {
				first, second = replay, discard
			}
			lockKey := "sale-idempotency:" + tenantID + ":" + companyID + ":" + key
			errs := testutil.RunWhileLocked(ctx, t, db, lockKey, first, second)
			if tc.replayFirst {
				if errs[0] != nil || errs[1] != nil || booked == nil || discarded.Status != salesservice.OfflineSaleAlreadySynced || discarded.SaleID != booked.SaleID {
					t.Fatalf("replay = %+v (%v), discard = %+v (%v); want it booked and already synced", booked, errs[0], discarded, errs[1])
				}
			} else if errs[0] != nil || discarded.Status != salesservice.OfflineSaleDiscarded || !apperr.IsConflict(errs[1]) {
				t.Fatalf("discard = %+v (%v), replay = %+v (%v); want it discarded and refused", discarded, errs[0], booked, errs[1])
			}
			want := 0
			if tc.replayFirst {
				want = 1
			}
			var sales int
			if err := db.QueryRow(ctx, `SELECT count(*) FROM sales WHERE tenant_id = $1 AND idempotency_key = $2`, tenantID, key).Scan(&sales); err != nil || sales != want {
				t.Fatalf("sales booked = %d (%v), want %d", sales, err, want)
			}
		})
	}
}
