package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salesperson"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A return request (RMA) is settled here through the documents that already
// give a customer something back: a till sale through its return, a sales
// invoice through a credit note, and with it a refund of that credit or a new
// sales order for the same goods. This file moves no money or stock of its own.

var _ plugincaps.ReturnSettlementPort = (*DefaultService)(nil)

// draftAdvice ends finance's refusal of a credit note that a supervisor has to
// issue. A note issued as part of something else has no draft to save.
const draftAdvice = ". Ask a supervisor to issue it, or save it as a draft for one to issue"

// managerHasTo says in its place what is to be done instead. It names a manager:
// the role of a supervisor settles no return request and refunds no booking.
func managerHasTo(do string, err error) error {
	var refusal *apperr.AppError
	if !errors.As(err, &refusal) {
		return err
	}
	why, _, found := strings.Cut(refusal.Message, draftAdvice)
	if !found {
		return err
	}
	said := *refusal
	said.Message = why + ". Ask a manager to " + do
	return &said
}

func (s *DefaultService) mayDo(ctx context.Context, resource, action string) error {
	return pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(ctx, resource, action)
}

// ReturnDocument is the sale or invoice goods come back from, with what is
// left to return of each line. Whoever may not see the document is not told of
// it.
func (s *DefaultService) ReturnDocument(ctx context.Context, source plugincaps.ReturnSource) (*plugincaps.ReturnDocument, error) {
	switch {
	case source.SaleID != "" && source.InvoiceID != "":
		return nil, apperr.Validation("name the sale or the invoice, not both")
	case source.SaleID != "":
		return s.saleReturnDocument(ctx, source.SaleID)
	case source.InvoiceID != "":
		return s.invoiceReturnDocument(ctx, source.InvoiceID)
	}
	return nil, apperr.Validation("name the sale or the invoice the goods were bought on")
}

