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
	if err != nil || warehouse == nil || data["shipping_address"] != nil || strings.TrimSpace(conv.AsString(warehouse["address"])) == "" {
		return err
	}
	address := map[string]any{}
	for _, field := range warehouseAddressFields {
		if part := strings.TrimSpace(conv.AsString(warehouse[field])); part != "" {
			address[field] = part
		}
	}
	data["shipping_address"] = address
	return nil
}
