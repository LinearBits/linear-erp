package inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const existingSerialsSQL = `SELECT serial FROM serial_numbers
		WHERE tenant_id::text = $1 AND company_id = $2 AND serial = ANY($3) AND deleted_at IS NULL
		ORDER BY serial`

const insertSerialSQL = `INSERT INTO serial_numbers (
					id, tenant_id, company_id, product_id, product_variant_id, warehouse_id, serial, status,
					purchase_order_id, notes, raw_payload, created_by_id
				) VALUES (gen_random_uuid()::text, $1::uuid, $2, $3, NULLIF($4, ''), $5, $6, 'available',
					NULLIF($7, ''), $8, jsonb_build_object('goods_receipt_id', $9::text), NULLIF($10, ''))`

const upsertBatchSQL = `INSERT INTO batches (id, tenant_id, company_id, product_id, batch_number, expiry_date, quantity, status, created_by_id)
			VALUES (gen_random_uuid()::text, $1::uuid, $2, $3, $4, NULLIF($5, '')::date, $6, 'active', NULLIF($7, ''))
			ON CONFLICT (tenant_id, company_id, product_id, batch_number) WHERE deleted_at IS NULL
			DO UPDATE SET quantity = COALESCE(batches.quantity, 0) + EXCLUDED.quantity, status = 'active',
				expiry_date = COALESCE(batches.expiry_date, EXCLUDED.expiry_date), updated_at = NOW()
			RETURNING COALESCE(to_char(expiry_date, 'YYYY-MM-DD'), '')`

type inventoryTrackingPort struct {
	pool     db.Pool
	products service.StockFactsSource
}

// NewInventoryTrackingPort loads product tracking flags (catalog's, through
// products) and records serials/batches.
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
	for _, l := range lines {
		for _, sn := range l.SerialNumbers {
			if _, err := q.Exec(ctx, insertSerialSQL,
				tenantID, companyID, l.ProductID, l.VariantID, l.WarehouseID, sn,
				head.PurchaseOrderID, note, head.ID, userID); err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					return apperr.Conflict("serial number " + sn + " is already registered")
				}
				return fmt.Errorf("register serial number: %w", err)
			}
		}
		if l.BatchNumber == "" {
			continue
		}
		var storedExpiry string
		if err := q.QueryRow(ctx, upsertBatchSQL,
			tenantID, companyID, l.ProductID, l.BatchNumber, l.ExpiryDate, l.Quantity, userID,
		).Scan(&storedExpiry); err != nil {
			return fmt.Errorf("add to batch %s: %w", l.BatchNumber, err)
		}
		if l.ExpiryDate != "" && storedExpiry != l.ExpiryDate {
			return apperr.Conflict(fmt.Sprintf("batch %s already expires on %s, not %s", l.BatchNumber, storedExpiry, l.ExpiryDate))
		}
	}
	return nil
}

var _ plugincaps.InventoryTrackingPort = (*inventoryTrackingPort)(nil)