func (s *DefaultService) visibleSale(ctx context.Context, id string) (map[string]any, error) {
	if err := s.mayDo(ctx, "sale", plugincaps.ActionView); err != nil {
		return nil, err
	}
	sale, err := s.Repo().Get(ctx, "Sale", id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if sale == nil || !inScope(tenant.FromContext(ctx), sale) || (s.auth != nil && !s.auth.PassesDataScope(ctx, "Sale", sale)) {
		return nil, apperr.NotFound("Sale", id)
	}
	return sale, nil
}

func (s *DefaultService) saleReturnDocument(ctx context.Context, id string) (*plugincaps.ReturnDocument, error) {
	sale, err := s.visibleSale(ctx, id)
	if err != nil {
		return nil, err
	}
	number := firstNonBlankString(crud.Stringify(sale["invoice_number"]), "This sale")
	switch status := strings.ToLower(strings.TrimSpace(crud.Stringify(sale["status"]))); status {
	case "completed", "partially_refunded", "refunded":
	default:
		return nil, apperr.Validation(number + " is " + status + ", so nothing can be returned from it")
	}
	returns, err := listAllRows(ctx, s.Repo(), "Return", scopedFilters(tenant.FromContext(ctx), map[string]any{
		"sale_id": id, "__skip_total": true, "__fields": []string{"id", "status", "items", "voided_at", "voided"},
	}))
	if err != nil {
		return nil, err
	}
	doc := &plugincaps.ReturnDocument{
		ReturnSource: plugincaps.ReturnSource{SaleID: id}, Number: crud.Stringify(sale["invoice_number"]),
		CustomerID: crud.Stringify(sale["customer_id"]), CustomerName: crud.Stringify(sale["customer_name"]),
		Currency: saleCurrency(sale), Outcomes: []string{plugincaps.ReturnOutcomeRefund},
	}
	if doc.CustomerID != "" {
		doc.Outcomes = append(doc.Outcomes, plugincaps.ReturnOutcomeStoreCredit)
	}
	back := map[int]float64{}
	backSerials, backBatches := map[string]bool{}, map[string]float64{}
	for _, ret := range returns {
		if !strings.EqualFold(strings.TrimSpace(crud.Stringify(ret["status"])), plugincaps.ReturnStatusCompleted) ||
			ret["voided_at"] != nil || conv.ToBool(ret["voided"]) {
			continue
		}
		for _, raw := range conv.ExtractItems(ret["items"]) {
			item, _ := raw.(map[string]any)
			takes, _, err := plugincaps.DecodeReturnSaleLines(item)
			if err != nil {
				return nil, apperr.Validation(err.Error())
			}
			for _, take := range takes {
				back[take.Index] += take.Quantity
			}
			picks := linePicksOf(item)
			for _, sn := range picks.serials {
				backSerials[sn] = true
			}
			for _, b := range picks.batches {
				backBatches[creditLineKey(item)+"|"+b.BatchNumber] += b.Quantity
			}
		}
	}
	for i, raw := range conv.ExtractItems(sale["items"]) {
		item, _ := raw.(map[string]any)
		sold := math.Max(0, conv.ToFloat64(item["quantity"]))
		line := plugincaps.ReturnSourceLine{
			Line: i, ProductID: strings.TrimSpace(crud.Stringify(item["product_id"])),
			VariantID: strings.TrimSpace(crud.Stringify(conv.FirstNonNil(item["variant_id"], item["product_variant_id"]))),
			Name:      firstNonBlankString(crud.Stringify(item["product_name"]), crud.Stringify(item["name"]), fmt.Sprintf("line %d", i+1)),
			SKU:       crud.Stringify(item["sku"]), Sold: sold, UnitPrice: conv.ToFloat64(conv.FirstNonNil(item["unit_price"], item["price"])),
			Returnable: money.Round(math.Max(0, sold-back[i]), money.MaxDecimals),
		}
		for _, bundle := range recordedBundles([]any{item}) {
			for _, part := range bundle.Components {
				line.Parts = append(line.Parts, plugincaps.ProductPart{ProductID: part.ProductID, VariantID: part.VariantID, Quantity: part.Quantity})
			}
		}
		picks := linePicksOf(item)
		for _, sn := range picks.serials {
			if !backSerials[sn] {
				line.SerialNumbers = append(line.SerialNumbers, sn)
			}
		}
		for _, b := range picks.batches {
			key := creditLineKey(item) + "|" + b.BatchNumber
			took := math.Min(backBatches[key], b.Quantity)
			backBatches[key] -= took
			if left := money.Round(b.Quantity-took, money.MaxDecimals); left > 0 {
				line.Batches = append(line.Batches, plugincaps.StockBatch{BatchNumber: b.BatchNumber, Quantity: left})
			}
		}
		doc.Lines = append(doc.Lines, line)
	}
	return doc, nil
}

func (s *DefaultService) invoiceReturnDocument(ctx context.Context, id string) (*plugincaps.ReturnDocument, error) {
	plan, err := s.prepareInvoiceCredit(ctx, id, nil, false)
	if err != nil {
		return nil, err
	}
	invoice := plan.invoice
	doc := &plugincaps.ReturnDocument{
		ReturnSource: plugincaps.ReturnSource{InvoiceID: id}, Number: crud.Stringify(invoice["invoice_number"]),
		CustomerID: crud.Stringify(invoice["customer_id"]), CustomerName: crud.Stringify(invoice["customer_name"]),
		Currency: plan.currency, Outcomes: []string{plugincaps.ReturnOutcomeCreditNote, plugincaps.ReturnOutcomeRefund},
	}
	if s.replacementRefusal(ctx, plan) == "" {
		doc.Outcomes = append(doc.Outcomes, plugincaps.ReturnOutcomeReplacement)
	}
	for i, l := range plan.lines {
		returnable := 0.0
		if l.leftNet() > 0 {
			returnable = math.Min(l.creditableQty(), l.quantity-l.restockedQty)
		}
		line := plugincaps.ReturnSourceLine{
			Line: i, ProductID: strings.TrimSpace(crud.Stringify(l.item["product_id"])),
			VariantID: strings.TrimSpace(crud.Stringify(conv.FirstNonNil(l.item["variant_id"], l.item["product_variant_id"]))),
			Name:      l.name, SKU: crud.Stringify(l.item["sku"]), Sold: l.quantity, UnitPrice: l.unitPrice,
			Returnable: money.Round(math.Max(0, returnable), money.MaxDecimals), SerialNumbers: l.shipped.serials,
		}
		for _, b := range l.shipped.batches {
			line.Batches = append(line.Batches, plugincaps.StockBatch{BatchNumber: b.BatchNumber, Quantity: b.Quantity})
		}
		doc.Lines = append(doc.Lines, line)
	}
	return doc, nil
}

// replacementRefusal is why the invoice's goods cannot be ordered again, empty
// when they can: a sales order is in the company's own currency.
func (s *DefaultService) replacementRefusal(ctx context.Context, plan *invoiceCreditPlan) string {
	if strings.TrimSpace(crud.Stringify(plan.invoice["customer_id"])) == "" {
		return "a replacement order needs a customer, and this invoice has none"
	}
	scope := tenant.FromContext(ctx)
	pricing, err := s.companySalePricing(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return "the company's currency could not be read; try again"
	}
	if base := strings.TrimSpace(pricing.Currency); plan.currency != "" && base != "" && !strings.EqualFold(plan.currency, base) {
		return fmt.Sprintf("the invoice is in %s, and a sales order is in the company's currency %s: credit it, and order the goods by hand", plan.currency, base)
	}
	return ""
}

// CreditNoteInForce reports whether a credit note still stands: a voided or
// cancelled one gives nothing back.
func (s *DefaultService) CreditNoteInForce(ctx context.Context, creditNoteID string) (bool, error) {
	rows, _, err := s.Repo().List(ctx, "Invoice", scopedFilters(tenant.FromContext(ctx), map[string]any{
		"id": creditNoteID, "__skip_total": true, "__fields": []string{"id", "status"},
	}), 1, 0)
	if err != nil {
		return false, err
	}
	return len(rows) > 0 && creditNoteCounts(crud.Stringify(rows[0]["status"])), nil
}

// SettleReturn gives the customer back what the returned goods are worth, in
// the caller's transaction.
func (s *DefaultService) SettleReturn(ctx context.Context, req plugincaps.ReturnSettlement) (*plugincaps.ReturnSettled, error) {
	if req.RestockingFeePercent < 0 || req.RestockingFeePercent >= 100 || math.IsNaN(req.RestockingFeePercent) {
		return nil, apperr.Validation("the restocking fee must be from 0 to less than 100 percent")
	}
	if len(req.Lines) == 0 {
		return nil, apperr.Validation("nothing came back to settle")
	}
	if strings.TrimSpace(req.RequestID) == "" {
		return nil, apperr.Validation("the return request is required")
	}
	switch {
	case req.Source.SaleID != "":
		return s.settleSaleReturn(ctx, req)
	case req.Source.InvoiceID != "":
		return s.settleInvoiceReturn(ctx, req)
	}
	return nil, apperr.Validation("name the sale or the invoice the goods were bought on")
}

func (s *DefaultService) settleSaleReturn(ctx context.Context, req plugincaps.ReturnSettlement) (*plugincaps.ReturnSettled, error) {
	if _, err := s.visibleSale(ctx, req.Source.SaleID); err != nil {
		return nil, err
	}
	method := req.RefundMethod
	switch req.Outcome {
	case plugincaps.ReturnOutcomeRefund:
		if strings.EqualFold(strings.TrimSpace(method), tenderMethodStoreCredit) {
			return nil, apperr.Validation("choose store credit as the outcome to keep the money as store credit")
		}
	case plugincaps.ReturnOutcomeStoreCredit:
		method = tenderMethodStoreCredit
	case plugincaps.ReturnOutcomeReplacement:
		return nil, apperr.Validation("a till sale's goods are exchanged at the till; give a refund or store credit here")
	default:
		return nil, apperr.Validation("a till sale ends in a refund or store credit; a credit note is for an invoice")
	}
	call := ProcessReturnRequest{
		SaleID: req.Source.SaleID, IdempotencyKey: "rma:" + req.RequestID, RefundMethod: method,
		Reason: req.Reason, Notes: "Return request " + req.RequestNumber,
		RegisterID: req.RegisterID, SessionID: req.SessionID, RestockingFeePercent: req.RestockingFeePercent,
		RestockingFeeGiven: req.RestockingFeeGiven,
		ApprovalToken:      req.ApprovalToken, WindowOverrideToken: req.WindowOverrideToken,
		CashRefundApprovalToken: req.CashRefundApprovalToken,
		CardRefundConfirmed:     req.CardRefundConfirmed, CardRefundReference: req.CardRefundReference,
		AskedAt: req.RequestedAt,
	}
	doc, err := s.saleReturnDocument(ctx, req.Source.SaleID)
	if err != nil {
		return nil, err
	}
	for _, l := range req.Lines {
		if l.Line < 0 || l.Line >= len(doc.Lines) {
			return nil, apperr.Validation(fmt.Sprintf("line %d is not on the sale", l.Line+1))
		}
		sold, line, stays := doc.Lines[l.Line], l.Line, false
		item := ProcessReturnItem{
			ProductID: sold.ProductID, VariantID: sold.VariantID, ProductName: sold.Name, Quantity: l.Quantity,
			Reason: req.Reason, Condition: l.Condition, SaleLineIndex: &line, IntoStock: l.IntoStock,
			SerialNumbers: l.SerialNumbers, Batches: salePicks(l.Batches),
		}
		if !l.IntoStock {
			item.Restock = &stays
		}
		call.Items = append(call.Items, item)
	}
	res, err := s.ProcessReturn(ctx, call)
	if err != nil {
		return nil, err
	}
	return &plugincaps.ReturnSettled{
		DocumentType: "return", DocumentID: res.ReturnID, ReturnID: res.ReturnID, ReturnNumber: res.ReturnNumber,
		Currency: doc.Currency, Credited: res.NetRefund, RestockingFee: res.RestockingFee,
		RestockingFeePercent: res.RestockingFeePercent,
	}, nil
}

func (s *DefaultService) settleInvoiceReturn(ctx context.Context, req plugincaps.ReturnSettlement) (*plugincaps.ReturnSettled, error) {
	switch req.Outcome {
	case plugincaps.ReturnOutcomeCreditNote:
	case plugincaps.ReturnOutcomeRefund:
		if err := s.mayDo(ctx, "payment", plugincaps.ActionCreate); err != nil {
			return nil, err
		}
	case plugincaps.ReturnOutcomeReplacement:
		if err := s.mayDo(ctx, "salesorder", plugincaps.ActionCreate); err != nil {
			return nil, err
		}
	case plugincaps.ReturnOutcomeStoreCredit:
		return nil, apperr.Validation("store credit is for a till sale; a credit note leaves an invoice's credit on the customer's account")
	default:
		return nil, apperr.Validation("choose how the return ends: a credit note, a refund or a replacement")
	}
	var out *plugincaps.ReturnSettled
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		plan, err := s.prepareInvoiceCredit(txCtx, req.Source.InvoiceID, nil, true)
		if err != nil {
			return err
		}
		lines := creditLinesOfReturn(req.Lines, plan.lines)
		if plan, err = s.prepareInvoiceCredit(txCtx, req.Source.InvoiceID, lines, true); err != nil {
			return err
		}
		number := firstNonBlankString(crud.Stringify(plan.invoice["invoice_number"]), "the invoice")
		if req.Outcome == plugincaps.ReturnOutcomeReplacement {
			if refusal := s.replacementRefusal(txCtx, plan); refusal != "" {
				return apperr.Validation(refusal)
			}
		}
		d := plan.decimals
		var fees int64
		for i, p := range plan.selected {
			fee := money.ToMinor(money.Round(money.FromMinor(p.amount, d)*req.RestockingFeePercent/100, d), d)
			amount := money.FromMinor(p.amount-fee, d)
			fees += fee
			lines[i].Amount = &amount
		}
		note, err := s.IssueCreditNote(txCtx, IssueCreditNoteRequest{
			InvoiceID: req.Source.InvoiceID, Reason: "Return request " + req.RequestNumber + ": " + req.Reason, Lines: lines,
		})
		if err != nil {
			return managerHasTo("settle this return request", err)
		}
		txCtx = audit.OnlyCommitted(txCtx)
		out = &plugincaps.ReturnSettled{
			DocumentType: "credit_note", DocumentID: note.CreditNoteID,
			CreditNoteID: note.CreditNoteID, CreditNoteNumber: note.CreditNoteNumber,
			Currency: note.Currency, Credited: note.Total, RestockingFee: money.FromMinor(fees, d),
			RestockingFeePercent: req.RestockingFeePercent,
		}
		switch req.Outcome {
		case plugincaps.ReturnOutcomeRefund:
			return s.refundReturnCredit(txCtx, req, plan.invoice, note, number, out)
		case plugincaps.ReturnOutcomeReplacement:
			return s.orderReplacement(txCtx, req, plan, note, out)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// refundReturnCredit pays back what the credit note left on the customer's
// account: what they had paid. A part of it taken off an unpaid balance is
// theirs already.
func (s *DefaultService) refundReturnCredit(ctx context.Context, req plugincaps.ReturnSettlement, invoice map[string]any, note *IssueCreditNoteResult, number string, out *plugincaps.ReturnSettled) error {
	if note.OnAccount <= 0 {
		return apperr.Validation("the customer still owes more than these goods are worth, so there is nothing to pay back on " + number + "; choose a credit note, which takes them off what is owed")
	}
	refund, err := pluginkit.CustomerRefundFromRegistry(s.deps.Registry).RefundCustomerCredit(ctx, plugincaps.CustomerRefundRequest{
		CustomerID: crud.Stringify(invoice["customer_id"]), CreditNoteID: note.CreditNoteID,
		Amount: note.OnAccount, Currency: note.Currency, PaymentAccountID: req.PaymentAccountID,
		Reference: req.Reference, Notes: "Return request " + req.RequestNumber, IdempotencyKey: "rma:" + note.CreditNoteID,
	})
	if err != nil {
		return err
	}
	out.RefundPaymentID, out.RefundPaymentNumber, out.RefundPending = refund.PaymentID, refund.PaymentNumber, refund.Pending
	return nil
}

// orderReplacement orders the returned goods again at what the customer paid
// for them. The credit note pays for it: its credit waits on their account for
// the order's invoice.
func (s *DefaultService) orderReplacement(ctx context.Context, req plugincaps.ReturnSettlement, plan *invoiceCreditPlan, note *IssueCreditNoteResult, out *plugincaps.ReturnSettled) error {
	credited := creditNotePayload(plan.invoice, plan.lines, plan.selected, plan.discount, plan.decimals, "")
	var items []map[string]any
	for _, item := range credited["items"].([]map[string]any) {
		if strings.TrimSpace(crud.Stringify(item["product_id"])) == "" {
			continue
		}
		if variant := item["variant_id"]; variant != nil {
			item["product_variant_id"] = variant
		}
		for _, field := range []string{"variant_id", "credited_invoice_line", "restock", "warehouse_id", "serial_numbers", "batches", "sku", "description"} {
			delete(item, field)
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return apperr.Validation("none of what came back is a product that can be ordered again")
	}
	data := map[string]any{
		"customer_id": plan.invoice["customer_id"], "customer_name": plan.invoice["customer_name"], "items": items,
		"order_date": s.deps.Now(ctx),
		"notes":      strings.TrimSpace("Replaces the goods of return request " + req.RequestNumber + ". Credit note " + note.CreditNoteNumber + " is on the customer's account."),
	}
	if discount := credited["discount"]; discount != nil {
		data["discount_amount"] = discount
	}
	// The credit note takes the salesperson's commission back, so the goods sold
	// again are theirs too, unless they are no employee any more.
	scope, seller := tenant.FromContext(ctx), crud.Stringify(plan.invoice[salesperson.Field])
	if _, err := salesperson.Check(ctx, s.Repo(), scope.TenantID, scope.CompanyID, seller); err == nil {
		data[salesperson.Field] = plan.invoice[salesperson.Field]
	} else if apperr.ToCode(err) != apperr.CodeValidation {
		return err
	}
	order, err := s.salesOrders.Create(ctx, data)
	if err != nil {
		return err
	}
	out.ReplacementOrderID, out.ReplacementOrderNumber = crud.Stringify(order["id"]), crud.Stringify(order["order_number"])
	return nil
}

// creditLinesOfReturn joins the parts of each invoice line that came back:
// a credit note credits a line once.
func creditLinesOfReturn(parts []plugincaps.ReturnSettlementLine, invoice []creditLine) []CreditNoteLineInput {
	var out []CreditNoteLineInput
	at := map[int]int{}
	for _, part := range parts {
		i, seen := at[part.Line]
		if !seen {
			i = len(out)
			at[part.Line] = i
			stocked := part.Line >= 0 && part.Line < len(invoice) && invoice[part.Line].isProduct
			out = append(out, CreditNoteLineInput{Line: part.Line, Restock: stocked})
		}
		out[i].Quantity = money.Round(out[i].Quantity+part.Quantity, money.MaxDecimals)
		out[i].Restock = out[i].Restock && part.IntoStock
		out[i].SerialNumbers = append(out[i].SerialNumbers, part.SerialNumbers...)
		for _, b := range salePicks(part.Batches) {
			out[i].Batches = addBatchPick(out[i].Batches, b)
		}
	}
	return out
}

func salePicks(batches []plugincaps.StockBatch) []types.SaleBatchPick {
	var out []types.SaleBatchPick
	for _, b := range batches {
		out = append(out, types.SaleBatchPick{BatchNumber: b.BatchNumber, Quantity: b.Quantity})
	}
	return out
}

func addBatchPick(picks []types.SaleBatchPick, b types.SaleBatchPick) []types.SaleBatchPick {
	for i := range picks {
		if picks[i].BatchNumber == b.BatchNumber {
			picks[i].Quantity = money.Round(picks[i].Quantity+b.Quantity, money.MaxDecimals)
			return picks
		}
	}
	return append(picks, b)
}
