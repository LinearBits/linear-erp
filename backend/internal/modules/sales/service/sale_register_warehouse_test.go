package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type registerWithWarehouse struct {
	stubPOSLookupPort
	warehouse string
}

func (r registerWithWarehouse) GetRegister(_ context.Context, id string) (map[string]any, error) {
	return map[string]any{"id": id, "warehouse_id": r.warehouse}, nil
}

// A till sells from its register's warehouse: a warehouse_id the client sends
// on the sale or a line may not move the stock elsewhere.
func TestResolveSaleWarehouse_RegisterWarehouseWins(t *testing.T) {
	svc := &DefaultService{posLookup: registerWithWarehouse{warehouse: "wh-1"}}
	ctx := context.Background()
	base := saleParams{RegisterID: "reg-1", CompanyID: "c1", Items: []types.ProcessSaleItem{{ProductID: "p1", Quantity: 1}}}

	if wid, err := svc.resolveSaleWarehouseID(ctx, base); err != nil || wid != "wh-1" {
		t.Fatalf("no client warehouse: %q, %v; want wh-1", wid, err)
	}
	same := base
	same.WarehouseID = "wh-1"
	if wid, err := svc.resolveSaleWarehouseID(ctx, same); err != nil || wid != "wh-1" {
		t.Fatalf("the register's own warehouse: %q, %v", wid, err)
	}
	other := base
	other.WarehouseID = "wh-2"
	if _, err := svc.resolveSaleWarehouseID(ctx, other); apperr.HTTPStatus(err) != 422 {
		t.Fatalf("a sale warehouse other than the register's: err = %v, want refused", err)
	}
	line := base
	line.Items = []types.ProcessSaleItem{{ProductID: "p1", Quantity: 1, WarehouseID: "wh-2"}}
	if _, err := svc.resolveSaleWarehouseID(ctx, line); apperr.HTTPStatus(err) != 422 {
		t.Fatalf("a line warehouse other than the register's: err = %v, want refused", err)
	}
}
