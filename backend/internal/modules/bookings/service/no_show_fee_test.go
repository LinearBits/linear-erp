package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/bookingsettings"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestNoShowFee(t *testing.T) {
	for _, c := range []struct {
		price, percent float64
		currency       string
		want           float64
	}{
		{40, 25, "USD", 10},
		{33.33, 12.5, "", 4.17},
		{999, 12.5, "JPY", 125},
		{10, 0.04, "USD", 0},
		{40, 100, "USD", 40},
		{40, 250, "USD", 40},
		{40, 0, "USD", 0},
		{40, -5, "USD", 0},
		{0, 25, "USD", 0},
	} {
		if got := noShowFee(c.price, c.percent, c.currency); got != c.want {
			t.Errorf("%v percent of %v %s = %v, want %v", c.percent, c.price, c.currency, got, c.want)
		}
	}
}

func TestNoShowTerms(t *testing.T) {
	for _, c := range []struct {
		name    string
		data    map[string]any
		percent float64
		status  any
		fee     any
		refund  any
		charge  bool
	}{
		{"a customer nobody billed is charged", map[string]any{"customer_id": "cu-1"}, 25, "open", 10.0, 75.0, true},
		{"no customer to bill", map[string]any{}, 25, "open", 10.0, 75.0, false},
		{"billed on an invoice: staff give the rest back", map[string]any{"customer_id": "cu-1", "invoice_id": "i"}, 25, "open", 10.0, 75.0, false},
		{"paid at the till: staff give the rest back", map[string]any{"sale_id": "s"}, 40, "open", 16.0, 60.0, false},
		{"billed and all of it is kept", map[string]any{"customer_id": "cu-1", "invoice_id": "i"}, 100, "settled", 40.0, 0.0, false},
		{"a fee that rounds to nothing", map[string]any{"customer_id": "cu-1"}, 0.001, nil, nil, nil, false},
	} {
		fee, charge := noShowTerms(c.data, 40, c.percent, "USD")
		if charge != c.charge || c.data["cancellation_status"] != c.status || c.data["cancellation_fee"] != c.fee || c.data["cancellation_refund_percent"] != c.refund {
			t.Errorf("%s: charge %v, %v", c.name, charge, c.data)
		}
		if want, _ := c.fee.(float64); fee != want {
			t.Errorf("%s: fee %v, want %v", c.name, fee, want)
		}
	}
}

type refusedInvoices struct{ calls int }

func (r *refusedInvoices) Create(context.Context, map[string]any) (map[string]any, error) {
	r.calls++
	return nil, errors.New("the customer is over their credit limit")
}

// noShowFixture is a company that charges percent of a missed booking, with
// four bookings that started two hours ago.
func noShowFixture(t *testing.T, percent string) (*Service, *testutil.MockEntityRepository, *bookingInvoices, context.Context) {
	t.Helper()
	own := func(row map[string]any) map[string]any {
		row["tenant_id"], row["company_id"] = "t-1", "c-1"
		return row
	}
	deps, repo := depstest.Stored(t, "BookingService", own(map[string]any{"id": "svc-cut", "name": "Haircut", "price": 40, "product_id": "prod-cut"}))
	deps.Registry.Register(plugincaps.CapAuthorization, allowInvoiceAuthz{})
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	deps.Clock = pluginkit.FixedClock{Fixed: now}
	repo.Seed("Company", map[string]any{"id": "c-1", "tenant_id": "t-1", "currency": "USD"})
	if percent != "" {
		repo.Seed("SystemSetting", own(map[string]any{
			"id": "set-1", "category": bookingsettings.Category, "setting_key": bookingsettings.KeyNoShowFeePercent, "setting_value": percent,
		}))
	}
	start := now.Add(-2 * time.Hour).Format(time.RFC3339)
	repo.Seed("Appointment",
		own(map[string]any{"id": "ap-1", "status": "confirmed", "customer_id": "cu-1", "service_id": "svc-cut", "appointment_start": start}),
		own(map[string]any{"id": "ap-anon", "status": "scheduled", "service_id": "svc-cut", "appointment_start": start}),
		own(map[string]any{"id": "ap-till", "status": "confirmed", "customer_id": "cu-1", "service_id": "svc-cut", "sale_id": "sale-1", "appointment_start": start}),
		own(map[string]any{"id": "ap-free", "status": "confirmed", "customer_id": "cu-1", "service_id": "svc-cut", "price": 0, "appointment_start": start}),
	)
	svc := New(deps)
	invoices := &bookingInvoices{svc: svc}
	svc.invoices = invoices
	return svc, repo, invoices, tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
}

