package pluginkit

import (
	"context"
	"errors"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// NameLineUnits puts on line, a sales invoice line a module bills for what it
// sold itself (a booking, a ticket), the warehouse its product ships from and
// the serial numbers or batches it ships, so the invoice can take them out of
// stock: named are the ones the caller's user chose, and inventory chooses
// what is missing (plugincaps.UnitPickPort). A line without a product, or of
// one that is not tracked, is left as it is. So is every line while the
// company keeps Inventory off, apart from what was named.
func NameLineUnits(ctx context.Context, reg ServiceRegistry, line map[string]any, named plugincaps.UnitPick) error {
	productID := strings.TrimSpace(conv.AsString(line["product_id"]))
	if productID == "" {
		return nil
	}
	units, err := UnitPickFromRegistry(reg).PickUnits(ctx, plugincaps.UnitPickRequest{
		ProductID: productID,
		VariantID: strings.TrimSpace(conv.AsString(conv.FirstNonNil(line["variant_id"], line["product_variant_id"]))),
		Quantity:  conv.ToFloat64(line["quantity"]),
		Named:     named,
	})
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		units, err = named, nil
	}
	if err != nil {
		return err
	}
	if units.WarehouseID != "" {
		line["warehouse_id"] = units.WarehouseID
	}
	if len(units.SerialNumbers) > 0 {
		line["serial_numbers"] = units.SerialNumbers
	}
	if len(units.Batches) > 0 {
		line["batches"] = units.Batches
	}
	return nil
}
