package inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

const existingSerialsSQL = `SELECT serial FROM serial_numbers
		WHERE tenant_id::text = $1 AND company_id = $2 AND serial = ANY($3) AND deleted_at IS NULL
		ORDER BY serial`

const insertSerialsBatchSQL = `INSERT INTO serial_numbers (
					id, tenant_id, company_id, product_id, product_variant_id, warehouse_id, serial, status,
					purchase_order_id, notes, raw_payload, created_by_id
				)
				SELECT gen_random_uuid()::text, $1::uuid, $2, v.product_id, NULLIF(v.variant_id, ''), v.warehouse_id, v.serial, 'available',
					NULLIF($3, ''), $4, jsonb_build_object('goods_receipt_id', $5::text), NULLIF($6, '')
				FROM unnest($7::text[], $8::text[], $9::text[], $10::text[]) AS v(product_id, variant_id, warehouse_id, serial)
				RETURNING to_jsonb(serial_numbers)`

type inventoryTrackingPort struct {
	pool     db.Pool
	products service.StockFactsSource
}

// NewInventoryTrackingPort loads product tracking flags (catalog's, through
// products) and records serials.
func NewInventoryTrackingPort(pool db.Pool, products service.StockFactsSource) plugincaps.InventoryTrackingPort {
	return &inventoryTrackingPort{pool: pool, products: products}
}

func (p *inventoryTrackingPort) q(ctx context.Context) db.DBTX {
	if tx := db.TxFromContext(ctx); tx != nil {
		return tx
	}
	return p.pool
}

// ProductTracking returns catalog's serial and batch flags for the keys
// (catalog.stock_facts, in the transaction ctx carries); a key whose product
// is not the company's is refused. Without catalog nothing is tracked.
func (p *inventoryTrackingPort) ProductTracking(ctx context.Context, tenantID, companyID string, keys []plugincaps.TrackingKey) (map[plugincaps.TrackingKey]plugincaps.TrackingFlags, error) {
	out := make(map[plugincaps.TrackingKey]plugincaps.TrackingFlags, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	var catalog plugincaps.CatalogStockFactsPort
	ok := false
	if p.products != nil {
		var err error
		if catalog, ok, err = p.products(ctx); err != nil {
			return nil, fmt.Errorf("load product tracking: %w", err)
		}
	}
	if !ok {
		for _, k := range keys {
			out[k] = plugincaps.TrackingFlags{}
		}
		return out, nil
	}
	flags, err := catalog.ProductTracking(ctx, tenantID, companyID, keys)
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		t, found := flags[k]
		if !found {
			return nil, apperr.Validation("product " + k.ProductID + " was not found")
		}
		out[k] = t
	}
	return out, nil
}

func (p *inventoryTrackingPort) ExistingSerials(ctx context.Context, tenantID, companyID string, serials []string) ([]string, error) {
	rows, err := p.q(ctx).Query(ctx, existingSerialsSQL, tenantID, companyID, serials)
	if err != nil {
		return nil, fmt.Errorf("check serial numbers: %w", err)
	}
	defer rows.Close()
	var taken []string
	for rows.Next() {
		var sn string
		if err := rows.Scan(&sn); err != nil {
			return nil, fmt.Errorf("read serial number: %w", err)
		}
		taken = append(taken, sn)
	}
	return taken, rows.Err()
}

func (p *inventoryTrackingPort) RecordTracking(ctx context.Context, tenantID, companyID, userID string, head plugincaps.InventoryTrackingHead, lines []plugincaps.InventoryTrackingLine) error {
	for _, l := range lines {
		if err := service.CheckNewSerials(l.SerialNumbers); err != nil {
			return err
		}
	}
	q := p.q(ctx)
	note := "Goods receipt " + head.Number
	var productIDs, variantIDs, warehouseIDs, serials []string
	for _, l := range lines {
		for _, sn := range l.SerialNumbers {
			productIDs = append(productIDs, l.ProductID)
			variantIDs = append(variantIDs, l.VariantID)
			warehouseIDs = append(warehouseIDs, l.WarehouseID)
			serials = append(serials, sn)
		}
	}
	if len(serials) == 0 {
		return nil
	}
	rows, err := q.Query(ctx, insertSerialsBatchSQL,
		tenantID, companyID, head.PurchaseOrderID, note, head.ID, userID,
		productIDs, variantIDs, warehouseIDs, serials)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return apperr.Conflict("one or more serial numbers are already registered")
		}
		return fmt.Errorf("register serial numbers: %w", err)
	}
	defer rows.Close()
	var created []map[string]any
	for rows.Next() {
		var serial map[string]any
		if err := rows.Scan(&serial); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return apperr.Conflict("one or more serial numbers are already registered")
			}
			return fmt.Errorf("read registered serial number: %w", err)
		}
		created = append(created, serial)
	}
	if err := rows.Err(); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return apperr.Conflict("one or more serial numbers are already registered")
		}
		return fmt.Errorf("register serial numbers: %w", err)
	}
	// The receipt was judged itself.
	settled := rulehooks.Settled(ctx)
	for _, serial := range created {
		if err := crud.PublishCreated(settled, "SerialNumber", conv.AsString(serial["id"]), serial); err != nil {
			return err
		}
	}
	return nil
}

var _ plugincaps.InventoryTrackingPort = (*inventoryTrackingPort)(nil)