// Marking a priced booking no-show bills the company's fee on an invoice that
// ships nothing; a booking without a customer, or one already billed, waits
// for staff; a free one owes nothing.
func TestMarkNoShowChargesTheFee(t *testing.T) {
	svc, repo, invoices, ctx := noShowFixture(t, "25")
	data := appointment(t, repo, "ap-1")
	if err := svc.MarkNoShow(ctx, data); err != nil {
		t.Fatal(err)
	}
	line := invoices.got["items"].([]any)[0].(map[string]any)
	if line["unit_price"] != 10.0 || line["product_id"] != "prod-cut" || line["no_stock"] != true || line["appointment_id"] != "ap-1" ||
		line["description"] != "No-show fee: Haircut on 20 Dec 2026 10:00" || line["serial_numbers"] != nil || line["warehouse_id"] != nil {
		t.Fatalf("fee line = %+v", line)
	}
	if data["status"] != "no_show" || data["cancellation_status"] != "settled" || data["cancellation_settled_by"] != "fee_invoice" ||
		data["cancellation_document_id"] != "inv-b" || data["invoice_id"] != "inv-b" || data["cancellation_fee"] != 10.0 || data["billed_at"] == nil {
		t.Fatalf("booking = %+v", data)
	}

	anon := appointment(t, repo, "ap-anon")
	if err := svc.MarkNoShow(ctx, anon); err != nil {
		t.Fatal(err)
	}
	if anon["status"] != "no_show" || anon["cancellation_status"] != "open" || anon["cancellation_fee"] != 10.0 || anon["invoice_id"] != nil {
		t.Fatalf("booking without a customer = %+v", anon)
	}
	till := appointment(t, repo, "ap-till")
	if err := svc.MarkNoShow(ctx, till); err != nil {
		t.Fatal(err)
	}
	if till["cancellation_status"] != "open" || till["cancellation_refund_percent"] != 75.0 || till["sale_id"] != "sale-1" || till["invoice_id"] != nil {
		t.Fatalf("booking paid at the till = %+v", till)
	}
	free := appointment(t, repo, "ap-free")
	if err := svc.MarkNoShow(ctx, free); err != nil || free["status"] != "no_show" || free["cancellation_status"] != nil {
		t.Fatalf("free booking: %v %+v", err, free)
	}
	if invoices.calls != 1 {
		t.Fatalf("%d invoices raised, want 1", invoices.calls)
	}
}

// A company that set no fee, or a fee nobody can read, marks no-shows as it
// always did.
func TestMarkNoShowWithoutAFeeChargesNothing(t *testing.T) {
	for _, percent := range []string{"", "0", "250", `"a lot"`} {
		svc, repo, invoices, ctx := noShowFixture(t, percent)
		data := appointment(t, repo, "ap-1")
		if err := svc.MarkNoShow(ctx, data); err != nil {
			t.Fatal(err)
		}
		if data["status"] != "no_show" || data["cancellation_status"] != nil || data["cancellation_fee"] != nil || invoices.calls != 0 {
			t.Fatalf("fee setting %q: %+v, %d invoices", percent, data, invoices.calls)
		}
	}
}

