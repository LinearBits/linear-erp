package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// A movement lists the serials it carried joined by ", ", so a new serial
// holding a comma is refused when an adjustment would register it. One already
// in stock is left usable: it can still be written off.
func TestAdjustmentRefusesANewSerialWithAComma(t *testing.T) {
	svc, repo, _ := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true}})
	ctx := adjustmentCtx("u1")
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"track_serial_numbers": true}); err != nil {
		t.Fatal(err)
	}
	found := func(id, serial string) error {
		_, err := svc.AdjustStock(ctx, types.AdjustStockRequest{
			ID: id, ProductID: "p1", WarehouseID: "w1", AdjustmentType: "add", Quantity: 1, SerialNumbers: []string{serial},
		})
		return err
	}
	if err := found("adj-ok", "SN-9"); err != nil {
		t.Fatalf("registering SN-9: %v", err)
	}

	err := found("adj-comma", "A,B")
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "serial number A,B contains a comma") {
		t.Fatalf("registering A,B: err = %v, want a validation error naming the comma", err)
	}
	for entity, filter := range map[string]map[string]any{
		"SerialNumber":  {"serial": "A,B"},
		"StockMovement": {"reference_id": "adj-comma"},
	} {
		if rows, _, err := repo.List(ctx, entity, filter, 10, 0); err != nil || len(rows) != 0 {
			t.Fatalf("%s after the refusal = %v, err=%v, want none", entity, rows, err)
		}
	}

	seedSerials(repo, "w1", "A,B")
	if _, err := svc.AdjustStock(ctx, types.AdjustStockRequest{
		ID: "adj-out", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "damaged", Quantity: 1, SerialNumbers: []string{"A,B"},
	}); err != nil {
		t.Fatalf("writing off a stored serial with a comma: %v", err)
	}
}

func TestCheckNewSerials(t *testing.T) {
	if err := CheckNewSerials([]string{"SN-1", "SN 2", "SN/3"}); err != nil {
		t.Fatalf("plain serials: %v", err)
	}
	if err := CheckNewSerials([]string{"SN-1", "A, B"}); !apperr.IsBadRequest(err) {
		t.Fatalf("err = %v, want a validation error", err)
	}
}
