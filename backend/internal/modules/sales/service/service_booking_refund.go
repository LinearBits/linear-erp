package service

import (
	"context"
	"math"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/sourcebilling"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var _ plugincaps.BookingRefundsPort = (*DefaultService)(nil)

// BilledBooking finds the line of an invoice or a till sale that billed a
// booking, and what is left of it to give back.
func (s *DefaultService) BilledBooking(ctx context.Context, src plugincaps.BillingSource, appointmentID string, lock bool) (*plugincaps.BilledBooking, error) {
	entity, number := "Invoice", "invoice_number"
	if src.Type == plugincaps.BillingSourceSale {
		entity, number = "Sale", "sale_number"
	}
	doc, err := s.billingDocument(ctx, entity, src.ID, lock)
	if err != nil || doc == nil {
		return nil, err
	}
	currency := strings.TrimSpace(crud.Stringify(doc["currency"]))
	if currency == "" {
		if currency, err = plugincaps.CompanyCurrency(ctx, s.Repo(), tenant.FromContext(ctx).CompanyID); err != nil {
			return nil, err
		}
	}
	line := appointmentLine(conv.ExtractItems(doc["items"]), appointmentID)
	if line < 0 {
		return nil, nil
	}
	out := &plugincaps.BilledBooking{Number: crud.Stringify(doc[number]), Currency: currency, Line: line}
	d := money.Decimals(currency)
	if entity == "Sale" {
		item, _ := conv.ExtractItems(doc["items"])[line].(map[string]any)
		out.Net = money.Round(conv.ToFloat64(conv.FirstNonNil(item["line_total"], item["subtotal"], item["unit_price"])), d)
		if out.Given, out.Left, err = s.returnedOfSaleLine(ctx, src.ID, line, out.Net); err != nil {
			return nil, err
		}
		out.Given = money.Round(out.Given, d)
		return out, nil
	}
	notes, err := listAllRows(ctx, s.Repo(), "Invoice", scopedFilters(tenant.FromContext(ctx), map[string]any{
		"credited_invoice_id": src.ID, "invoice_type": invoicekind.TypeCreditNote,
		"__fields": []string{"id", "status", "items"},
	}))
	if err != nil {
		return nil, err
	}
	credited := creditLinesOf(doc["items"], issuedCreditNotes(notes), d)[line]
	out.Net, out.Left = money.FromMinor(credited.net, d), money.FromMinor(credited.leftNet(), d)
	out.Given = money.FromMinor(credited.net-credited.leftNet(), d)
	return out, nil
}

func (s *DefaultService) billingDocument(ctx context.Context, entity, id string, lock bool) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	if lock {
		if _, _, err := s.Repo().ListForUpdate(ctx, entity, scopedFilters(scope, map[string]any{"id": id}), 1, 0); err != nil {
			return nil, err
		}
	}
	doc, err := s.Repo().Get(ctx, entity, id)
	if apperr.IsNotFound(err) || (err == nil && !inScope(scope, doc)) {
		return nil, nil
	}
	return doc, err
}

func appointmentLine(items []any, appointmentID string) int {
	for i, raw := range items {
		if item, ok := raw.(map[string]any); ok && strings.TrimSpace(crud.Stringify(item[sourcebilling.FieldAppointment])) == appointmentID {
			return i
		}
	}
	return -1
}

// returnedOfSaleLine is what a return gave back of the line, less the fee it
// kept, and what is left to return: all of the line, or nothing once a return
// took it back, as a booking is one unit.
func (s *DefaultService) returnedOfSaleLine(ctx context.Context, saleID string, line int, net float64) (given, left float64, err error) {
	returns, err := listAllRows(ctx, s.Repo(), "Return", scopedFilters(tenant.FromContext(ctx), map[string]any{
		"sale_id": saleID, "__fields": []string{"id", "status", "items", "voided_at", "voided"},
	}))
	if err != nil {
		return 0, 0, err
	}
	for _, ret := range returns {
		if !strings.EqualFold(strings.TrimSpace(crud.Stringify(ret["status"])), plugincaps.ReturnStatusCompleted) || ret["voided_at"] != nil || conv.ToBool(ret["voided"]) {
			continue
		}
		for _, raw := range conv.ExtractItems(ret["items"]) {
			item, _ := raw.(map[string]any)
			takes, _, err := plugincaps.DecodeReturnSaleLines(item)
			if err != nil {
				return 0, 0, err
			}
			for _, take := range takes {
				if take.Index != line {
					continue
				}
				if goods := conv.ToFloat64(item["line_refund"]); goods > 0 {
					return net * conv.ToFloat64(item["subtotal"]) / goods, 0, nil
				}
				return net, 0, nil
			}
		}
	}
	return 0, net, nil
}

// RefundBooking gives back part of what a booking was billed: a credit note
// on its invoice line, or a return of its till line that keeps the rest as the
// restocking fee.
func (s *DefaultService) RefundBooking(ctx context.Context, req plugincaps.BookingRefund) (*plugincaps.BookingRefunded, error) {
	billed, err := s.BilledBooking(ctx, req.Source, req.AppointmentID, true)
	if err != nil {
		return nil, err
	}
	if billed == nil {
		return nil, apperr.Validation("the document that billed this booking was not found")
	}
	d := money.Decimals(billed.Currency)
	give := money.Round(math.Min(req.GiveBack, billed.Left), d)
	if give <= 0 {
		return nil, apperr.Validation("nothing is left to give back on " + billed.Number)
	}
	if req.Source.Type == plugincaps.BillingSourceInvoice {
		note, err := s.IssueCreditNote(ctx, IssueCreditNoteRequest{
			InvoiceID: req.Source.ID, Reason: req.Reason,
			Lines: []CreditNoteLineInput{{Line: billed.Line, Quantity: 1, Amount: &give}},
		})
		if err != nil {
			return nil, managerHasTo("refund this booking", err)
		}
		return &plugincaps.BookingRefunded{ID: note.CreditNoteID, Number: note.CreditNoteNumber, Currency: note.Currency, Total: note.Total}, nil
	}
	sale, err := s.billingDocument(ctx, "Sale", req.Source.ID, false)
	if err != nil {
		return nil, err
	}
	item, _ := conv.ExtractItems(sale["items"])[billed.Line].(map[string]any)
	restock := false
	returned, err := s.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: req.Source.ID, IdempotencyKey: "booking-refund:" + uuid.NewString(), Reason: "other", Notes: req.Reason,
		RegisterID: req.RegisterID, SessionID: req.SessionID,
		RestockingFeePercent: 100 * (1 - give/billed.Net),
		Items: []ProcessReturnItem{{
			ProductID: crud.Stringify(item["product_id"]), VariantID: crud.Stringify(item["variant_id"]),
			ProductName: crud.Stringify(item["product_name"]), Quantity: 1, Reason: "other", ReasonNotes: req.Reason,
			Restock: &restock, SaleLineIndex: &billed.Line,
		}},
	})
	if err != nil {
		return nil, err
	}
	// The store's own return rule may keep more. What was agreed with the
	// customer is not quietly less than the screen said.
	goods := conv.ToFloat64(returned.Return["subtotal"])
	if kept := goods * (1 - give/billed.Net); returned.RestockingFee-kept > money.FromMinor(1, d)+0.00005 {
		return nil, apperr.Validation("Your return rule keeps more of a till sale than your cancellation terms do. Return this booking at the till instead.")
	}
	return &plugincaps.BookingRefunded{ID: returned.ReturnID, Number: returned.ReturnNumber, Currency: billed.Currency, Total: returned.NetRefund}, nil
}
