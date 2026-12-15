package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// returnSerialsAndBatches checks each returned tracked line against what the
// sale sold and puts its units back. Serials must be sold to this sale; a
// restocked serial becomes available again in the warehouse its sale line left
// from (lineWarehouses, else warehouseID), one that is not restocked is marked
// returned. Batches must be ones the sale line took,
// up to what it took less earlier returns; restocked batch units go back onto
// their batch. Rows are locked in the return transaction.
func (s *DefaultService) returnSerialsAndBatches(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID string,
	saleRow map[string]any,
	priorReturns []map[string]any,
	reqItems []ProcessReturnItem,
	validated []plugincaps.ValidatedReturnItem,
	lineWarehouses map[string]string,
	warehouseID string,
	now time.Time,
) error {
	saleID := crud.Stringify(saleRow["id"])
	soldSerials := make(map[string]map[string]struct{})
	soldBatches := make(map[string]map[string]float64)
	for _, line := range recordedLinePicks(saleRow["items"]) {
		k := line.key()
		for _, sn := range line.SerialNumbers {
			if sn = strings.TrimSpace(sn); sn != "" {
				if soldSerials[k] == nil {
					soldSerials[k] = map[string]struct{}{}
				}
				soldSerials[k][sn] = struct{}{}
			}
		}
		for _, b := range line.Batches {
			if bn := strings.TrimSpace(b.BatchNumber); bn != "" && b.Quantity > 0 {
				if soldBatches[k] == nil {
					soldBatches[k] = map[string]float64{}
				}
				soldBatches[k][bn] += b.Quantity
			}
		}
	}
	returned := make(map[string]map[string]float64)
	for _, ret := range priorReturns {
		for _, line := range recordedLinePicks(ret["items"]) {
			for _, b := range line.Batches {
				addReturnedBatch(returned, line.key(), strings.TrimSpace(b.BatchNumber), b.Quantity)
			}
		}
	}

	cache := make(map[string]lineTracking)
	restockSerial := make(map[string]bool)
	serialInto := make(map[string]string)
	var serialOrder []string
	gives := make(map[batchKey]float64)
	for i, v := range validated {
		var in ProcessReturnItem
		if i < len(reqItems) {
			in = reqItems[i]
		}
		tr, err := s.saleLineTracking(ctx, cache, v.ProductID, v.VariantID)
		if err != nil {
			return err
		}
		k := saleStockLineKey(v.ProductID, v.VariantID)
		switch {
		case tr.serial:
			if len(in.Batches) > 0 {
				return apperr.Validation(fmt.Sprintf("product %s is serial-tracked: send serial_numbers, not batches", v.ProductID))
			}
			serials, err := checkLineSerials(v.ProductID, v.Quantity, in.SerialNumbers)
			if err != nil {
				return err
			}
			for _, sn := range serials {
				if _, ok := soldSerials[k][sn]; !ok {
					return apperr.Validation(fmt.Sprintf("serial number %s was not sold on this sale line", sn))
				}
				if _, dup := restockSerial[sn]; dup {
					return apperr.Validation(fmt.Sprintf("serial number %s is on more than one return line", sn))
				}
				restockSerial[sn] = in.restock()
				serialInto[sn] = lineWarehouses[k]
				if serialInto[sn] == "" {
					serialInto[sn] = warehouseID
				}
				serialOrder = append(serialOrder, sn)
			}
		case tr.batch:
			if len(in.SerialNumbers) > 0 {
				return apperr.Validation(fmt.Sprintf("product %s is batch-tracked: send batches, not serial_numbers", v.ProductID))
			}
			picks, err := checkLineBatches(v.ProductID, v.Quantity, in.Batches)
			if err != nil {
				return err
			}
			for _, pick := range picks {
				sold := soldBatches[k][pick.BatchNumber]
				if sold <= 0 {
					return apperr.Validation(fmt.Sprintf("batch %s was not sold on this sale line", pick.BatchNumber))
				}
				already := returned[k][pick.BatchNumber]
				if already+pick.Quantity > sold+serialBatchEpsilon {
					return apperr.Validation(fmt.Sprintf(
						"batch %s: %v of the %v unit(s) sold were already returned, %v more cannot be",
						pick.BatchNumber, already, sold, pick.Quantity,
					))
				}
				addReturnedBatch(returned, k, pick.BatchNumber, pick.Quantity)
				if in.restock() {
					gives[batchKey{productID: v.ProductID, batchNumber: pick.BatchNumber}] += pick.Quantity
				}
			}
		default:
			if err := refuseUntrackedPicks(v.ProductID, in.SerialNumbers, in.Batches); err != nil {
				return err
			}
		}
	}

	if len(serialOrder) > 0 {
		rows, err := lockSerialRows(ctx, repo, tenantID, companyID, serialOrder)
		if err != nil {
			return err
		}
		for _, sn := range serialOrder {
			row := rows[sn]
			if row == nil || serialStatus(row) != serialStatusSold || crud.Stringify(row["sale_id"]) != saleID {
				return apperr.Validation(fmt.Sprintf("serial number %s is not out on this sale (already returned?)", sn))
			}
			update := map[string]any{"status": serialStatusReturned, "updated_at": now}
			if restockSerial[sn] {
				update["status"] = serialStatusAvailable
				update["sale_id"] = nil
				if into := serialInto[sn]; into != "" {
					update["warehouse_id"] = into
				}
			}
			if _, err := repo.Update(ctx, "SerialNumber", crud.Stringify(row["id"]), update); err != nil {
				return logging.LogInfraErrorAndReturn(ctx, "sales.return.serial_update_failed", "sales.service", "return_serials", err)
			}
		}
	}
	return adjustBatchQuantities(ctx, repo, tenantID, companyID, gives, now)
}

func addReturnedBatch(returned map[string]map[string]float64, lineKey, batchNumber string, qty float64) {
	if batchNumber == "" || qty <= 0 {
		return
	}
	if returned[lineKey] == nil {
		returned[lineKey] = map[string]float64{}
	}
	returned[lineKey][batchNumber] += qty
}
