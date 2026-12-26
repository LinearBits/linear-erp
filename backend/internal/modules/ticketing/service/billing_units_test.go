package service

import (
	"context"
	"reflect"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// unitPicker is inventory choosing the units of a tracked product.
type unitPicker struct {
	asked []plugincaps.UnitPickRequest
	err   error
}

func (*unitPicker) AtomicStockUpdate(context.Context, plugincaps.StockUpdateRequest) (plugincaps.StockUpdateResult, error) {
	return plugincaps.StockUpdateResult{}, nil
}

func (p *unitPicker) PickUnits(_ context.Context, req plugincaps.UnitPickRequest) (plugincaps.UnitPick, error) {
	p.asked = append(p.asked, req)
	if p.err != nil {
		return plugincaps.UnitPick{}, p.err
	}
	out := req.Named
	if out.WarehouseID == "" {
		out.WarehouseID = "wh-main"
	}
	if len(out.Batches) == 0 {
		out.Batches = []plugincaps.StockBatch{{BatchNumber: "B-EARLY", Quantity: req.Quantity}}
	}
	return out, nil
}

// A priced ticket of a type sold as a tracked product is invoiced with the
// units inventory chose, or the ones the seller named; too little in stock
// sells no ticket.
func TestBoxOfficeNamesTheUnitsATicketShips(t *testing.T) {
	svc, repo, _ := billingFixture(t)
	invoices := &recordingInvoices{svc: svc, repo: repo}
	svc.invoices = invoices
	picker := &unitPicker{}
	svc.deps.Registry.Register(plugincaps.CapInventoryStock, plugincaps.InventoryPort(picker))
	line := func() map[string]any { return invoices.got["items"].([]any)[0].(map[string]any) }

	if _, err := svc.IssueNewTicket(txContext(), map[string]any{"ticket_type_id": "tt-1", "customer_id": "cu-1"}); err != nil {
		t.Fatal(err)
	}
	if want := (plugincaps.UnitPickRequest{ProductID: "prod-adult", Quantity: 1}); !reflect.DeepEqual(picker.asked[0], want) {
		t.Fatalf("asked %+v, want %+v", picker.asked[0], want)
	}
	if got := line(); got["warehouse_id"] != "wh-main" || !reflect.DeepEqual(got["batches"], []plugincaps.StockBatch{{BatchNumber: "B-EARLY", Quantity: 1}}) {
		t.Fatalf("line = %+v", got)
	}

	if _, err := svc.IssueNewTicket(txContext(), map[string]any{
		"ticket_type_id": "tt-1", "customer_id": "cu-1", "warehouse_id": "wh-door",
		"batches": []any{map[string]any{"batch_number": "B-9", "quantity": 1}},
	}); err != nil {
		t.Fatal(err)
	}
	named := []plugincaps.StockBatch{{BatchNumber: "B-9", Quantity: 1}}
	if got := line(); got["warehouse_id"] != "wh-door" || !reflect.DeepEqual(got["batches"], named) || !reflect.DeepEqual(picker.asked[1].Named.Batches, named) {
		t.Fatalf("line = %+v, asked %+v", got, picker.asked[1])
	}
	if _, err := svc.IssueNewTicket(txContext(), map[string]any{"ticket_type_id": "tt-1", "customer_id": "cu-1", "serial_numbers": "S1"}); !apperr.IsBadRequest(err) {
		t.Fatalf("serial numbers that are not a list: %v", err)
	}

	sold := countTickets(t, repo, map[string]any{"ticket_type_id": "tt-1"})
	invoices.got = nil
	picker.err = apperr.InsufficientStock("Not enough Wristband in a batch that can be sold: 1 needed, 0 there.")
	if _, err := svc.IssueNewTicket(txContext(), map[string]any{"ticket_type_id": "tt-1", "customer_id": "cu-1"}); err == nil || err.Error() != picker.err.Error() {
		t.Fatalf("selling without stock = %v, want %v", err, picker.err)
	}
	if n := countTickets(t, repo, map[string]any{"ticket_type_id": "tt-1"}); n != sold || invoices.got != nil {
		t.Fatalf("%d tickets after a sale without stock, %d before; invoice %+v", n, sold, invoices.got)
	}

	// A free ticket bills nothing and ships nothing.
	asked := len(picker.asked)
	if _, err := svc.IssueNewTicket(txContext(), map[string]any{"ticket_type_id": "tt-free"}); err != nil || len(picker.asked) != asked {
		t.Fatalf("free ticket: %v, inventory asked %d more times", err, len(picker.asked)-asked)
	}
}
