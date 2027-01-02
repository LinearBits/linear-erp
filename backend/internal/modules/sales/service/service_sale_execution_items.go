package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func (s *DefaultService) processSaleItems(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) error {
	resolvedWarehouse, err := s.resolveSaleWarehouseID(ctx, p)
	if err != nil {
		return err
	}

	ProductByID := p.ProductByID
	if ProductByID == nil {
		// This should not happen if reconcileSaleTotals ran
		return apperr.Internal("product cache missing in processSaleItems", nil)
	}
	if strings.TrimSpace(p.CompanyID) == "" {
		return apperr.Forbidden("sale stock updates require company scope")
	}

	if err := s.allocateSaleSerialsAndBatches(ctx, repo, p, resolvedWarehouse); err != nil {
		return err
	}

	// Merge lines that hit the same (product, variant, warehouse) before
	// mutating stock. Inventory dedupes movements on that key plus the sale
	// reference, so a second line for the same SKU (e.g. one discounted and one
	// full-price line) was skipped as "already applied" and never deducted.
	type saleStockLine struct {
		productID, variantID, warehouseID string
		qty                               float64
		serials                           []string
		batches                           []plugincaps.StockBatch
	}
	var lines []*saleStockLine
	lineByKey := make(map[string]*saleStockLine)

	processedCount := 0
	saleLineIdx := 0
	for _, item := range p.Items {
		if item.Quantity <= 0 {
			continue
		}
		if item.IsCustom {
			if saleLineIdx >= len(p.SaleItems) {
				return apperr.Internal(
					"sale line Items out of sync with stock processing — reconcileSaleTotals must run first",
					nil,
				)
			}
			saleLineIdx++
			processedCount++
			continue
		}
		if item.ProductID == "" {
			continue
		}
		row, ok := ProductByID[item.ProductID]
		if !ok || row == nil {
			return logging.LogDomainErrorAndReturn(
				ctx,
				"sales.stock.product_not_found",
				"sales.service",
				"process_items",
				apperr.NotFound("Product", item.ProductID),
			)
		}
		if saleLineIdx >= len(p.SaleItems) {
			return apperr.Internal(
				"sale line Items out of sync with stock processing — reconcileSaleTotals must run first",
				nil,
			)
		}
		saleLineIdx++

		wid := resolvedWarehouse
		if item.WarehouseID != "" {
			wid = item.WarehouseID
		}
		if wid == "" {
			return apperr.Validation(
				fmt.Sprintf(
					"missing warehouse for sale item %s: configure a warehouse on the register or line item",
					item.ProductID,
				),
			)
		}
		processedCount++

		for _, part := range saleLineParts(item) {
			key := saleStockLineKey(part.ProductID, part.VariantID) + "|" + wid
			if line, ok := lineByKey[key]; ok {
				line.qty += part.Quantity
				line.serials = append(line.serials, part.SerialNumbers...)
				line.batches = append(line.batches, stockBatches(part.Batches)...)
				continue
			}
			line := &saleStockLine{
				productID: part.ProductID, variantID: part.VariantID, warehouseID: wid, qty: part.Quantity,
				serials: slices.Clone(part.SerialNumbers), batches: stockBatches(part.Batches),
			}
			lineByKey[key] = line
			lines = append(lines, line)
		}
	}

	if processedCount == 0 {
		return apperr.Validation("sale must include at least one valid item with product_id and quantity > 0")
	}
	if len(lines) == 0 {
		return nil
	}
	// Inventory locks the levels, applies the negative-stock policy (untracked
	// products hold no stock), consumes the cart's holds and records the
	// movements, all in this transaction.
	items := make([]plugincaps.StockItem, 0, len(lines))
	for _, line := range lines {
		items = append(items, plugincaps.StockItem{
			ProductID:       line.productID,
			VariantID:       line.variantID,
			WarehouseID:     line.warehouseID,
			Delta:           -line.qty,
			MovementType:    "sale",
			ReferenceID:     p.SaleID,
			ReferenceNumber: p.InvoiceNumber,
			ReservationRef:  plugincaps.POSHoldReference(p.SessionID, p.CartTabID),
			SerialNumbers:   line.serials,
			Batches:         line.batches,
		})
	}
	update := plugincaps.StockUpdateRequest{TenantID: p.TenantID, CompanyID: p.CompanyID, Items: items}
	if p.QueuedAt != nil {
		update.HappenedAt = *p.QueuedAt
	}
	if _, err := s.inventoryWrite.AtomicStockUpdate(ctx, update); err != nil {
		// An oversell rejection (InsufficientStock) keeps its client status.
		if st := apperr.HTTPStatus(err); st >= 400 && st < 500 {
			return logging.LogDomainErrorAndReturn(ctx, "sales.stock.decrement_rejected", "sales.service", "process_items", err)
		}
		return logging.LogInfraErrorAndReturn(ctx, "sales.stock.decrement_failed", "sales.service", "process_items", err)
	}
	return nil
}

