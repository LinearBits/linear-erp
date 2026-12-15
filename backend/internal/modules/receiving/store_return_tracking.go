package receiving

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// returnTrackingMove is what one returned line takes out of tracking: its
// serials (each still an available unit of the product in the warehouse the
// goods leave) or Quantity of its batch.
type returnTrackingMove struct {
	ProductID, VariantID, WarehouseID string
	SerialNumbers                     []string
	BatchNumber                       string
	Quantity                          float64
}

// returnTrackingMoves are the tracking moves of a return's picks: the
// serials each pick names, and the batch its receipt line came in under.
func returnTrackingMoves(rec lockedReceipt, picks []returnedLine) []returnTrackingMove {
	var out []returnTrackingMove
	for _, p := range picks {
		l := rec.Lines[p.Line]
		if len(p.SerialNumbers) == 0 && strings.TrimSpace(l.BatchNumber) == "" {
			continue
		}
		out = append(out, returnTrackingMove{
			ProductID: l.ProductID, VariantID: l.VariantID, WarehouseID: firstNonBlank(l.WarehouseID, rec.WarehouseID),
			SerialNumbers: p.SerialNumbers, BatchNumber: strings.TrimSpace(l.BatchNumber), Quantity: p.Quantity,
		})
	}
	return out
}

const lockReturnSerialsSQL = `SELECT serial, COALESCE(product_id, ''), COALESCE(product_variant_id, ''),
		COALESCE(warehouse_id, ''), LOWER(COALESCE(status, ''))
	FROM serial_numbers
	WHERE tenant_id::text = $1 AND company_id = $2 AND serial = ANY($3) AND deleted_at IS NULL
	ORDER BY serial
	FOR UPDATE`

const returnSerialsSQL = `UPDATE serial_numbers
	SET status = 'returned', updated_at = NOW(),
		raw_payload = COALESCE(raw_payload, '{}'::jsonb) || jsonb_build_object('supplier_return_id', $4::text)
	WHERE tenant_id::text = $1 AND company_id = $2 AND serial = ANY($3) AND deleted_at IS NULL`

const returnBatchSQL = `UPDATE batches
	SET quantity = quantity - $5::numeric,
		status = CASE WHEN quantity - $5::numeric <= 0 THEN 'depleted' ELSE status END,
		updated_at = NOW()
	WHERE tenant_id::text = $1 AND company_id = $2 AND product_id = $3 AND batch_number = $4
		AND deleted_at IS NULL AND quantity >= $5::numeric`

type returnSerialRow struct {
	productID, variantID, warehouseID, status string
}

// ReturnTracking marks the serials sent back as returned (they leave stock
// with the goods, so they can no longer be sold) and takes the returned
// quantities out of their batches. A serial no longer available in the
// warehouse, or a batch holding fewer units, is refused: those goods were
// already sold or moved and cannot go back.
func (s *postgresGoodsReceiptStore) ReturnTracking(ctx context.Context, scope receiptScope, returnID string, moves []returnTrackingMove) error {
	q := s.q(ctx)
	for _, m := range moves {
		if len(m.SerialNumbers) == 0 {
			continue
		}
		rows, err := q.Query(ctx, lockReturnSerialsSQL, scope.TenantID, scope.CompanyID, m.SerialNumbers)
		if err != nil {
			return fmt.Errorf("lock returned serial numbers: %w", err)
		}
		found := make(map[string]returnSerialRow, len(m.SerialNumbers))
		for rows.Next() {
			var sn string
			var row returnSerialRow
			if err := rows.Scan(&sn, &row.productID, &row.variantID, &row.warehouseID, &row.status); err != nil {
				rows.Close()
				return fmt.Errorf("read returned serial number: %w", err)
			}
			found[sn] = row
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("read returned serial numbers: %w", err)
		}
		for _, sn := range m.SerialNumbers {
			if err := checkReturnSerial(sn, found[sn], m); err != nil {
				return err
			}
		}
		if _, err := q.Exec(ctx, returnSerialsSQL, scope.TenantID, scope.CompanyID, m.SerialNumbers, returnID); err != nil {
			return fmt.Errorf("mark serial numbers returned: %w", err)
		}
	}
	for _, m := range moves {
		if m.BatchNumber == "" || len(m.SerialNumbers) > 0 {
			continue
		}
		qty := money.Round(m.Quantity, money.MaxDecimals)
		tag, err := q.Exec(ctx, returnBatchSQL, scope.TenantID, scope.CompanyID, m.ProductID, m.BatchNumber, qty)
		if err != nil {
			return fmt.Errorf("take returned units out of batch %s: %w", m.BatchNumber, err)
		}
		if tag.RowsAffected() != 1 {
			return apperr.Conflict(fmt.Sprintf("batch %s no longer holds %s unit(s) to send back", m.BatchNumber, formatQuantity(qty)))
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
	case row.status != "available":
		return apperr.Conflict(fmt.Sprintf("serial number %s is %s, not in stock; it cannot be sent back", sn, row.status))
	case row.warehouseID != m.WarehouseID:
		return apperr.Conflict("serial number " + sn + " is no longer in the warehouse the goods were received into")
	}
	return nil
}
