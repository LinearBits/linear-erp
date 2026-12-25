package pluginkit

import (
	"context"
	"errors"
	"reflect"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type stockWithoutPicks struct{}

func (stockWithoutPicks) AtomicStockUpdate(context.Context, plugincaps.StockUpdateRequest) (plugincaps.StockUpdateResult, error) {
	return plugincaps.StockUpdateResult{}, nil
}

// unitPicker is inventory as a billing module sees it.
type unitPicker struct {
	stockWithoutPicks
	asked []plugincaps.UnitPickRequest
	pick  plugincaps.UnitPick
	err   error
}

func (p *unitPicker) PickUnits(_ context.Context, req plugincaps.UnitPickRequest) (plugincaps.UnitPick, error) {
	p.asked = append(p.asked, req)
	return p.pick, p.err
}

func TestNameLineUnits(t *testing.T) {
	ctx := context.Background()
	named := plugincaps.UnitPick{SerialNumbers: []string{"S9"}}
	line := func() map[string]any {
		return map[string]any{"product_id": " phone ", "variant_id": "v1", "quantity": 2}
	}

	// Inventory is off: only what the user named reaches the line.
	off := NewServiceRegistry()
	plain := line()
	if err := NameLineUnits(ctx, off, plain, plugincaps.UnitPick{}); err != nil || !reflect.DeepEqual(plain, line()) {
		t.Fatalf("without inventory: %v %+v", err, plain)
	}
	kept := line()
	if err := NameLineUnits(ctx, off, kept, named); err != nil || !reflect.DeepEqual(kept["serial_numbers"], []string{"S9"}) || kept["warehouse_id"] != nil {
		t.Fatalf("named units without inventory: %v %+v", err, kept)
	}

	picker := &unitPicker{pick: plugincaps.UnitPick{
		WarehouseID: "w1", SerialNumbers: []string{"S1", "S2"}, Batches: []plugincaps.StockBatch{{BatchNumber: "B1", Quantity: 2}},
	}}
	reg := NewServiceRegistry()
	reg.Register(plugincaps.CapInventoryStock, plugincaps.InventoryPort(picker))
	service := map[string]any{"description": "Advice", "quantity": 1}
	if err := NameLineUnits(ctx, reg, service, named); err != nil || len(picker.asked) != 0 || len(service) != 2 {
		t.Fatalf("a line without a product: %v %+v, asked %d times", err, service, len(picker.asked))
	}
	picked := line()
	if err := NameLineUnits(ctx, reg, picked, named); err != nil {
		t.Fatal(err)
	}
	want := plugincaps.UnitPickRequest{ProductID: "phone", VariantID: "v1", Quantity: 2, Named: named}
	if len(picker.asked) != 1 || !reflect.DeepEqual(picker.asked[0], want) {
		t.Fatalf("asked %+v, want %+v", picker.asked, want)
	}
	if picked["warehouse_id"] != "w1" || !reflect.DeepEqual(picked["serial_numbers"], []string{"S1", "S2"}) ||
		!reflect.DeepEqual(picked["batches"], []plugincaps.StockBatch{{BatchNumber: "B1", Quantity: 2}}) {
		t.Fatalf("line = %+v", picked)
	}

	// An untracked product: nothing is chosen, and the line stays as it was.
	picker.pick = plugincaps.UnitPick{}
	untracked := line()
	if err := NameLineUnits(ctx, reg, untracked, plugincaps.UnitPick{}); err != nil || !reflect.DeepEqual(untracked, line()) {
		t.Fatalf("untracked product: %v %+v", err, untracked)
	}

	picker.err = apperr.InsufficientStock("Not enough Phone with a serial number in stock: 2 needed, 1 there.")
	short := line()
	if err := NameLineUnits(ctx, reg, short, plugincaps.UnitPick{}); !errors.Is(err, picker.err) || !reflect.DeepEqual(short, line()) {
		t.Fatalf("too little in stock: %v %+v", err, short)
	}

	old := NewServiceRegistry()
	old.Register(plugincaps.CapInventoryStock, plugincaps.InventoryPort(stockWithoutPicks{}))
	if err := NameLineUnits(ctx, old, line(), plugincaps.UnitPick{}); err == nil || errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("a provider that chooses no units: %v", err)
	}
}
