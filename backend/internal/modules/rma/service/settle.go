package service

import (
	"context"
	"math"
	"strings"
	"time"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type settleRmaRequest struct {
	ID string `json:"id"`
	// Outcome: refund, store_credit, credit_note or replacement.
	Outcome string `json:"outcome"`
	// RestockingFeePercent is kept from what is given back; left out, it is
	// what the return policy decided. Less than a rule of the company's own
	// keeps needs a supervisor or a manager.
	RestockingFeePercent *float64 `json:"restocking_fee_percent,omitempty"`
	// A till sale's refund: original_payment (default), cash or card, and the
	// open register session paying cash.
	RefundMethod            string `json:"refund_method,omitempty"`
	RegisterID              string `json:"register_id,omitempty"`
	SessionID               string `json:"session_id,omitempty"`
	CardRefundConfirmed     bool   `json:"card_refund_confirmed,omitempty"`
	CardRefundReference     string `json:"card_refund_reference,omitempty"`
	ApprovalToken           string `json:"approval_token,omitempty"`
	WindowOverrideToken     string `json:"window_override_token,omitempty"`
	CashRefundApprovalToken string `json:"cash_refund_approval_token,omitempty"`
	// An invoice's refund: the cash or bank account it is paid from.
	PaymentAccountID string `json:"payment_account_id,omitempty"`
	Reference        string `json:"reference,omitempty"`
}

type settleRmaResponse struct {
	Request map[string]any `json:"request"`
	// AlreadySettled is true for a repeat of a settlement that went through.
	AlreadySettled bool `json:"already_settled,omitempty"`
	RefundPending  bool `json:"refund_pending,omitempty"`
	// Adjustments are what took goods out of stock again.
	Adjustments []plugincaps.ReturnedGoodsAdjustment `json:"adjustments,omitempty"`
}

// Settle ends a request with what arrived: the goods go in stock and the
// customer gets their money, credit or replacement through the till return or
// the credit note of what they bought; what cannot be sold leaves stock again,
// scrapped or back to the supplier; and the request closes with links to all
// of it. All or nothing of it happens.
func (s *Service) Settle(ctx context.Context, req settleRmaRequest) (*settleRmaResponse, error) {
	outcome := strings.ToLower(strings.TrimSpace(req.Outcome))
	switch outcome {
	case plugincaps.ReturnOutcomeRefund, plugincaps.ReturnOutcomeStoreCredit, plugincaps.ReturnOutcomeCreditNote, plugincaps.ReturnOutcomeReplacement:
	default:
		return nil, apperr.Validation("choose how the return ends: a refund, store credit, a credit note or a replacement")
	}
	var out *settleRmaResponse
	err := s.withLockedRequest(ctx, req.ID, func(ctx context.Context, request map[string]any, items []map[string]any) error {
		status := requestStatus(request)
		if status == rmatypes.StatusClosed && conv.AsString(request["resolution"]) == outcome {
			out = &settleRmaResponse{Request: request, AlreadySettled: true}
			return nil
		}
		if status != rmatypes.StatusReceived {
			return apperr.Conflict("record what arrived before settling; this RMA request is " + status)
		}
		source := requestSource(request)
		if source.SaleID == "" && source.InvoiceID == "" {
			return apperr.Validation("link the sale or invoice the goods were bought on before settling")
		}
		port, err := s.salesPort(ctx)
		if err != nil {
			return err
		}
		stocked, err := s.keepsStock(ctx)
		if err != nil {
			return err
		}
		doc, err := port.ReturnDocument(ctx, source)
		if err != nil {
			return err
		}
		plan, err := planSettlement(items, doc, stocked)
		if err != nil {
			return err
		}
		policyCtx, decisions := logicinvoke.WithDecisions(ctx)
		terms, ruled, err := s.askOwnRmaRule(policyCtx, request, items)
		if err != nil {
			return err
		}
		fee, _ := policyTerms(request)
		if ruled {
			fee = terms.restockingFeePct
		}
		if req.RestockingFeePercent != nil {
			fee = *req.RestockingFeePercent
		}
		if ruled {
			if err := s.refuseBetterTerms(ctx, terms, doc, outcome, fee); err != nil {
				return err
			}
		}
		number := conv.AsString(request["request_number"])
		settled, err := port.SettleReturn(ctx, plugincaps.ReturnSettlement{
			Source: source, RequestID: conv.AsString(request["id"]), RequestNumber: number, RequestedAt: askedAt(request),
			Reason: conv.AsString(request["reason"]), Outcome: outcome, RestockingFeePercent: fee, RestockingFeeGiven: req.RestockingFeePercent != nil,
			Lines:        plan.lines,
			RefundMethod: req.RefundMethod, RegisterID: req.RegisterID, SessionID: req.SessionID,
			CardRefundConfirmed: req.CardRefundConfirmed, CardRefundReference: req.CardRefundReference,
			ApprovalToken: req.ApprovalToken, WindowOverrideToken: req.WindowOverrideToken, CashRefundApprovalToken: req.CashRefundApprovalToken,
			PaymentAccountID: req.PaymentAccountID, Reference: req.Reference,
		})
		if err != nil {
			return err
		}
		out = &settleRmaResponse{RefundPending: settled.RefundPending}
		ctx = audit.OnlyCommitted(ctx)
		if req.CardRefundConfirmed {
			// The customer has the money back, so no rule can stop what follows.
			ctx = rulehooks.Settled(ctx)
		}
		if stocked && len(plan.leaving) > 0 {
			out.Adjustments, err = s.returned.TakeOutReturnedGoods(ctx, plugincaps.ReturnedGoodsRequest{
				DocumentType: settled.DocumentType, DocumentID: settled.DocumentID,
				Reason: strings.TrimSpace("Return request " + number), Lines: plan.leaving,
			})
			if err != nil {
				return err
			}
			if err := s.linkAdjustments(ctx, items, plan, out.Adjustments); err != nil {
				return err
			}
		}
		patch := map[string]any{
			"status": rmatypes.StatusClosed, "resolution": outcome,
			"restocking_fee_percent": settled.RestockingFeePercent, "restocking_fee": settled.RestockingFee, "credited_total": settled.Credited,
			"currency":  nilIfBlank(settled.Currency),
			"return_id": nilIfBlank(settled.ReturnID), "return_number": nilIfBlank(settled.ReturnNumber),
			"credit_note_id": nilIfBlank(settled.CreditNoteID), "credit_note_number": nilIfBlank(settled.CreditNoteNumber),
			"refund_payment_id": nilIfBlank(settled.RefundPaymentID), "refund_payment_number": nilIfBlank(settled.RefundPaymentNumber),
			"replacement_order_id": nilIfBlank(settled.ReplacementOrderID), "replacement_order_number": nilIfBlank(settled.ReplacementOrderNumber),
			"closed_at": s.deps.Now(ctx), "closed_by_id": nilIfBlank(tenant.FromContext(ctx).UserID),
		}
		if raw, ok := logicinvoke.PayloadWithDecisions(request["raw_payload"], decisions.List()); ok {
			patch["raw_payload"] = raw
		}
		out.Request, err = s.writeRequest(ctx, request, patch, "settle")
		return err
	})
	return out, err
}

// askedAt is when the customer asked: the return window is measured to it, so
// goods that travel for a week are not late.
func askedAt(request map[string]any) *time.Time {
	for _, field := range []string{"submitted_at", "created_at"} {
		if at := conv.ToTime(request[field]); !at.IsZero() {
			return &at
		}
	}
	return nil
}

// settlementPlan is what arrived as the sales and inventory apps take it.
// leavingFrom says which part of which line each leaving entry is.
type settlementPlan struct {
	lines       []plugincaps.ReturnSettlementLine
	leaving     []plugincaps.ReturnedGoodsLine
	leavingFrom [][2]int
}

// planSettlement turns what arrived into the lines of the return. With stock
// kept, all of it goes in stock and what cannot be sold leaves again; without,
// only what can be sold is marked as back.
func planSettlement(items []map[string]any, doc *plugincaps.ReturnDocument, stocked bool) (settlementPlan, error) {
	var plan settlementPlan
	for i, item := range items {
		parts, err := partsOf(item)
		if err != nil {
			return plan, err
		}
		if len(parts) == 0 {
			continue
		}
		line, known := conv.AsFloat64(item["source_line"])
		variant := strings.TrimSpace(conv.AsString(item["product_variant_id"]))
		if item["source_line"] == nil || !known || math.IsNaN(line) || math.Mod(line, 1) != 0 ||
			int(line) < 0 || int(line) >= len(doc.Lines) ||
			doc.Lines[int(line)].ProductID != strings.TrimSpace(conv.AsString(item["product_id"])) ||
			(variant != "" && variant != doc.Lines[int(line)].VariantID) {
			return plan, apperr.Validation(itemName(item) + " is not matched to a line of " + doc.Number + "; link the sale or invoice again")
		}
		sold := doc.Lines[int(line)]
		for n, p := range parts {
			to := ""
			switch p.Disposition {
			case "scrap":
				to = plugincaps.ReturnedGoodsScrapped
			case "return_to_vendor":
				to = plugincaps.ReturnedGoodsToSupplier
			}
			plan.lines = append(plan.lines, plugincaps.ReturnSettlementLine{
				Line: int(line), Quantity: p.Quantity, Condition: p.Condition, IntoStock: stocked || to == "",
				SerialNumbers: p.SerialNumbers, Batches: p.Batches,
			})
			if to != "" {
				plan.leaving = append(plan.leaving, plugincaps.ReturnedGoodsLine{
					ProductID: sold.ProductID, VariantID: sold.VariantID, Quantity: p.Quantity, To: to,
					SerialNumbers: p.SerialNumbers, Batches: p.Batches, Parts: sold.Parts,
				})
				plan.leavingFrom = append(plan.leavingFrom, [2]int{i, n})
			}
		}
	}
	if len(plan.lines) == 0 {
		return plan, apperr.Validation("nothing arrived yet; record what arrived, or close the request with a reason")
	}
	return plan, nil
}

// linkAdjustments writes on each received part what took it out of stock.
func (s *Service) linkAdjustments(ctx context.Context, items []map[string]any, plan settlementPlan, adjustments []plugincaps.ReturnedGoodsAdjustment) error {
	changed := map[int][]receivedPart{}
	for _, a := range adjustments {
		item, part := plan.leavingFrom[a.Line][0], plan.leavingFrom[a.Line][1]
		if changed[item] == nil {
			parts, err := partsOf(items[item])
			if err != nil {
				return err
			}
			changed[item] = parts
		}
		p := &changed[item][part]
		p.Adjustments = append(p.Adjustments, partAdjustment{ID: a.ID, Number: a.Number})
	}
	return s.writeParts(ctx, items, changed)
}

func (s *Service) writeParts(ctx context.Context, items []map[string]any, changed map[int][]receivedPart) error {
	for at, item := range items {
		if parts, ok := changed[at]; ok {
			if err := s.writeItem(ctx, item, map[string]any{"received": parts}); err != nil {
				return err
			}
		}
	}
	return nil
}

type endRmaRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// Close ends an approved request with nothing given back: the goods never
// came, or went back to the customer.
func (s *Service) Close(ctx context.Context, req endRmaRequest) (map[string]any, error) {
	reason, err := givenReason(req.Reason, "give the reason the RMA request is closed")
	if err != nil {
		return nil, err
	}
	var out map[string]any
	err = s.withLockedRequest(ctx, req.ID, func(ctx context.Context, request map[string]any, _ []map[string]any) error {
		if status := requestStatus(request); status != rmatypes.StatusApproved && status != rmatypes.StatusReceived {
			return apperr.Conflict("only an approved RMA request can be closed; this one is " + status)
		}
		var err error
		out, err = s.writeRequest(ctx, request, map[string]any{
			"status": rmatypes.StatusClosed, "resolution": rmatypes.ResolutionNone, "close_reason": reason,
			"closed_at": s.deps.Now(ctx), "closed_by_id": nilIfBlank(tenant.FromContext(ctx).UserID),
		}, "close")
		return err
	})
	return out, err
}

// Reopen takes up a closed request again: one closed with nothing given back,
// or one whose credit note was voided since. What it had ended in is kept in
// its history.
func (s *Service) Reopen(ctx context.Context, req endRmaRequest) (map[string]any, error) {
	reason, err := givenReason(req.Reason, "give the reason the RMA request is reopened")
	if err != nil {
		return nil, err
	}
	var out map[string]any
	err = s.withLockedRequest(ctx, req.ID, func(ctx context.Context, request map[string]any, items []map[string]any) error {
		if status := requestStatus(request); status != rmatypes.StatusClosed {
			return apperr.Conflict("only a closed RMA request can be reopened; this one is " + status)
		}
		if err := s.refuseStandingResult(ctx, request); err != nil {
			return err
		}
		patch := map[string]any{"status": rmatypes.StatusApproved}
		cleared := map[int][]receivedPart{}
		for i, item := range items {
			parts, err := partsOf(item)
			if err != nil {
				return err
			}
			if len(parts) == 0 {
				continue
			}
			patch["status"] = rmatypes.StatusReceived
			for n := range parts {
				if parts[n].Adjustments != nil {
					parts[n].Adjustments = nil
					cleared[i] = parts
				}
			}
		}
		if err := s.writeParts(ctx, items, cleared); err != nil {
			return err
		}
		ended := map[string]any{"reopened_at": s.deps.Now(ctx), "reopened_by_id": tenant.FromContext(ctx).UserID, "reopen_reason": reason}
		for _, field := range rmatypes.ResultFields {
			if request[field] != nil {
				ended[field] = request[field]
			}
			patch[field] = nil
		}
		payload, _ := conv.JSONObject(request["raw_payload"])
		if payload == nil {
			payload = map[string]any{}
		}
		payload["ended_before"] = append(conv.ExtractItems(payload["ended_before"]), ended)
		patch["raw_payload"] = payload
		var err error
		out, err = s.writeRequest(ctx, request, patch, "reopen")
		return err
	})
	return out, err
}

// refuseStandingResult keeps a request closed while what it ended in stands.
func (s *Service) refuseStandingResult(ctx context.Context, request map[string]any) error {
	if number := conv.AsString(request["return_number"]); conv.AsString(request["return_id"]) != "" {
		return apperr.Conflict("return " + number + " gave the money back and is final, so this RMA request stays closed")
	}
	if note := conv.AsString(request["credit_note_id"]); note != "" {
		port, err := s.salesPort(ctx)
		if err != nil {
			return err
		}
		standing, err := port.CreditNoteInForce(ctx, note)
		if err != nil {
			return err
		}
		if standing {
			return apperr.Conflict("void credit note " + conv.AsString(request["credit_note_number"]) + " first, then reopen this RMA request")
		}
	}
	if id := conv.AsString(request["replacement_order_id"]); id != "" {
		order, err := s.deps.CRUD.Get(ctx, "SalesOrder", id)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		if order != nil && conv.AsString(order["status"]) != "cancelled" {
			return apperr.Conflict("cancel replacement order " + conv.AsString(request["replacement_order_number"]) + " first, then reopen this RMA request")
		}
	}
	return nil
}
