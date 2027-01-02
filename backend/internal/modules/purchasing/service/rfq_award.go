package service

import (
	"context"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// AwardRFQRequest awards an RFQ to one of its quotations.
type AwardRFQRequest struct {
	RFQID       string `json:"rfq_id"`
	QuotationID string `json:"quotation_id"`
}

// AwardRFQResult names the purchase order the award raised.
type AwardRFQResult struct {
	RFQID           string `json:"rfq_id"`
	PurchaseOrderID string `json:"purchase_order_id"`
	OrderNumber     string `json:"order_number"`
}

// AwardRFQ awards an RFQ to one quotation in one transaction: the RFQ and the
// quotation are marked awarded, the other quotations rejected, and a draft
// purchase order is raised to the supplier with the RFQ quantities at the
// quoted prices.
func (s *DomainService) AwardRFQ(ctx context.Context, req AwardRFQRequest) (*AwardRFQResult, error) {
	if err := s.authz.CheckPermission(ctx, "purchaseorder", plugincaps.ActionCreate); err != nil {
		return nil, err
	}
	rfqID, quotationID := strings.TrimSpace(req.RFQID), strings.TrimSpace(req.QuotationID)
	if rfqID == "" || quotationID == "" {
		return nil, apperr.Validation("rfq_id and quotation_id are required")
	}
	port := s.deps.CRUD
	var out AwardRFQResult
	err := s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		locked, _, err := port.ListForUpdate(txCtx, types.EntityRFQ, map[string]any{"id": rfqID}, 1, 0)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return apperr.NotFound("rfq", rfqID)
		}
		rfq := locked[0]
		if status := conv.AsString(rfq["status"]); status != rfqDraft && status != rfqSent {
			return apperr.Conflict("the RFQ is already " + status)
		}
		quotation, err := port.Get(txCtx, types.EntityVendorQuotation, quotationID)
		if err != nil {
			return err
		}
		if quotation == nil || conv.AsString(quotation["rfq_id"]) != rfqID {
			return apperr.NotFound("vendor_quotation", quotationID)
		}
		if conv.AsString(quotation["status"]) != quotationReceived {
			return apperr.Conflict("the quotation is " + conv.AsString(quotation["status"]))
		}
		want, err := decodeLines[rfqLine](rfq["items"], "items")
		if err != nil {
			return err
		}
		quoted, err := validateAndOrderQuotation(txCtx, port, rfq, quotation)
		if err != nil {
			return err
		}

		supplierID := strings.TrimSpace(conv.AsString(quotation["supplier_id"]))
		if supplierID == "" {
			return apperr.Validation("the quotation has no supplier")
		}
		if err := requireInvitedRFQSupplier(rfq, supplierID); err != nil {
			return err
		}
		lines := make([]map[string]any, 0, len(want))
		for i, item := range want {
			line := map[string]any{
				"product_id":  item.ProductID,
				"description": strings.TrimSpace(item.Description),
				"quantity":    item.Quantity,
				"unit_price":  quoted[i].UnitPrice,
			}
			if item.VariantID != "" {
				line["product_variant_id"] = item.VariantID
			}
			lines = append(lines, line)
		}
		// The quotes were priced in the RFQ's currency (the company's when it
		// names none): the order is too, not the supplier's.
		currency, err := rfqCurrency(txCtx, port, conv.AsString(rfq["company_id"]), rfq["currency"])
		if err != nil {
			return err
		}
		po, err := s.orders.Create(txCtx, map[string]any{
			"supplier_id": supplierID,
			"currency":    currency,
			"status":      "draft",
			"issued_at":   companyday.TodayString(txCtx, port, conv.AsString(rfq["company_id"]), s.deps.Now(txCtx)),
			"notes":       "From RFQ " + conv.AsString(rfq["rfq_number"]) + ": " + conv.AsString(rfq["title"]),
			"items":       lines,
		})
		if err != nil {
			return err
		}
		poID := conv.AsString(po["id"])

		before := maps.Clone(rfq)
		payload := map[string]any{}
		if stored, ok := rfq["raw_payload"].(map[string]any); ok {
			maps.Copy(payload, stored)
		}
		payload["awarded_purchase_order"] = map[string]any{
			"purchase_order_id": poID,
			"order_number":      conv.AsString(po["order_number"]),
		}
		awarded, err := port.Update(txCtx, types.EntityRFQ, rfqID, map[string]any{
			"status":               rfqAwarded,
			"awarded_quotation_id": quotationID,
			"awarded_supplier_id":  supplierID,
			"raw_payload":          payload,
		})
		if err != nil {
			return err
		}
		if err := setRFQQuotationStatuses(txCtx, port, rfqID, quotationID); err != nil {
			return err
		}
		// The award is written past the RFQ service: publish its status move
		// (rfq.awarded, the record change) naming the order it raised.
		after := maps.Clone(awarded)
		if after == nil {
			after = map[string]any{"status": rfqAwarded}
		}
		after["quotation_id"], after["supplier_id"], after["purchase_order_id"] = quotationID, supplierID, poID
		if err := crud.PublishStatusChange(txCtx, types.EntityRFQ, rfqID, before, after); err != nil {
			return err
		}
		out = AwardRFQResult{RFQID: rfqID, PurchaseOrderID: poID, OrderNumber: conv.AsString(po["order_number"])}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func validateAndOrderQuotation(ctx context.Context, port plugincaps.CRUDPort, rfq, quotation map[string]any) ([]quotationLine, error) {
	if conv.AsString(quotation["currency"]) != conv.AsString(rfq["currency"]) {
		return nil, apperr.Validation("the quotation currency no longer matches the RFQ")
	}
	decimals, err := documentDecimals(ctx, port, rfq, "")
	if err != nil {
		return nil, err
	}
	priced := map[string]any{"items": quotation["items"]}
	if err := priceQuotation(rfq, priced, decimals); err != nil {
		return nil, err
	}
	storedTotal, valid := conv.AsFloat64(quotation["total_amount"])
	if !valid || money.Round(storedTotal, decimals) != priced["total_amount"] {
		return nil, apperr.Validation("the quotation total no longer matches the RFQ")
	}
	return decodeLines[quotationLine](priced["items"], "items")
}

// setRFQQuotationStatuses marks the awarded quotation awarded and the rest
// rejected, publishing each move (the quotations are written past their
// service).
func setRFQQuotationStatuses(ctx context.Context, port plugincaps.CRUDPort, rfqID, awardedID string) error {
	const pageSize int32 = rfqMaxSuppliers * 4
	var quotes []map[string]any
	for offset := int32(0); ; offset += pageSize {
		page, _, err := port.List(ctx, types.EntityVendorQuotation, map[string]any{"rfq_id": rfqID, "__skip_total": true}, pageSize, offset)
		if err != nil {
			return err
		}
		quotes = append(quotes, page...)
		if len(page) < int(pageSize) {
			break
		}
	}
	for _, quote := range quotes {
		quoteID := conv.AsString(quote["id"])
		status := quotationRejected
		if quoteID == awardedID {
			status = quotationAwarded
		}
		before := maps.Clone(quote)
		updated, err := port.Update(ctx, types.EntityVendorQuotation, quoteID, map[string]any{"status": status})
		if err != nil {
			return err
		}
		if updated == nil {
			updated = map[string]any{"status": status}
		}
		if err := crud.PublishStatusChange(ctx, types.EntityVendorQuotation, quoteID, before, updated); err != nil {
			return err
		}
	}
	return nil
}

// awardedRFQOfOrder is the RFQ whose award raised this order, "" when none did.
func awardedRFQOfOrder(ctx context.Context, port plugincaps.CRUDPort, po map[string]any) (string, error) {
	poID, supplierID := conv.AsString(po["id"]), conv.AsString(po["supplier_id"])
	if poID == "" || supplierID == "" {
		return "", nil
	}
	return findAwardedRFQOfOrder(ctx, port, poID, supplierID)
}

func findAwardedRFQOfOrder(ctx context.Context, port plugincaps.CRUDPort, poID, supplierID string) (string, error) {
	if poID == "" {
		return "", nil
	}
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		filter := map[string]any{"status": rfqAwarded, "__skip_total": true}
		if supplierID != "" {
			filter["awarded_supplier_id"] = supplierID
		}
		page, _, err := port.List(ctx, types.EntityRFQ, filter, pageSize, offset)
		if err != nil {
			return "", err
		}
		for _, rfq := range page {
			if awardedOrderID(rfq) == poID {
				return conv.AsString(rfq["id"]), nil
			}
		}
		if len(page) < int(pageSize) {
			return "", nil
		}
	}
}

