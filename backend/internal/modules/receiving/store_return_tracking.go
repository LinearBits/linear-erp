package receiving

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// returnTrackingMove is the serials one returned line takes out of stock: each
// is still an available unit of the product in the warehouse the goods leave.
type returnTrackingMove struct {
	ProductID, VariantID, WarehouseID string
	SerialNumbers                     []string
}

// batches is the line's batch as a stock line of quantity carries it: the one
// its goods came in under. A serial-tracked line has none.
func (l receiptLine) batches(quantity float64) []plugincaps.StockBatch {
	number := strings.TrimSpace(l.BatchNumber)
	if number == "" || len(l.SerialNumbers) > 0 {
		return nil
	}
	return []plugincaps.StockBatch{{
		BatchNumber: number, Quantity: money.Round(quantity, money.MaxDecimals), ExpiryDate: strings.TrimSpace(l.ExpiryDate),
	}}
}

// returnTrackingMoves are the serials a return's picks name.
func returnTrackingMoves(rec lockedReceipt, picks []returnedLine) []returnTrackingMove {
	var out []returnTrackingMove
	for _, p := range picks {
		l := rec.Lines[p.Line]
		if len(p.SerialNumbers) == 0 {
			continue
		}
		out = append(out, returnTrackingMove{
			ProductID: l.ProductID, VariantID: l.VariantID, WarehouseID: firstNonBlank(l.WarehouseID, rec.WarehouseID),
			SerialNumbers: p.SerialNumbers,
		})
	}
	return out
}

const lockReturnSerialsSQL = `SELECT serial, COALESCE(product_id, ''), COALESCE(product_variant_id, ''),
		COALESCE(warehouse_id, ''), LOWER(COALESCE(status, ''))
	FROM serial_numbers
	WHERE tenant_id::text = $1 AND company_id = $2 AND serial = ANY($3) AND deleted_at IS NULL
	ORDER BY id
	FOR UPDATE`

const returnSerialsSQL = `UPDATE serial_numbers
	SET status = 'returned', updated_at = NOW(),
		raw_payload = COALESCE(raw_payload, '{}'::jsonb) || jsonb_build_object('supplier_return_id', $4::text)
	WHERE tenant_id::text = $1 AND company_id = $2 AND serial = ANY($3) AND deleted_at IS NULL
	RETURNING to_jsonb(serial_numbers)`

// serialInStock is the status of a serial number whose unit is in stock.
const serialInStock = "available"

type returnSerialRow struct {
	productID, variantID, warehouseID, status string
}

// ReturnTracking marks the serials sent back as returned: they leave stock
// with the goods, so they can no longer be sold. A serial no longer available
// in the warehouse is refused: it was already sold or moved and cannot go back.
func (s *postgresGoodsReceiptStore) ReturnTracking(ctx context.Context, scope receiptScope, returnID string, moves []returnTrackingMove) error {
	q := s.q(ctx)
	var serials []string
	for _, m := range moves {
		serials = append(serials, m.SerialNumbers...)
	}
	// All at once and by id, as every document locks its serials.
	rows, err := q.Query(ctx, lockReturnSerialsSQL, scope.TenantID, scope.CompanyID, serials)
	if err != nil {
		return fmt.Errorf("lock returned serial numbers: %w", err)
	}
	defer rows.Close()
	found := make(map[string]returnSerialRow, len(serials))
	for rows.Next() {
		var sn string
		var row returnSerialRow
		if err := rows.Scan(&sn, &row.productID, &row.variantID, &row.warehouseID, &row.status); err != nil {
			return fmt.Errorf("read returned serial number: %w", err)
		}
		found[sn] = row
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read returned serial numbers: %w", err)
	}
	for _, m := range moves {
		for _, sn := range m.SerialNumbers {
			if err := checkReturnSerial(sn, found[sn], m); err != nil {
				return err
			}
		}
	}
	if rows, err = q.Query(ctx, returnSerialsSQL, scope.TenantID, scope.CompanyID, serials, returnID); err != nil {
		return fmt.Errorf("mark serial numbers returned: %w", err)
	}
	returned, err := pgx.CollectRows(rows, pgx.RowTo[map[string]any])
	if err != nil {
		return fmt.Errorf("mark serial numbers returned: %w", err)
	}
	for _, serial := range returned {
		// A serial follows from the return that names it.
		if err := crud.PublishStatusChange(rulehooks.Settled(ctx), "SerialNumber", conv.AsString(serial["id"]),
			map[string]any{"status": serialInStock}, serial); err != nil {
			return err
		}
	}
	return nil
}

func checkReturnSerial(sn string, row returnSerialRow, m returnTrackingMove) error {
	switch {
	case row.productID == "":
		return apperr.Validation("serial number " + sn + " is not registered")
	case row.productID != m.ProductID || (m.VariantID != "" && row.variantID != "" && row.variantID != m.VariantID):
		return apperr.Validation("serial number " + sn + " belongs to another product")
	case row.status != serialInStock:
		return apperr.Conflict(fmt.Sprintf("serial number %s is %s, not in stock; it cannot be sent back", sn, row.status))
	case row.warehouseID != m.WarehouseID:
		return apperr.Conflict("serial number " + sn + " is no longer in the warehouse the goods were received into")
	}
	return nil
}
