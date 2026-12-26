package service

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type fakeTx struct{ pgx.Tx }

func txContext() context.Context { return db.ContextWithTx(context.Background(), fakeTx{}) }

type bookingInvoices struct {
	svc   *Service
	got   map[string]any
	calls int
}

// Create stands in for finance: the issued invoice claims its booking line.
func (b *bookingInvoices) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	b.calls++
	b.got = data
	data["id"] = "inv-b"
	item := data["items"].([]any)[0].(map[string]any)
	src := plugincaps.BillingSource{Type: plugincaps.BillingSourceInvoice, ID: "inv-b", CustomerID: conv.AsString(data["customer_id"])}
	if _, err := b.svc.BillSource(ctx, src, []plugincaps.BillingLine{{Line: 0, AppointmentID: conv.AsString(item["appointment_id"]), Quantity: 1}}); err != nil {
		return nil, err
	}
	return data, nil
}

type allowInvoiceAuthz struct{ plugincaps.AuthorizationPort }

func (allowInvoiceAuthz) CheckPermission(context.Context, string, string) error { return nil }
func (allowInvoiceAuthz) PassesDataScope(context.Context, string, map[string]any) bool {
	return true
}
func (allowInvoiceAuthz) BranchLimit(context.Context, string, string) ([]string, bool) {
	return nil, false
}
func (allowInvoiceAuthz) RoleRecordFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

func bookingFixture(t *testing.T) (*Service, *testutil.MockEntityRepository, *bookingInvoices) {
	t.Helper()
	deps, repo := depstest.Stored(t, "BookingService", map[string]any{"id": "svc-cut", "name": "Haircut", "price": 40, "product_id": "prod-cut"})
	deps.Registry.Register(plugincaps.CapAuthorization, allowInvoiceAuthz{})
	repo.Seed("Warehouse", map[string]any{"id": "wh-main", "name": "Main"}, map[string]any{"id": "wh-shop", "name": "Shop"})
	repo.Seed("Appointment",
		map[string]any{"id": "ap-1", "status": "confirmed", "customer_id": "cu-1", "service_id": "svc-cut", "appointment_start": "2026-12-20T10:00:00Z"},
		map[string]any{"id": "ap-free", "status": "confirmed", "customer_id": "cu-1", "service_id": "svc-cut", "price": 0, "appointment_start": "2026-12-20T11:00:00Z"},
		map[string]any{"id": "ap-anon", "status": "confirmed", "service_id": "svc-cut", "appointment_start": "2026-12-20T12:00:00Z"},
		map[string]any{"id": "ap-till", "status": "confirmed", "customer_id": "cu-1", "service_id": "svc-cut", "appointment_start": "2026-12-20T13:00:00Z"},
	)
	svc := New(deps)
	invoices := &bookingInvoices{svc: svc}
	svc.invoices = invoices
	return svc, repo, invoices
}