// reopenRFQOfOrder puts the RFQ whose award raised this order back to sent,
// with its quotations received again, when the order is deleted or
// cancelled: the need is still open and another quote can be awarded.
func reopenRFQOfOrder(ctx context.Context, port plugincaps.CRUDPort, po map[string]any) error {
	poID := conv.AsString(po["id"])
	rfqID, err := findAwardedRFQOfOrder(ctx, port, poID, "")
	if err != nil || rfqID == "" {
		return err
	}
	locked, _, err := port.ListForUpdate(ctx, types.EntityRFQ, map[string]any{"id": rfqID}, 1, 0)
	if err != nil || len(locked) == 0 {
		return err
	}
	rfq := locked[0]
	if conv.AsString(rfq["status"]) != rfqAwarded || awardedOrderID(rfq) != poID {
		return nil
	}
	before := maps.Clone(rfq)
	payload := rawPayload(rfq)
	delete(payload, "awarded_purchase_order")
	payload["reopened_from_purchase_order"] = map[string]any{
		"purchase_order_id": poID,
		"order_number":      conv.AsString(po["order_number"]),
	}
	reopened, err := port.Update(ctx, types.EntityRFQ, rfqID, map[string]any{
		"status":               rfqSent,
		"awarded_quotation_id": nil,
		"awarded_supplier_id":  nil,
		"raw_payload":          payload,
	})
	if err != nil {
		return err
	}
	if err := setRFQQuotationsReceived(ctx, port, rfqID); err != nil {
		return err
	}
	after := maps.Clone(reopened)
	if after == nil {
		after = map[string]any{"status": rfqSent}
	}
	return crud.PublishStatusChange(ctx, types.EntityRFQ, rfqID, before, after)
}

