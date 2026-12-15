package stockpost

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type outbox struct{ events []events.Event }

func (o *outbox) Enqueue(_ context.Context, ev events.Event) error {
	o.events = append(o.events, ev)
	return nil
}

type stock struct {
	plugincaps.InvoiceStockPort
	calls []string
}

func (s *stock) IssueInvoiceStock(_ context.Context, doc map[string]any) error {
	s.calls = append(s.calls, OpIssueInvoice+":"+doc["id"].(string))
	return nil
}

func (s *stock) RestockVoidedInvoice(_ context.Context, doc map[string]any) error {
	s.calls = append(s.calls, OpRestockVoidedInvoice+":"+doc["id"].(string))
	return nil
}

type drawer struct {
	reqs []plugincaps.AdjustRegisterCashOpsRequest
	err  error
}

func (d *drawer) AdjustRegisterCash(_ context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (any, error) {
	d.reqs = append(d.reqs, req)
	return nil, d.err
}

var scoped = tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

func TestInvoiceStockGoesToInventoryWhileItResolves(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	inv := &stock{}
	reg.Register(plugincaps.CapInvoiceStock, plugincaps.InvoiceStockPort(inv))
	box := &outbox{}
	if err := DeferringInvoiceStock(reg, box).IssueInvoiceStock(scoped, map[string]any{"id": "inv-1"}); err != nil {
		t.Fatal(err)
	}
	if len(inv.calls) != 1 || len(box.events) != 0 {
		t.Fatalf("inventory calls %v, deferred %d", inv.calls, len(box.events))
	}
}

func TestInvoiceStockWaitsOnTheOutboxWithoutInventory(t *testing.T) {
	box := &outbox{}
	port := DeferringInvoiceStock(pluginkit.NewServiceRegistry(), box)
	if err := port.IssueInvoiceStock(scoped, map[string]any{"id": "inv-1", "company_id": "c1"}); err != nil {
		t.Fatal(err)
	}
	if err := port.RestockVoidedInvoice(scoped, map[string]any{"id": "inv-1"}); err != nil {
		t.Fatal(err)
	}
	if len(box.events) != 2 || box.events[0].DedupKey == box.events[1].DedupKey ||
		box.events[0].DedupKey != "inventory.invoice_stock_requested:c1:issue_invoice:inv-1" || box.events[0].TenantID != "t1" {
		t.Fatalf("deferred = %+v", box.events)
	}
	inv := &stock{}
	for _, ev := range box.events {
		if err := ApplyInvoiceStock(scoped, inv, ev); err != nil {
			t.Fatal(err)
		}
	}
	if len(inv.calls) != 2 || inv.calls[0] != "issue_invoice:inv-1" || inv.calls[1] != "restock_voided_invoice:inv-1" {
		t.Fatalf("applied %v", inv.calls)
	}

	// Without a document id or an outbox the caller learns inventory is away.
	if err := port.IssueInvoiceStock(scoped, map[string]any{}); !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("no id: %v", err)
	}
	if err := DeferringInvoiceStock(pluginkit.NewServiceRegistry(), nil).IssueInvoiceStock(scoped, map[string]any{"id": "x"}); !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("no outbox: %v", err)
	}
	bad := box.events[0]
	bad.Payload = map[string]any{"op": "teleport", "document": map[string]any{"id": "inv-1"}}
	if err := ApplyInvoiceStock(scoped, inv, bad); err == nil {
		t.Fatal("an unknown operation must fail")
	}
}

func TestDrawerRefundWaitsOnTheOutboxWithoutPOS(t *testing.T) {
	box := &outbox{}
	req := plugincaps.AdjustRegisterCashOpsRequest{RegisterID: "reg-1", SessionID: "s-1", Type: "refund", Amount: 50,
		CompanyID: "c1", ReferenceType: "customer_settlement", ReferenceID: "pay-1", IdempotencyKey: "void-refund:pay-1"}
	if _, err := DeferringRegisterCash(pluginkit.NewServiceRegistry(), box).AdjustRegisterCash(scoped, req); err != nil {
		t.Fatal(err)
	}
	if len(box.events) != 1 || box.events[0].Type != EventRegisterCashRequested || box.events[0].DedupKey != "pos.register_cash_requested:c1:void-refund:pay-1" {
		t.Fatalf("deferred = %+v", box.events)
	}
	pos := &drawer{}
	if err := ApplyRegisterCash(scoped, pos, box.events[0]); err != nil || len(pos.reqs) != 1 || pos.reqs[0].Amount != 50 || pos.reqs[0].IdempotencyKey != req.IdempotencyKey {
		t.Fatalf("applied %+v, %v", pos.reqs, err)
	}
	// The session closed before the refund arrived: its cash was counted.
	pos.err = apperr.Conflict("session closed").WithDetails(map[string]any{"reason": "session_not_open"})
	if err := ApplyRegisterCash(scoped, pos, box.events[0]); err != nil {
		t.Fatalf("closed session: %v", err)
	}
	pos.err = apperr.Conflict("the register has an open session").WithDetails(map[string]any{"reason": "register_has_open_session"})
	if err := ApplyRegisterCash(scoped, pos, box.events[0]); err == nil {
		t.Fatal("another conflict must be retried")
	}

	// A movement without an idempotency key cannot be replayed safely.
	req.IdempotencyKey = ""
	if _, err := DeferringRegisterCash(pluginkit.NewServiceRegistry(), box).AdjustRegisterCash(scoped, req); !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("no idempotency key: %v", err)
	}
}