// The booking is marked even when its fee cannot be billed: the fee waits for
// staff.
func TestMarkNoShowSurvivesAFeeThatCannotBeBilled(t *testing.T) {
	svc, repo, _, ctx := noShowFixture(t, "25")
	refused := &refusedInvoices{}
	svc.invoices = refused
	data := appointment(t, repo, "ap-1")
	if err := svc.MarkNoShow(ctx, data); err != nil {
		t.Fatalf("the fee stopped the no-show: %v", err)
	}
	if refused.calls != 1 || data["status"] != "no_show" || data["cancellation_status"] != "open" || data["cancellation_fee"] != 10.0 ||
		data["invoice_id"] != nil || data["cancellation_settled_by"] != nil {
		t.Fatalf("booking = %+v after %d tries", data, refused.calls)
	}
}

// Only the fee of a missed booking is billed for it, and it is called that.
func TestMissedBookingBillsItsNoShowFee(t *testing.T) {
	svc, repo, _, ctx := noShowFixture(t, "25")
	if _, err := repo.Update(ctx, "Appointment", "ap-anon", map[string]any{
		"status": "no_show", "customer_id": "cu-1", "cancellation_status": "open", "cancellation_fee": 10.0,
	}); err != nil {
		t.Fatal(err)
	}
	invoice := plugincaps.BillingSource{Type: plugincaps.BillingSourceInvoice, ID: "inv-x", CustomerID: "cu-1"}
	bill := func(net float64) error {
		_, err := svc.BillSource(ctx, invoice, []plugincaps.BillingLine{{Line: 0, AppointmentID: "ap-anon", Quantity: 1, UnitNet: net}})
		return err
	}
	if err := bill(40); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "was missed; bill its no-show fee of 10.00") {
		t.Fatalf("the whole price for a missed booking: %v", err)
	}
	if err := bill(10); err != nil {
		t.Fatal(err)
	}
	stored := appointment(t, repo, "ap-anon")
	if stored["invoice_id"] != "inv-x" || stored["cancellation_status"] != "settled" || stored["cancellation_settled_by"] != "fee_invoice" {
		t.Fatalf("stored = %+v", stored)
	}
	if got := feeName(stored); got != "No-show fee" {
		t.Fatalf("fee of a missed booking is called %q", got)
	}
	if got := feeName(map[string]any{"status": "cancelled"}); got != "Cancellation fee" {
		t.Fatalf("fee of a cancelled booking is called %q", got)
	}
}

// Staff settle a missed booking's fee as they do a cancelled one's; a booking
// that owes nothing, or was kept, has nothing to settle.
func TestSettleTakesAMissedBooking(t *testing.T) {
	svc, _, invoices, ctx := noShowFixture(t, "25")
	req := SettleCancellationRequest{}
	missedOpen := map[string]any{
		"id": "ap-anon", "status": "no_show", "service_id": "svc-cut", "tenant_id": "t-1", "company_id": "c-1",
		"cancellation_status": "open", "cancellation_fee": 10.0, "appointment_start": "2026-12-20T10:00:00Z",
	}
	if err := svc.settle(ctx, missedOpen, "forgive", "first time", req); err != nil || missedOpen["cancellation_status"] != "waived" {
		t.Fatalf("let a no-show fee go: %v %+v", err, missedOpen)
	}
	if err := svc.settle(ctx, missedOpen, "apply", "", req); !apperr.IsConflict(err) || !strings.Contains(err.Error(), "This no-show was already settled") {
		t.Fatalf("charged a fee that was let go: %v", err)
	}
	if err := svc.settle(ctx, map[string]any{"status": "no_show"}, "apply", "", req); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "missed booking") {
		t.Fatalf("a no-show that owes nothing: %v", err)
	}
	if err := svc.settle(ctx, map[string]any{"status": "completed", "cancellation_status": "open"}, "apply", "", req); !apperr.IsBadRequest(err) {
		t.Fatalf("a completed booking: %v", err)
	}
	if invoices.calls != 0 {
		t.Fatalf("%d invoices raised", invoices.calls)
	}
}