// awardedOrderID is the purchase order an RFQ's award raised.
func awardedOrderID(rfq map[string]any) string {
	awarded, _ := rawPayload(rfq)["awarded_purchase_order"].(map[string]any)
	return conv.AsString(awarded["purchase_order_id"])
}

// rawPayload is a copy of a row's raw_payload object, however it was read.
func rawPayload(row map[string]any) map[string]any {
	payload, _ := conv.JSONObject(row["raw_payload"])
	out := make(map[string]any, len(payload))
	maps.Copy(out, payload)
	return out
}

// setRFQQuotationsReceived returns an RFQ's awarded and rejected quotations
// to received, publishing each move.
func setRFQQuotationsReceived(ctx context.Context, port plugincaps.CRUDPort, rfqID string) error {
	const pageSize int32 = rfqMaxSuppliers * 4
	var quotes []map[string]any
	for offset := int32(0); ; offset += pageSize {
		page, _, err := port.List(ctx, types.EntityVendorQuotation, map[string]any{"rfq_id": rfqID, "__skip_total": true}, pageSize, offset)
		if err != nil {
			return err
		}
		quotes = append(quotes, page...)
		if len(page) < int(pageSize) {
			break
		}
	}
	for _, quote := range quotes {
		status := conv.AsString(quote["status"])
		if status != quotationAwarded && status != quotationRejected {
			continue
		}
		quoteID := conv.AsString(quote["id"])
		before := maps.Clone(quote)
		updated, err := port.Update(ctx, types.EntityVendorQuotation, quoteID, map[string]any{"status": quotationReceived})
		if err != nil {
			return err
		}
		if updated == nil {
			updated = map[string]any{"status": quotationReceived}
		}
		if err := crud.PublishStatusChange(ctx, types.EntityVendorQuotation, quoteID, before, updated); err != nil {
			return err
		}
	}
	return nil
}
