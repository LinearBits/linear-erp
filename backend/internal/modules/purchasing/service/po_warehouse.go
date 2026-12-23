package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const orderWarehouseField = "warehouse_id"

var warehouseAddressFields = []string{"name", "address", "city", "state", "postal_code", "country"}

// checkActiveWarehouse validates the warehouse data names, when it names one:
// a working one of the company.
func checkActiveWarehouse(ctx context.Context, port plugincaps.CRUDPort, data map[string]any) error {
	_, err := activeWarehouse(ctx, port, data)
	return err
}

func activeWarehouse(ctx context.Context, port plugincaps.CRUDPort, data map[string]any) (map[string]any, error) {
	raw, sent := data[orderWarehouseField]
	if !sent {
		return nil, nil
	}
	id := strings.TrimSpace(conv.AsString(raw))
	if id == "" {
		data[orderWarehouseField] = nil
		return nil, nil
	}
	warehouse, err := port.Get(ctx, "Warehouse", id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if warehouse == nil || conv.ToBool(warehouse["archived"]) || (warehouse["is_active"] != nil && !conv.ToBool(warehouse["is_active"])) {
		return nil, apperr.Validation("choose one of your active warehouses, or leave it empty").
			WithDetails(map[string]any{"field": orderWarehouseField})
	}
	data[orderWarehouseField] = id
	return warehouse, nil
}

// deliverToWarehouse checks the warehouse a new order is for and, when the
// order names no delivery address, sends it to that warehouse's.
func (h purchaseOrderHooks) deliverToWarehouse(ctx context.Context, data map[string]any) error {
	warehouse, err := activeWarehouse(ctx, h.port, data)
	if err != nil || data["shipping_address"] != nil {
		return err
	}
	if address := warehouseAddress(warehouse); address != nil {
		data["shipping_address"] = address
	}
	return nil
}

// moveToWarehouse does the same for a stored order. One sent to another
// warehouse is delivered there, or to the company's address when that
// warehouse has none, unless the patch says where.
func (h purchaseOrderHooks) moveToWarehouse(ctx context.Context, id string, patch map[string]any) error {
	warehouse, err := activeWarehouse(ctx, h.port, patch)
	if _, sent := patch[orderWarehouseField]; err != nil || !sent {
		return err
	}
	if _, sent := patch["shipping_address"]; sent {
		return nil
	}
	order, err := h.port.Get(ctx, "PurchaseOrder", id)
	if err != nil {
		return err
	}
	if conv.AsString(order[orderWarehouseField]) == conv.AsString(patch[orderWarehouseField]) {
		return nil
	}
	patch["shipping_address"] = nil
	if address := warehouseAddress(warehouse); address != nil {
		patch["shipping_address"] = address
	}
	return nil
}

func warehouseAddress(warehouse map[string]any) map[string]any {
	if strings.TrimSpace(conv.AsString(warehouse["address"])) == "" {
		return nil
	}
	address := map[string]any{}
	for _, field := range warehouseAddressFields {
		if part := strings.TrimSpace(conv.AsString(warehouse[field])); part != "" {
			address[field] = part
		}
	}
	return address
}
