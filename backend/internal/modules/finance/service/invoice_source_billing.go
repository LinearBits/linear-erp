package service

import (
	"context"
	"strings"
	"sync"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/sourcebilling"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func invoiceBillingSource(row map[string]any) plugincaps.BillingSource {
	return plugincaps.BillingSource{
		Type:       plugincaps.BillingSourceInvoice,
		ID:         crud.Stringify(row["id"]),
		Number:     crud.Stringify(row["invoice_number"]),
		CustomerID: strings.TrimSpace(crud.Stringify(row["customer_id"])),
		Currency:   strings.TrimSpace(crud.Stringify(row["currency"])),
	}
}

// billInvoiceSources runs when an invoice is issued. A sales invoice issues
// the event tickets, claims the bookings and starts the membership periods its
// lines sell (a till sale's invoice does not: the sale did). A sales credit
// note gives back those of the invoice lines it credits.
func (s *DefaultService) billInvoiceSources(ctx context.Context, kind invoicekind.Kind, row map[string]any) error {
	if s.deps.Registry == nil {
		return nil
	}
	switch {
	case kind == invoicekind.Sales && !invoiceIsPOSSale(row):
		lines, err := sourcebilling.ItemLines(row["items"])
		if err != nil {
			return err
		}
		_, err = sourcebilling.Bill(ctx, s.deps.Registry, invoiceBillingSource(row), lines)
		return err
	case kind == invoicekind.SalesCredit:
		return s.eachCreditedSourceLine(ctx, row, true, func(src plugincaps.BillingSource, rev plugincaps.BillingReversal) error {
			return sourcebilling.Reverse(ctx, s.deps.Registry, src, rev)
		})
	}
	return nil
}

// unbillInvoiceSources runs when an issued invoice is voided: a sales
// invoice gives back what its lines billed; a voided credit note takes
// back what it gave (or refuses: a voided ticket can't be reinstated).
func (s *DefaultService) unbillInvoiceSources(ctx context.Context, kind invoicekind.Kind, old map[string]any) error {
	if s.deps.Registry == nil {
		return nil
	}
	switch {
	case kind == invoicekind.Sales && !invoiceIsPOSSale(old):
		return sourcebilling.Reverse(ctx, s.deps.Registry, invoiceBillingSource(old), plugincaps.BillingReversal{
			Reason: "invoice " + crud.Stringify(old["invoice_number"]) + " voided",
			Ref:    "void:invoice:" + crud.Stringify(old["id"]),
		})
	case kind == invoicekind.SalesCredit:
		return s.eachCreditedSourceLine(ctx, old, false, func(src plugincaps.BillingSource, rev plugincaps.BillingReversal) error {
			return sourcebilling.Undo(ctx, s.deps.Registry, src, rev)
		})
	}
	return nil
}

// eachCreditedSourceLine calls fn for each credit note line naming the
// invoice line it credits, with the invoice as the billing source. counts says
// whether the note counts from now on (it is issued) or no more (voided).
func (s *DefaultService) eachCreditedSourceLine(ctx context.Context, note map[string]any, counts bool, fn func(plugincaps.BillingSource, plugincaps.BillingReversal) error) error {
	invoiceID := strings.TrimSpace(crud.Stringify(note["credited_invoice_id"]))
	if invoiceID == "" {
		return nil
	}
	type creditedLine struct {
		item map[string]any
		net  float64
	}
	var credited []creditedLine
	lines, err := sourcebilling.ItemLines(note["items"])
	if err != nil {
		return err
	}
	for i, raw := range conv.ExtractItems(note["items"]) {
		if item, ok := raw.(map[string]any); ok && item["credited_invoice_line"] != nil && i < len(lines) {
			credited = append(credited, creditedLine{item, lines[i].UnitNet * lines[i].Quantity})
		}
	}
	if len(credited) == 0 {
		return nil
	}
	invoice, err := s.invoices.Repo().Get(ctx, "Invoice", invoiceID)
	if err != nil || invoice == nil || invoiceIsPOSSale(invoice) {
		return err
	}
	invoiceItems := conv.ExtractItems(invoice["items"])
	left := sync.OnceValues(func() ([]float64, error) { return s.uncreditedLines(ctx, invoice, note, counts) })
	src := invoiceBillingSource(invoice)
	ref := crud.Stringify(note["id"])
	reason := "credit note " + crud.Stringify(note["invoice_number"])
	for _, c := range credited {
		idx, ok := conv.AsFloat64(c.item["credited_invoice_line"])
		if !ok || idx < 0 || int(idx) >= len(invoiceItems) {
			continue
		}
		line := int(idx)
		rev := plugincaps.BillingReversal{Line: &line, Quantity: conv.ToFloat64(c.item["quantity"]), Net: c.net, Reason: reason, Ref: ref}
		if orig, ok := invoiceItems[line].(map[string]any); ok {
			rev.AppointmentID = strings.TrimSpace(crud.Stringify(orig[sourcebilling.FieldAppointment]))
			rev.MembershipPeriodID = strings.TrimSpace(crud.Stringify(orig[sourcebilling.FieldMembershipPeriod]))
		}
		if rev.Quantity <= 0 {
			continue
		}
		if rev.AppointmentID != "" {
			nets, err := left()
			if err != nil {
				return err
			}
			rev.Left = nets[line]
		}
		if err := fn(src, rev); err != nil {
			return err
		}
	}
	return nil
}

// uncreditedLines is what each line of the invoice charged, less what its
// issued credit notes took off it; note is one of them when counts is set.
func (s *DefaultService) uncreditedLines(ctx context.Context, invoice, note map[string]any, counts bool) ([]float64, error) {
	lines, err := sourcebilling.ItemLines(invoice["items"])
	if err != nil {
		return nil, err
	}
	left := make([]float64, len(lines))
	for i, l := range lines {
		left[i] = l.UnitNet * l.Quantity
	}
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(invoice["tenant_id"]), conv.AsString(invoice["company_id"]))
	if err != nil {
		return nil, err
	}
	notes, err := s.creditNotesOf(ctx, resolved, conv.AsString(invoice["id"]))
	if err != nil {
		return nil, err
	}
	taken := [][]any{}
	if counts {
		taken = append(taken, conv.ExtractItems(note["items"]))
	}
	for _, other := range notes {
		if conv.AsString(other["id"]) != conv.AsString(note["id"]) && creditCounts(conv.AsString(other["status"])) {
			taken = append(taken, conv.ExtractItems(other["items"]))
		}
	}
	for _, items := range taken {
		credits, err := sourcebilling.ItemLines(items)
		if err != nil {
			return nil, err
		}
		for i, c := range credits {
			row, _ := items[i].(map[string]any)
			if at, ok := conv.AsFloat64(row["credited_invoice_line"]); ok && at >= 0 && int(at) < len(left) {
				left[int(at)] -= c.UnitNet * c.Quantity
			}
		}
	}
	return left, nil
}
