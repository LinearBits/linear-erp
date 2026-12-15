//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	bookingsservice "github.com/LinearBits/linear-erp/internal/modules/bookings/service"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	ticketingservice "github.com/LinearBits/linear-erp/internal/modules/ticketing/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/integfixtures"
)

// A till sale of a product a ticket type is sold as issues one ticket per
// unit in the sale transaction and returns their codes; a sale past the
// event's capacity is refused whole, with no ticket and no sale.
func TestTillSaleBillsTicketsAndBookings(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	entityRepo := repository.NewPostgresEntityRepository(db)
	txMgr := typedrepo.NewTxManager(db)
	eventBus := events.NewBus()
	crudPort := crud.NewCRUDPort(entityRepo)
	salesDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
		Config: testutil.Config(), EventBus: eventBus, Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: txMgr, DB: db,
	})
	salesSvc := salesservice.NewService(salesDeps)
	registerIntegrationSalesPorts(salesDeps.Registry, db)
	invSvc := inventoryservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}))
	salesDeps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(invSvc))
	salesDeps.Registry.Register(plugincaps.CapPOSLookup, integrationPOSLookup(db, crudPort))
	salesDeps.Registry.Register(plugincaps.CapTicketBilling, plugincaps.SourceBillingPort(ticketingservice.New(salesDeps)))
	bookingSvc := bookingsservice.New(salesDeps)
	salesDeps.Registry.Register(plugincaps.CapBookingBilling, plugincaps.SourceBillingPort(bookingSvc))
	financeSvc := financeservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}), finrepo.NewRepository(db))
	registerIntegrationFinancePosting(salesDeps.Registry, financeSvc, crudPort, db, txMgr)
	// A till sale is refused when the ledger can't book it (S6), so the
	// company has the chart a provisioned company gets.
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-ticket-sale", Role: "tenant_admin"})
	if _, err := financeSvc.SeedChartOfAccounts(scope, financetypes.SeedChartOfAccountsRequest{}); err != nil {
		t.Fatal(err)
	}
	registry := functions.NewRegistry()
	integfixtures.WireCheckoutCommands(registry, salesSvc)
	salesservice.RegisterFunctions(registry, salesSvc)
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: entityRepo, Registry: registry, Authz: permissiveIntegrationAuthPort{},
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-ticket-sale", "tenant_admin")(fh.Routes())

	productID, eventID, typeID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, price, sku, track_inventory)
		VALUES ($1, $2, $3, 'Gig admission', 20, $4, false)`, productID, tenantID, companyID, "GIG-"+productID[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO crm_ops.events (id, tenant_id, company_id, name, status, capacity)
		VALUES ($1, $2, $3, 'Gig', 'published', 3)`, eventID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO crm_ops.ticket_types (id, tenant_id, company_id, name, event_id, status, price, quantity_available, product_id)
		VALUES ($1, $2, $3, 'Standing', $4, 'active', 20, 10, $5)`, typeID, tenantID, companyID, eventID, productID); err != nil {
		t.Fatal(err)
	}
	sellItem := func(item map[string]any, total float64) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{
			"customer_id": testutil.SaleFixtureCustomerID, "register_id": testutil.SaleFixtureRegisterID,
			"session_id": testutil.SaleFixtureSessionID, "tenant_id": tenantID, "company_id": companyID,
			"warehouse_id":   testutil.SaleFixtureWarehouseID,
			"items":          []map[string]any{item},
			"payment_method": "cash", "idempotency_key": "it-ticket-sale-" + uuid.NewString(),
			"amount_received": total, "subtotal": total, "total": total,
		})
		req := httptest.NewRequest(http.MethodPost, "/processSaleTransaction", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Company-ID", companyID)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	sell := func(quantity int) *httptest.ResponseRecorder {
		total := float64(20 * quantity)
		return sellItem(map[string]any{"product_id": productID, "quantity": quantity, "unit_price": 20.00, "line_total": total}, total)
	}
	rec := sell(2)
	if rec.Code != http.StatusOK {
		t.Fatalf("ticket sale: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data struct {
			SaleID  string `json:"sale_id"`
			Tickets []struct {
				Code string `json:"code"`
				Line int    `json:"line"`
			} `json:"tickets"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Data.Tickets) != 2 || resp.Data.Tickets[0].Code == "" {
		t.Fatalf("tickets in the response = %+v", resp.Data.Tickets)
	}
	var issued int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM crm_ops.issued_tickets WHERE sale_id = $1 AND status = 'issued'`, resp.Data.SaleID).Scan(&issued); err != nil {
		t.Fatal(err)
	}
	if issued != 2 {
		t.Fatalf("%d tickets stored for the sale, want 2", issued)
	}
	refused := sell(2)
	if refused.Code == http.StatusOK || !strings.Contains(refused.Body.String(), "sold out") {
		t.Fatalf("sale past capacity: %d %s", refused.Code, refused.Body.String())
	}
	var tickets int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM crm_ops.issued_tickets WHERE ticket_type_id = $1`, typeID).Scan(&tickets); err != nil {
		t.Fatal(err)
	}
	if tickets != 2 {
		t.Fatalf("a refused sale left tickets behind: %d", tickets)
	}

	// A booking charged at the till is billed by the sale, once, at the
	// booking's own price as its invoice would be (not its product's 30): a
	// second sale of it is refused and completing it bills no invoice.
	serviceProduct, serviceID, bookingID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, price, sku, track_inventory)
		VALUES ($1, $2, $3, 'Haircut', 30, $4, false)`, serviceProduct, tenantID, companyID, "HC-"+serviceProduct[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO crm_ops.booking_services (id, tenant_id, company_id, name, duration_minutes, price, status, product_id)
		VALUES ($1, $2, $3, 'Haircut', 30, 30, 'active', $4)`, serviceID, tenantID, companyID, serviceProduct); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO crm_ops.appointments (id, tenant_id, company_id, customer_id, service_id, status, appointment_start, appointment_end, price)
		VALUES ($1, $2, $3, $4, $5, 'confirmed', now() - interval '10 minutes', now() + interval '20 minutes', 45)`,
		bookingID, tenantID, companyID, testutil.SaleFixtureCustomerID, serviceID); err != nil {
		t.Fatal(err)
	}
	charge := map[string]any{"product_id": serviceProduct, "quantity": 1, "unit_price": 45.00, "line_total": 45.00, "appointment_id": bookingID}
	if rec := sellItem(charge, 45); rec.Code != http.StatusOK {
		t.Fatalf("booking charge: %d %s", rec.Code, rec.Body.String())
	}
	var saleID *string
	if err := db.QueryRow(ctx, `SELECT sale_id::text FROM crm_ops.appointments WHERE id = $1`, bookingID).Scan(&saleID); err != nil || saleID == nil {
		t.Fatalf("booking sale_id = %v (%v)", saleID, err)
	}
	var charged float64
	if err := db.QueryRow(ctx, `SELECT subtotal FROM sales WHERE id = $1`, *saleID).Scan(&charged); err != nil || charged != 45 {
		t.Fatalf("booking charged %v (%v), want its own price 45", charged, err)
	}
	if rec := sellItem(charge, 45); rec.Code == http.StatusOK || !strings.Contains(rec.Body.String(), "already billed") {
		t.Fatalf("second charge of the booking: %d %s", rec.Code, rec.Body.String())
	}
	scope = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-ticket-sale", Role: "tenant_admin"})
	if err := txMgr.WithTx(scope, func(txCtx context.Context, _ dbpkg.Tx) error {
		row, err := crudPort.Get(txCtx, "Appointment", bookingID)
		if err != nil {
			return err
		}
		if err := bookingSvc.CompleteBooking(txCtx, row); err != nil {
			return err
		}
		if row["invoice_id"] != nil && row["invoice_id"] != "" {
			t.Errorf("a booking charged at the till was billed again on %v", row["invoice_id"])
		}
		return nil
	}); err != nil {
		t.Fatalf("complete: %v", err)
	}
}