// createSalePayment records one payment ledger row per tender. Split tenders
// must be materialized so reconciliation can trust backend ledgers.
func (s *DefaultService) createSalePayment(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) error {
	// Server-resolved tenders: net of change, including gift card, loyalty
	// and tip. A sale with nothing to pay records no payment.
	for _, tender := range p.Tenders {
		method := strings.TrimSpace(strings.ToLower(tender.Method))
		if method == "" {
			method = p.PaymentMethod
		}
		if method == "" || method == tenderMethodSplit {
			return apperr.Validation("sale payment requires a concrete tender method")
		}
		if !tender.Amount.IsPositive() {
			continue
		}
		payment := types.Payment{
			BaseModel: types.BaseModel{
				ID:        uuid.New().String(),
				TenantID:  p.TenantID,
				CompanyID: p.CompanyID,
				CreatedAt: p.Now,
				UpdatedAt: p.Now,
			},
			PaymentType:     "sale_payment",
			ReferenceType:   "sale",
			ReferenceID:     p.SaleID,
			ReferenceNumber: p.InvoiceNumber,
			PaymentMethod:   method,
			Currency:        p.Currency,
			Direction:       paymentflow.In,
			Status:          "completed",
			Amount:          tender.Amount.InexactFloat64(),
			CustomerID:      p.CustomerID,
		}
		if err := s.insertPayment(ctx, repo, payment); err != nil {
			return logging.LogInfraErrorAndReturn(
				ctx,
				"sales.payment.create_failed",
				"sales.service",
				"create_payment",
				err,
			)
		}
	}
	return nil
}

type saleTenderEffectDetails struct {
	Splits []struct {
		Method string  `json:"method"`
		Amount float64 `json:"amount"`
	} `json:"split_payments"`
	GiftCards []struct {
		CardID string  `json:"card_id"`
		Amount float64 `json:"amount"`
	} `json:"gift_card_redemptions"`
	TenderReferences []struct {
		Method string `json:"method"`
	} `json:"tender_references"`
	Loyalty struct {
		PointsRedeemed float64 `json:"points_redeemed"`
		// Discount is the client's own figure for the points' value (the
		// request's loyalty_discount).
		Discount float64 `json:"discount"`
	} `json:"loyalty"`
}

// insertPayment writes a Payment row the sales flows record (checkout
// tenders, settlements, store credit deposits) through the CRUD port, inside
// the caller's transaction.
func (s *DefaultService) insertPayment(ctx context.Context, repo plugincaps.CRUDPort, payment types.Payment) error {
	row := map[string]any{
		"id":             payment.ID,
		"tenant_id":      payment.TenantID,
		"company_id":     payment.CompanyID,
		"payment_type":   payment.PaymentType,
		"reference_type": payment.ReferenceType,
		"reference_id":   payment.ReferenceID,
		"payment_method": payment.PaymentMethod,
		"direction":      payment.Direction,
		"status":         payment.Status,
		"amount":         payment.Amount,
		"created_at":     payment.CreatedAt,
		"updated_at":     payment.UpdatedAt,
	}
	if payment.PaidAt != nil && !payment.PaidAt.IsZero() {
		row["paid_at"] = *payment.PaidAt
	} else if payment.Status == "completed" {
		row["paid_at"] = payment.CreatedAt
	}
	// Optional columns stay NULL when empty; customer_id is a foreign key
	// (a walk-in sale has no customer).
	for key, value := range map[string]string{
		"payment_number":   payment.PaymentNumber,
		"reference_number": payment.ReferenceNumber,
		"currency":         payment.Currency,
		"customer_id":      payment.CustomerID,
	} {
		if value != "" {
			row[key] = value
		}
	}
	if payment.ExchangeRate > 0 {
		row["exchange_rate"] = payment.ExchangeRate
	}
	if session := strings.TrimSpace(payment.SessionID); session != "" {
		row["raw_payload"] = map[string]any{"register_id": strings.TrimSpace(payment.RegisterID), "session_id": session}
	}
	return s.createPaymentRow(ctx, repo, row)
}

// paymentEvents are the payments that are a deal of their own with a customer:
// a workflow on a payment received or sent starts on them. The tenders of a
// sale, and what a void or a return gives back, belong to their document.
var paymentEvents = map[string]events.Type{
	"customer_settlement":         events.PaymentReceived,
	"store_credit_deposit":        events.PaymentReceived,
	paymentTypeVisitDeposit:       events.PaymentReceived,
	paymentTypeVisitDepositReturn: events.PaymentSent,
}

// createPaymentRow writes a payment, numbered from the company's payment
// series (PAY-000042) when it carries no number of its own, and announces it.
func (s *DefaultService) createPaymentRow(ctx context.Context, repo plugincaps.CRUDPort, row map[string]any) error {
	if strings.TrimSpace(crud.Stringify(row["payment_number"])) == "" {
		n, err := nextDocumentNumber(ctx, s.deps.DB, crud.Stringify(row["tenant_id"]), crud.Stringify(row["company_id"]), docnumber.PaymentSeries)
		if err != nil {
			return err
		}
		row["payment_number"] = docnumber.Format(docnumber.PaymentPrefix, n)
	}
	event, ownDeal := paymentEvents[crud.Stringify(row["payment_type"])]
	if !ownDeal {
		_, err := createRecord(ctx, repo, "Payment", row)
		return err
	}
	stored, err := repo.Create(ctx, "Payment", row)
	if err != nil {
		return err
	}
	if stored == nil {
		stored = row
	}
	return events.PublishDomainEvent(ctx, nil, s.outbox, event,
		crud.Stringify(row["tenant_id"]), crud.Stringify(row["company_id"]), crud.Stringify(row["id"]), "Payment",
		events.MarkRecordChange(maps.Clone(stored), events.RecordCreated, "", crud.Stringify(row["status"])))
}
