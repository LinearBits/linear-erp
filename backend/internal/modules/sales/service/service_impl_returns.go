package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"

	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Approval tokens and tracing may change on retry; an unset restock flag means true.
func processReturnRequestHash(req ProcessReturnRequest) (string, error) {
	req.ApprovalToken = ""
	req.WindowOverrideToken = ""
	req.CashRefundApprovalToken = ""
	req.CorrelationID = ""
	// When the terminal queued it is not part of what the return is: a
	// replay with or without it is the same return.
	req.QueuedAt = nil
	req.Items = append([]ProcessReturnItem(nil), req.Items...)
	for i := range req.Items {
		if req.Items[i].Restock == nil {
			restock := true
			req.Items[i].Restock = &restock
		}
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("fingerprint return request: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

const idempotencyRecordKeyConstraint = "idx_idempotency_records_tenant_company_key"

// findIdempotencyRecord looks up a key within one tenant and company.
func (s *DefaultService) findIdempotencyRecord(
	ctx context.Context,
	tenantID, companyID, key string,
) (map[string]any, error) {
	if key == "" {
		return nil, nil
	}
	if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(companyID) == "" {
		return nil, apperr.Forbidden("idempotency lookup requires tenant and company scope")
	}
	filters := map[string]any{
		"tenant_id":  tenantID,
		"company_id": companyID,
		"key":        key,
	}
	res := pagination.Resolve(1, 1)
	rows, _, err := s.Repo().List(ctx, "IdempotencyRecord", filters, res.Size, res.Offset)
	if err != nil {
		return nil, fmt.Errorf("look up idempotency record: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

// saleReturnBookkeeping derives the sale's return fields from its returns. Returned quantities are spread over the sale lines of the same
// product (and variant, when the return line names one), capped per line.
func saleReturnBookkeeping(saleRow map[string]any, returns []map[string]any) (map[string]any, error) {
	rawItems := conv.ExtractItems(saleRow["items"])
	if rawItems == nil {
		return nil, fmt.Errorf("sale has invalid items")
	}
	lines := make([]map[string]any, 0, len(rawItems))
	for i, raw := range rawItems {
		m, ok := raw.(map[string]any)
		if !ok || m == nil {
			return nil, fmt.Errorf("sale item %d is invalid", i+1)
		}
		if qty, valid := conv.AsFloat64(m["quantity"]); !valid || qty < 0 {
			return nil, fmt.Errorf("sale item %d has invalid quantity", i+1)
		}
		line := make(map[string]any, len(m)+1)
		for k, v := range m {
			line[k] = v
		}
		line["returned_quantity"] = 0.0
		delete(line, "returned_serial_numbers")
		delete(line, "returned_batches")
		lines = append(lines, line)
	}

	refunded := 0.0
	for i, ret := range returns {
		amount, valid := conv.AsFloat64(ret["total"])
		if !valid || amount < 0 {
			return nil, fmt.Errorf("return %d has invalid total", i+1)
		}
		refunded += amount
		retItems := conv.ExtractItems(ret["items"])
		if retItems == nil {
			return nil, fmt.Errorf("return %d has invalid items", i+1)
		}
		for j, rawItem := range retItems {
			item, ok := rawItem.(map[string]any)
			if !ok || item == nil {
				return nil, fmt.Errorf("return %d item %d is invalid", i+1, j+1)
			}
			productID := crud.Stringify(item["product_id"])
			variantID := crud.Stringify(item["variant_id"])
			qty, valid := conv.AsFloat64(item["quantity_returned"])
			if !valid || qty < 0 {
				return nil, fmt.Errorf("return %d item %d has invalid quantity", i+1, j+1)
			}
			takes, recorded, err := plugincaps.DecodeReturnSaleLines(item)
			if err != nil {
				return nil, fmt.Errorf("return %d item %d: %w", i+1, j+1, err)
			}
			if recorded {
				// The return names the lines it took the units from.
				for _, t := range takes {
					if t.Index < 0 || t.Index >= len(lines) || crud.Stringify(lines[t.Index]["product_id"]) != productID {
						return nil, fmt.Errorf("return %d item %d names a line the sale does not have", i+1, j+1)
					}
					line := lines[t.Index]
					line["returned_quantity"] = math.Min(conv.ToFloat64(line["quantity"]), conv.ToFloat64(line["returned_quantity"])+t.Quantity)
				}
				continue
			}
			for _, line := range lines {
				if qty <= 0 {
					break
				}
				if crud.Stringify(line["product_id"]) != productID {
					continue
				}
				if variantID != "" && crud.Stringify(line["variant_id"]) != variantID {
					continue
				}
				already := conv.ToFloat64(line["returned_quantity"])
				room := conv.ToFloat64(line["quantity"]) - already
				if room <= 0 {
					continue
				}
				take := math.Min(room, qty)
				line["returned_quantity"] = already + take
				qty -= take
			}
		}
	}

	recordReturnedUnits(lines, returns)

	var sold, returned float64
	for _, line := range lines {
		sold += conv.ToFloat64(line["quantity"])
		returned += conv.ToFloat64(line["returned_quantity"])
	}
	items := make([]any, len(lines))
	for i, line := range lines {
		items[i] = line
	}
	// sales has no refund_amount/refund_date columns: they live in raw_payload,
	// merged into the locked row's payload (payment details stay intact).
	raw := map[string]any{}
	for k, v := range asObject(saleRow["raw_payload"]) {
		raw[k] = v
	}
	raw["refund_amount"] = money.Round(refunded, money.Decimals(conv.AsString(saleRow["currency"])))
	update := map[string]any{"items": items, "raw_payload": raw}
	switch {
	case returned <= 0 && refunded <= 0:
		update["status"] = "completed"
		update["return_status"] = nil
		raw["refund_date"] = nil
	case sold > 0 && returned >= sold-1e-9:
		update["status"] = "refunded"
		update["return_status"] = "fully_returned"
		raw["refund_date"] = time.Now().UTC().Format(time.RFC3339)
	default:
		update["status"] = "partially_refunded"
		update["return_status"] = "partially_returned"
		raw["refund_date"] = time.Now().UTC().Format(time.RFC3339)
	}
	return update, nil
}

// bookkeepingRefund is the refunded total saleReturnBookkeeping recorded.
func bookkeepingRefund(update map[string]any) float64 {
	raw, _ := update["raw_payload"].(map[string]any)
	return conv.ToFloat64(raw["refund_amount"])
}
