package service

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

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

func billingFixture(t *testing.T) (*Service, *testutil.MockEntityRepository, pluginkit.ServiceDeps) {
	t.Helper()
	deps, repo := depstest.Stored(t, "Event", map[string]any{"id": "ev-1", "status": "published", "capacity": 3})
	deps.Registry.Register(plugincaps.CapAuthorization, allowInvoiceAuthz{})
	repo.Seed("Warehouse", map[string]any{"id": "wh-main", "name": "Main"}, map[string]any{"id": "wh-door", "name": "Door"})
	repo.Seed("TicketType",
		map[string]any{"id": "tt-1", "event_id": "ev-1", "name": "Adult", "status": "active", "price": 25, "quantity_available": 10, "product_id": "prod-adult"},
		map[string]any{"id": "tt-free", "event_id": "ev-1", "name": "Guest", "status": "active", "price": 0, "quantity_available": 10},
	)
	repo.Seed("Customer", map[string]any{"id": "cu-1"})
	return New(deps), repo, deps
}

// fakeTx marks a context as inside a transaction; the mock repository
// ignores it.
type fakeTx struct{ pgx.Tx }

func (fakeTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func txContext() context.Context { return db.ContextWithTx(context.Background(), fakeTx{}) }

func inTx(t *testing.T, deps pluginkit.ServiceDeps, fn func(ctx context.Context) error) error {
	t.Helper()
	return deps.TxMgr.WithTx(txContext(), func(ctx context.Context, _ db.Tx) error { return fn(ctx) })
}

func saleSource(id string) plugincaps.BillingSource {
	return plugincaps.BillingSource{Type: plugincaps.BillingSourceSale, ID: id, CustomerID: "cu-1"}
}

func countTickets(t *testing.T, repo *testutil.MockEntityRepository, filter map[string]any) int {
	t.Helper()
	rows, _, err := repo.List(context.Background(), "IssuedTicket", filter, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

// A till line of a product a ticket type is sold as issues one ticket per
// unit, once: the same sale billed again returns the same tickets.
func TestBillSourceIssuesOneTicketPerUnitOnce(t *testing.T) {
	svc, repo, deps := billingFixture(t)
	lines := []plugincaps.BillingLine{
		{Line: 0, ProductID: "prod-coffee", Quantity: 1, UnitNet: 3},
		{Line: 1, ProductID: "prod-adult", Quantity: 2, UnitNet: 25},
	}
	var first, again []plugincaps.BilledItem
	if err := inTx(t, deps, func(ctx context.Context) (err error) {
		first, err = svc.BillSource(ctx, saleSource("sale-1"), lines)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := inTx(t, deps, func(ctx context.Context) (err error) {
		again, err = svc.BillSource(ctx, saleSource("sale-1"), lines)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(first) != 2 || len(again) != 2 || first[0].ID != again[0].ID || first[1].Code == "" || first[0].Line != 1 {
		t.Fatalf("first = %+v again = %+v", first, again)
	}
	if n := countTickets(t, repo, map[string]any{"sale_id": "sale-1"}); n != 2 {
		t.Fatalf("%d tickets for the sale, want 2", n)
	}
	ticket, _ := repo.Get(context.Background(), "IssuedTicket", first[0].ID)
	if ticket["customer_id"] != "cu-1" || conv.ToFloat64(ticket["unit_price"]) != 25 || ticket["source_unit"] != 0 {
		t.Fatalf("ticket = %+v", ticket)
	}
	tt, _ := repo.Get(context.Background(), "TicketType", "tt-1")
	if conv.ToFloat64(tt["quantity_available"]) != 8 {
		t.Fatalf("quantity_available = %v, want 8", tt["quantity_available"])
	}
}

// The event's capacity refuses the sale; a replayed offline sale was paid
// for and issues anyway.
func TestBillSourceCapacityAndReplay(t *testing.T) {
	svc, repo, deps := billingFixture(t)
	four := []plugincaps.BillingLine{{Line: 0, TicketTypeID: "tt-1", Quantity: 4, UnitNet: 25}}
	err := inTx(t, deps, func(ctx context.Context) error {
		_, err := svc.BillSource(ctx, saleSource("sale-big"), four)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "sold out") {
		t.Fatalf("err = %v, want sold out", err)
	}
	replay := saleSource("sale-offline")
	replay.Replay = true
	if err := inTx(t, deps, func(ctx context.Context) error {
		_, err := svc.BillSource(ctx, replay, four)
		return err
	}); err != nil {
		t.Fatalf("replayed sale: %v", err)
	}
	if n := countTickets(t, repo, map[string]any{"sale_id": "sale-offline"}); n != 4 {
		t.Fatalf("%d tickets, want 4", n)
	}
	if _, err := repo.Update(context.Background(), "Event", "ev-1", map[string]any{"status": "cancelled"}); err != nil {
		t.Fatal(err)
	}
	late := saleSource("sale-late")
	late.Replay = true
	var lateTickets []plugincaps.BilledItem
	if err := inTx(t, deps, func(ctx context.Context) (err error) {
		lateTickets, err = svc.BillSource(ctx, late, []plugincaps.BillingLine{{Line: 0, TicketTypeID: "tt-1", Quantity: 1, UnitNet: 25}})
		return err
	}); err != nil || len(lateTickets) != 1 {
		t.Fatalf("replayed sale for a cancelled event: %v %+v", err, lateTickets)
	}
	if got, _ := repo.Get(context.Background(), "IssuedTicket", lateTickets[0].ID); got["voided_at"] == nil {
		t.Fatalf("a replayed sale's ticket for a cancelled event is valid: %+v", got)
	}
	half := []plugincaps.BillingLine{{Line: 0, TicketTypeID: "tt-1", Quantity: 1.5}}
	if err := inTx(t, deps, func(ctx context.Context) error {
		_, err := svc.BillSource(ctx, saleSource("sale-half"), half)
		return err
	}); !apperr.IsBadRequest(err) {
		t.Fatalf("1.5 tickets: %v", err)
	}
}

func TestReverseSourceMixedSale(t *testing.T) {
	svc, repo, deps := billingFixture(t)
	src := saleSource("sale-mixed")
	if err := inTx(t, deps, func(ctx context.Context) error {
		_, err := svc.BillSource(ctx, src, []plugincaps.BillingLine{
			{Line: 0, ProductID: "prod-adult", Quantity: 1, UnitNet: 25},
			{Line: 1, ProductID: "prod-food", Quantity: 2, UnitNet: 5},
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	reverse := func(rev plugincaps.BillingReversal) error {
		return inTx(t, deps, func(ctx context.Context) error {
			return svc.ReverseSource(ctx, src, rev)
		})
	}
	food, ticket := 1, 0
	for _, rev := range []plugincaps.BillingReversal{
		{Line: &food, Quantity: 1, Ref: "food-line"},
		{ProductID: "prod-food", Quantity: 1, Ref: "food-product"},
	} {
		if err := reverse(rev); err != nil {
			t.Errorf("returning food by %s: %v", rev.Ref, err)
		}
	}
	if err := reverse(plugincaps.BillingReversal{Line: &ticket, Quantity: 0.5, Ref: "half"}); !apperr.IsBadRequest(err) {
		t.Errorf("fractional ticket refund: %v", err)
	}
	if err := reverse(plugincaps.BillingReversal{ProductID: "prod-adult", Quantity: 1, Ref: "full"}); err != nil {
		t.Fatal(err)
	}
	if got := countTickets(t, repo, map[string]any{"sale_id": src.ID, "refund_ref": "full"}); got != 1 {
		t.Errorf("refunded %d tickets, want 1", got)
	}
	if err := reverse(plugincaps.BillingReversal{Line: &ticket, Quantity: 1, Ref: "again"}); !apperr.IsBadRequest(err) {
		t.Errorf("second refund of the same ticket: %v", err)
	}
}

// A return gives back unused tickets of the line; a used one can't be given
// back; voiding the rest marks them refunded; a voided credit note can't
// reinstate tickets.
func TestReverseSourceGivesBackUnusedTickets(t *testing.T) {
	svc, repo, deps := billingFixture(t)
	var billed []plugincaps.BilledItem
	if err := inTx(t, deps, func(ctx context.Context) (err error) {
		billed, err = svc.BillSource(ctx, saleSource("sale-r"), []plugincaps.BillingLine{{Line: 0, TicketTypeID: "tt-1", Quantity: 3, UnitNet: 25}})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Update(context.Background(), "IssuedTicket", billed[0].ID, map[string]any{"status": "checked_in"}); err != nil {
		t.Fatal(err)
	}
	line := 0
	reverse := func(q float64, ref string) error {
		return inTx(t, deps, func(ctx context.Context) error {
			return svc.ReverseSource(ctx, saleSource("sale-r"), plugincaps.BillingReversal{Line: &line, Quantity: q, Ref: ref})
		})
	}
	if err := reverse(3, "ret-1"); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "only 2") {
		t.Fatalf("3 back with one used: %v", err)
	}
	if err := reverse(1, "ret-1"); err != nil {
		t.Fatal(err)
	}
	rows, _, _ := repo.List(context.Background(), "IssuedTicket", map[string]any{"sale_id": "sale-r", "refund_ref": "ret-1"}, 10, 0)
	if len(rows) != 1 || rows[0]["voided_at"] == nil || rows[0]["id"] == billed[0].ID {
		t.Fatalf("refunded = %+v, want one unused ticket voided", rows)
	}
	if err := inTx(t, deps, func(ctx context.Context) error {
		return svc.ReverseSource(ctx, saleSource("sale-r"), plugincaps.BillingReversal{Ref: "void:sale:sale-r"})
	}); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "already used") {
		t.Fatalf("voiding a sale with a used ticket: %v", err)
	}
	if err := inTx(t, deps, func(ctx context.Context) error {
		return svc.UndoReversal(ctx, saleSource("sale-r"), plugincaps.BillingReversal{Ref: "ret-1"})
	}); !apperr.IsBadRequest(err) {
		t.Fatalf("undoing a return that voided tickets: %v", err)
	}
}

// A ticket the event's cancellation voided is still owed a refund: the
// credit note or return that gives it back marks it refunded.
func TestReverseSourceRefundsACancelledEventsTicket(t *testing.T) {
	svc, repo, deps := billingFixture(t)
	var billed []plugincaps.BilledItem
	if err := inTx(t, deps, func(ctx context.Context) (err error) {
		billed, err = svc.BillSource(ctx, saleSource("sale-c"), []plugincaps.BillingLine{{Line: 0, TicketTypeID: "tt-1", Quantity: 1}})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Update(context.Background(), "IssuedTicket", billed[0].ID, map[string]any{"status": "voided", "voided": true, "void_reason": "event cancelled"}); err != nil {
		t.Fatal(err)
	}
	if err := inTx(t, deps, func(ctx context.Context) error {
		return svc.ReverseSource(ctx, saleSource("sale-c"), plugincaps.BillingReversal{ProductID: "prod-adult", Quantity: 1, Ref: "ret-c"})
	}); err != nil {
		t.Fatal(err)
	}
	if countTickets(t, repo, map[string]any{"refund_ref": "ret-c"}) != 1 {
		t.Fatal("the cancelled event's ticket was not marked refunded")
	}
}

type recordingInvoices struct {
	svc  *Service
	repo *testutil.MockEntityRepository
	got  map[string]any
}

// Create stands in for finance: it stores the issued invoice and bills its
// lines, as the invoice issue does.
func (r *recordingInvoices) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	r.got = data
	data["id"], data["invoice_number"] = "inv-bo", "INV-9"
	lines := []plugincaps.BillingLine{}
	for i, raw := range data["items"].([]any) {
		item := raw.(map[string]any)
		lines = append(lines, plugincaps.BillingLine{Line: i, TicketTypeID: conv.AsString(item["ticket_type_id"]), Quantity: conv.ToFloat64(item["quantity"])})
	}
	src := plugincaps.BillingSource{Type: plugincaps.BillingSourceInvoice, ID: "inv-bo", CustomerID: conv.AsString(data["customer_id"])}
	if _, err := r.svc.BillSource(ctx, src, lines); err != nil {
		return nil, err
	}
	return data, nil
}

// The box office bills a priced ticket on an invoice, which issues it; a free
// ticket issues at once. A billed ticket is given back on its document, not
// voided on its own.
func TestBoxOfficeBillsPricedTickets(t *testing.T) {
	svc, repo, _ := billingFixture(t)
	invoices := &recordingInvoices{svc: svc, repo: repo}
	svc.invoices = invoices
	if _, err := svc.IssueNewTicket(txContext(), map[string]any{"ticket_type_id": "tt-1"}); !apperr.IsBadRequest(err) {
		t.Fatalf("priced ticket without a customer: %v", err)
	}
	ticket, err := svc.IssueNewTicket(txContext(), map[string]any{"ticket_type_id": "tt-1", "customer_id": "cu-1"})
	if err != nil {
		t.Fatal(err)
	}
	line := invoices.got["items"].([]any)[0].(map[string]any)
	if ticket["invoice_id"] != "inv-bo" || ticket["invoice_number"] != "INV-9" || line["unit_price"] != 25.0 || line["product_id"] != "prod-adult" {
		t.Fatalf("ticket = %+v line = %+v", ticket, line)
	}
	if countTickets(t, repo, map[string]any{"ticket_type_id": "tt-1"}) != 1 {
		t.Fatal("the box office issued the priced ticket twice")
	}
	if _, err := svc.VoidTicket(txContext(), VoidTicketRequest{ID: conv.AsString(ticket["id"]), Reason: "changed mind"}); !apperr.IsBadRequest(err) ||
		!strings.Contains(err.Error(), "Credit it on the invoice") {
		t.Fatalf("voiding a billed ticket: %v", err)
	}
	free, err := svc.IssueNewTicket(txContext(), map[string]any{"ticket_type_id": "tt-free"})
	if err != nil || free["invoice_id"] != nil || free["ticket_code"] == nil {
		t.Fatalf("free ticket = %+v err = %v", free, err)
	}
}
