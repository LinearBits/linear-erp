//go:build integration

package http_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	bookingsservice "github.com/LinearBits/linear-erp/internal/modules/bookings/service"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	ticketingservice "github.com/LinearBits/linear-erp/internal/modules/ticketing/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Tickets and bookings are billed once, on the document that sold them: the
// box office bills a priced ticket on an invoice that issues it; a direct
// invoice of a ticket product issues one ticket per unit; a credit note gives
// back unused tickets (seats return to sale) and a used one can't be given
// back; voiding the invoice gives back the rest; completing a priced booking
// bills it on an invoice and a second document can't bill it again.
func TestTicketAndBookingBillingFlow(t *testing.T) {
	pool, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Ticket Billing Tenant", "Ticket Billing Company")
	entityRepo := repository.NewPostgresEntityRepository(pool)
	port := crud.NewCRUDPort(entityRepo)
	txMgr := typedrepo.NewTxManager(pool)
	deps := httpTestDepsWith(port, pluginkit.ServiceDeps{
		Config: testutil.Config(), Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: txMgr, DB: pool,
	})
	finance := financeservice.NewService(deps, finrepo.NewRepository(pool))
	registerIntegrationFinancePosting(deps.Registry, finance, port, pool, txMgr)
	registerIntegrationCorePorts(deps)
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(pool))
	tickets := ticketingservice.New(deps)
	bookings := bookingsservice.New(deps)
	deps.Registry.Register(plugincaps.CapTicketBilling, plugincaps.SourceBillingPort(tickets))
	deps.Registry.Register(plugincaps.CapBookingBilling, plugincaps.SourceBillingPort(bookings))
	crudRegistry := crud.NewServiceRegistry()
	crudRegistry.Register("Invoice", finance.Invoices())
	oldRegistry := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crudRegistry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(oldRegistry) })
	sales := salesservice.NewService(deps).(*salesservice.DefaultService)
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-ticket-billing", Role: "tenant_admin"})
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	_, err := finance.SeedChartOfAccounts(scope, financetypes.SeedChartOfAccountsRequest{})
	must("seed chart", err)
	create := func(entity string, row map[string]any) string {
		t.Helper()
		row["id"], row["tenant_id"], row["company_id"] = uuid.NewString(), tenantID, companyID
		_, err := port.Create(scope, entity, row)
		must("create "+entity, err)
		return conv.AsString(row["id"])
	}
	inTx := func(fn func(context.Context) error) error {
		return txMgr.WithTx(scope, func(txCtx context.Context, _ db.Tx) error { return fn(txCtx) })
	}
	countTickets := func(filter string, args ...any) int {
		t.Helper()
		var n int
		must("count tickets", pool.QueryRow(ctx, `SELECT count(*) FROM crm_ops.issued_tickets WHERE tenant_id = $1 AND `+filter, append([]any{tenantID}, args...)...).Scan(&n))
		return n
	}
	available := func(typeID string) int {
		t.Helper()
		var n int
		must("read availability", pool.QueryRow(ctx, `SELECT quantity_available FROM crm_ops.ticket_types WHERE id = $1`, typeID).Scan(&n))
		return n
	}

	customerID := create("Customer", map[string]any{"full_name": "Ticket Customer"})
	productID := create("Product", map[string]any{"name": "Concert admission", "sku": "ADMIT", "product_type": "service", "track_inventory": false})
	eventID := create("Event", map[string]any{"name": "Concert", "status": "published", "capacity": 10})
	typeID := create("TicketType", map[string]any{"name": "Adult", "event_id": eventID, "status": "active", "price": 25, "quantity_available": 10, "product_id": productID})

	boxOffice, err := tickets.IssueNewTicket(scope, map[string]any{"ticket_type_id": typeID, "customer_id": customerID})
	must("box office ticket", err)
	boxInvoice, err := port.Get(scope, "Invoice", conv.AsString(boxOffice["invoice_id"]))
	must("read the box office invoice", err)
	if conv.AsString(boxInvoice["status"]) != "sent" || conv.ToFloat64(boxInvoice["total"]) != 25 || countTickets("invoice_id = $2", boxInvoice["id"]) != 1 {
		t.Fatalf("box office invoice = %v total %v, tickets %d", boxInvoice["status"], boxInvoice["total"], countTickets("invoice_id = $2", boxInvoice["id"]))
	}

	invoice, err := finance.Invoices().Create(scope, map[string]any{
		"invoice_type": "sales", "status": "sent", "customer_id": customerID,
		"items": []any{map[string]any{"product_id": productID, "quantity": 3, "unit_price": 25}},
	})
	must("direct ticket invoice", err)
	invoiceID := conv.AsString(invoice["id"])
	if n := countTickets("invoice_id = $2", invoiceID); n != 3 {
		t.Fatalf("direct invoice issued %d tickets, want 3", n)
	}
	if left := available(typeID); left != 6 {
		t.Fatalf("quantity_available = %d, want 6", left)
	}
	must("check one in", inTx(func(txCtx context.Context) error {
		_, err := pool.Exec(txCtx, `UPDATE crm_ops.issued_tickets SET status = 'checked_in', checked_in_at = now()
			WHERE id = (SELECT id FROM crm_ops.issued_tickets WHERE invoice_id = $1 ORDER BY source_unit LIMIT 1)`, invoiceID)
		return err
	}))
	_, err = sales.IssueCreditNote(scope, salesservice.IssueCreditNoteRequest{InvoiceID: invoiceID, Reason: "too many", Lines: []salesservice.CreditNoteLineInput{{Line: 0, Quantity: 3}}})
	if err == nil || !strings.Contains(err.Error(), "only 2") {
		t.Fatalf("crediting a used ticket: %v", err)
	}
	note, err := sales.IssueCreditNote(scope, salesservice.IssueCreditNoteRequest{InvoiceID: invoiceID, Reason: "one can't come", Lines: []salesservice.CreditNoteLineInput{{Line: 0, Quantity: 1}}})
	must("credit one ticket", err)
	if n := countTickets("invoice_id = $2 AND refund_ref = $3 AND status = 'voided'", invoiceID, note.CreditNoteID); n != 1 {
		t.Fatalf("credit note gave back %d tickets, want 1", n)
	}
	if left := available(typeID); left != 7 {
		t.Fatalf("after the credit: quantity_available = %d, want 7", left)
	}
	_, err = finance.Invoices().Update(scope, note.CreditNoteID, map[string]any{"status": "voided"})
	if err == nil || !strings.Contains(err.Error(), "can't be reinstated") {
		t.Fatalf("voiding the credit note that voided a ticket: %v", err)
	}

	serviceID := create("BookingService", map[string]any{"name": "Fitting", "price": 60, "duration_minutes": 30})
	apptID := create("Appointment", map[string]any{
		"name": "Fitting", "status": "confirmed", "customer_id": customerID, "service_id": serviceID,
		"appointment_start": "2026-12-20T10:00:00Z", "appointment_end": "2026-12-20T10:30:00Z",
	})
	must("complete the booking", inTx(func(txCtx context.Context) error {
		rows, _, err := port.ListForUpdate(txCtx, "Appointment", map[string]any{"id": apptID}, 1, 0)
		if err != nil {
			return err
		}
		data := rows[0]
		if err := bookings.CompleteBooking(txCtx, data); err != nil {
			return err
		}
		_, err = port.Update(txCtx, "Appointment", apptID, map[string]any{"status": data["status"], "invoice_id": data["invoice_id"], "billed_at": data["billed_at"], "price": data["price"]})
		return err
	}))
	appt, err := port.Get(scope, "Appointment", apptID)
	must("read the booking", err)
	bookingInvoice, err := port.Get(scope, "Invoice", conv.AsString(appt["invoice_id"]))
	must("read the booking invoice", err)
	if conv.AsString(appt["status"]) != "completed" || conv.ToFloat64(bookingInvoice["total"]) != 60 {
		t.Fatalf("booking = %v invoice total %v", appt["status"], bookingInvoice["total"])
	}
	_, err = finance.Invoices().Create(scope, map[string]any{
		"invoice_type": "sales", "status": "sent", "customer_id": customerID,
		"items": []any{map[string]any{"description": "Fitting again", "appointment_id": apptID, "quantity": 1, "unit_price": 60}},
	})
	if err == nil || !strings.Contains(err.Error(), "already billed") {
		t.Fatalf("billing the booking twice: %v", err)
	}
	_, err = finance.Invoices().Update(scope, conv.AsString(bookingInvoice["id"]), map[string]any{"status": "voided"})
	must("void the booking invoice", err)
	appt, err = port.Get(scope, "Appointment", apptID)
	must("read the booking", err)
	if appt["invoice_id"] != nil {
		t.Fatalf("after voiding its invoice the booking is still billed: %v", appt["invoice_id"])
	}
}