func appointment(t *testing.T, repo *testutil.MockEntityRepository, id string) map[string]any {
	t.Helper()
	row, err := repo.Get(context.Background(), "Appointment", id)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// Completing a priced booking bills it on an invoice at its service's price;
// a free booking or one the till already billed raises none; a priced one
// with no customer can't be completed.
func TestCompleteBookingBillsItOnce(t *testing.T) {
	svc, repo, invoices := bookingFixture(t)
	ctx := txContext()
	data := appointment(t, repo, "ap-1")
	if err := svc.CompleteBooking(ctx, data); err != nil {
		t.Fatal(err)
	}
	line := invoices.got["items"].([]any)[0].(map[string]any)
	if data["status"] != "completed" || data["invoice_id"] != "inv-b" || line["unit_price"] != 40.0 || line["product_id"] != "prod-cut" || line["appointment_id"] != "ap-1" {
		t.Fatalf("data = %+v line = %+v", data, line)
	}
	if stored := appointment(t, repo, "ap-1"); stored["invoice_id"] != "inv-b" {
		t.Fatalf("stored = %+v, want claimed by the invoice", stored)
	}

	free := appointment(t, repo, "ap-free")
	if err := svc.CompleteBooking(ctx, free); err != nil || free["invoice_id"] != nil || invoices.calls != 1 {
		t.Fatalf("free booking: %v %+v", err, free)
	}
	if err := svc.CompleteBooking(ctx, appointment(t, repo, "ap-anon")); !apperr.IsBadRequest(err) {
		t.Fatalf("priced booking without a customer: %v", err)
	}

	sale := plugincaps.BillingSource{Type: plugincaps.BillingSourceSale, ID: "sale-1", CustomerID: "cu-1"}
	if _, err := svc.BillSource(ctx, sale, []plugincaps.BillingLine{{Line: 0, AppointmentID: "ap-till", Quantity: 1, NoStock: true}}); !apperr.IsBadRequest(err) {
		t.Fatalf("a kept booking billed without its goods leaving stock: %v", err)
	}
	if _, err := svc.BillSource(ctx, sale, []plugincaps.BillingLine{{Line: 0, AppointmentID: "ap-till", Quantity: 1}}); err != nil {
		t.Fatal(err)
	}
	till := appointment(t, repo, "ap-till")
	if err := svc.CompleteBooking(ctx, till); err != nil || till["invoice_id"] != nil || invoices.calls != 1 {
		t.Fatalf("booking billed at the till: %v %+v calls %d", err, till, invoices.calls)
	}
}

// The invoice names the visit by the company's clock, as the customer's
// confirmation does.
func TestBookingInvoiceNamesTheVisitInTheCompanysTime(t *testing.T) {
	svc, repo, invoices := bookingFixture(t)
	repo.Seed("Company", map[string]any{"id": "c-1", "tenant_id": "t-1", "timezone": "Africa/Cairo"})
	for entity, id := range map[string]string{"Appointment": "ap-1", "BookingService": "svc-cut"} {
		row, err := repo.Get(context.Background(), entity, id)
		if err != nil {
			t.Fatal(err)
		}
		row["tenant_id"], row["company_id"] = "t-1", "c-1"
		repo.Seed(entity, row)
	}
	ctx := tenant.WithScope(txContext(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
	if err := svc.CompleteBooking(ctx, appointment(t, repo, "ap-1")); err != nil {
		t.Fatal(err)
	}
	line := invoices.got["items"].([]any)[0].(map[string]any)
	if got, want := line["description"], "Booking: Haircut on 20 Dec 2026 12:00"; got != want {
		t.Fatalf("line = %q, want %q", got, want)
	}
}

// A booking is billed by one document: a second claim is refused, a
// reversal frees it to be billed again, and undoing a reversal re-claims it.
func TestBookingBilledByOneDocument(t *testing.T) {
	svc, repo, _ := bookingFixture(t)
	ctx := txContext()
	sale := plugincaps.BillingSource{Type: plugincaps.BillingSourceSale, ID: "sale-1", CustomerID: "cu-1"}
	invoice := plugincaps.BillingSource{Type: plugincaps.BillingSourceInvoice, ID: "inv-x", CustomerID: "cu-1"}
	line := []plugincaps.BillingLine{{Line: 0, AppointmentID: "ap-1", Quantity: 1}}
	if _, err := svc.BillSource(ctx, sale, line); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BillSource(ctx, sale, line); err != nil {
		t.Fatalf("the same sale again: %v", err)
	}
	if _, err := svc.BillSource(ctx, invoice, line); !apperr.IsConflict(err) {
		t.Fatalf("an invoice for a booking the till billed: %v", err)
	}
	other := plugincaps.BillingSource{Type: plugincaps.BillingSourceSale, ID: "sale-2", CustomerID: "cu-other"}
	if _, err := svc.BillSource(ctx, other, []plugincaps.BillingLine{{Line: 0, AppointmentID: "ap-free", Quantity: 1}}); !apperr.IsBadRequest(err) {
		t.Fatalf("another customer's booking: %v", err)
	}
	if err := svc.ReverseSource(ctx, sale, plugincaps.BillingReversal{Ref: "void:sale:sale-1"}); err != nil {
		t.Fatal(err)
	}
	if stored := appointment(t, repo, "ap-1"); stored["sale_id"] != nil {
		t.Fatalf("after the void: %+v", stored)
	}
	if _, err := svc.BillSource(ctx, invoice, line); err != nil {
		t.Fatalf("billing it again on an invoice: %v", err)
	}
	rev := plugincaps.BillingReversal{AppointmentID: "ap-1", Quantity: 1, Ref: "cn-1"}
	if err := svc.ReverseSource(ctx, invoice, rev); err != nil {
		t.Fatal(err)
	}
	if err := svc.UndoReversal(ctx, invoice, rev); err != nil {
		t.Fatal(err)
	}
	if stored := appointment(t, repo, "ap-1"); stored["invoice_id"] != "inv-x" {
		t.Fatalf("after the credit note was voided: %+v", stored)
	}
}

// BillBooking bills a completed booking whose invoice was voided.
func TestBillBookingRebillsACompletedBooking(t *testing.T) {
	svc, repo, invoices := bookingFixture(t)
	ctx := txContext()
	if _, err := repo.Update(context.Background(), "Appointment", "ap-1", map[string]any{"status": "completed"}); err != nil {
		t.Fatal(err)
	}
	data := appointment(t, repo, "ap-1")
	if err := svc.BillBooking(ctx, data); err != nil || data["invoice_id"] != "inv-b" || invoices.calls != 1 {
		t.Fatalf("bill: %v %+v", err, data)
	}
	if err := svc.BillBooking(ctx, data); !apperr.IsConflict(err) {
		t.Fatalf("billing it twice: %v", err)
	}
	if err := svc.BillBooking(ctx, appointment(t, repo, "ap-till")); !apperr.IsBadRequest(err) {
		t.Fatalf("billing an open booking: %v", err)
	}
}

// A plain save to completed bills the booking too, once.
func TestSavingABookingCompletedBillsIt(t *testing.T) {
	svc, repo, invoices := bookingFixture(t)
	ctx := txContext()
	if _, err := repo.Update(context.Background(), "Appointment", "ap-1", map[string]any{"appointment_start": "2026-01-10T10:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	data := appointment(t, repo, "ap-1")
	data["status"] = "completed"
	if err := svc.ValidateAppointmentUpdate(ctx, "ap-1", data); err != nil {
		t.Fatal(err)
	}
	if invoices.calls != 1 || appointment(t, repo, "ap-1")["invoice_id"] != "inv-b" {
		t.Fatalf("calls %d stored %+v", invoices.calls, appointment(t, repo, "ap-1"))
	}
	again := appointment(t, repo, "ap-1")
	again["status"] = "completed"
	if err := svc.ValidateAppointmentUpdate(ctx, "ap-1", again); err != nil || invoices.calls != 1 {
		t.Fatalf("second save: %v calls %d", err, invoices.calls)
	}
}

// The till charges a booking what its invoice would: its own price, else its
// service's; a free booking keeps the product's price.
func TestLineUnitPriceMatchesTheInvoice(t *testing.T) {
	svc, repo, _ := bookingFixture(t)
	repo.Seed("Appointment", map[string]any{"id": "ap-own", "status": "confirmed", "customer_id": "cu-1", "service_id": "svc-cut", "price": 55})
	var pricer plugincaps.SourceLinePricer = svc
	for _, tc := range []struct {
		id    string
		price float64
		ok    bool
	}{{"ap-1", 40, true}, {"ap-own", 55, true}, {"ap-free", 0, false}, {"ap-missing", 0, false}, {"", 0, false}} {
		price, ok, err := pricer.LineUnitPrice(txContext(), plugincaps.BillingLine{AppointmentID: tc.id, Quantity: 1})
		if err != nil || ok != tc.ok || price != tc.price {
			t.Errorf("%q: price %v ok %v err %v, want %v %v", tc.id, price, ok, err, tc.price, tc.ok)
		}
	}
}
