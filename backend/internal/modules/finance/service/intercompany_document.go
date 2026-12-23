package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func sisterPaper(row map[string]any, day string) *types.SisterPaper {
	return &types.SisterPaper{
		ID: crud.Stringify(row["id"]), Number: crud.Stringify(row["invoice_number"]), Type: crud.Stringify(row["invoice_type"]),
		Status: invoiceStatusOf(row), Date: day, Currency: normalizeCurrencyCode(crud.Stringify(row["currency"])), Total: conv.ToFloat64(row["total"]),
	}
}

func (s *DefaultService) sisterPaperAt(d companyDesk, row map[string]any) *types.SisterPaper {
	paper := sisterPaper(row, s.invoiceDay(d.ctx, d.id, row))
	if paper.Currency == "" {
		paper.Currency = d.currency
	}
	return paper
}

func deadDocument(status string) bool { return status == "cancelled" || status == "voided" }

func sellsProducts(row map[string]any) bool {
	for _, item := range conv.ExtractItems(row["items"]) {
		if line, ok := item.(map[string]any); ok && strings.TrimSpace(crud.Stringify(line["product_id"])) != "" {
			return true
		}
	}
	return false
}

// invoiceAt is an invoice or bill of the desk's company, or a not found error.
func (s *DefaultService) invoiceAt(d companyDesk, id string) (map[string]any, error) {
	if id = strings.TrimSpace(id); id == "" {
		return nil, apperr.Validation("invoice_id is required")
	}
	row, err := hookRow(s.Repo().Get(d.ctx, "Invoice", id))
	if err != nil {
		return nil, fmt.Errorf("load invoice: %w", err)
	}
	if row == nil || row["deleted_at"] != nil || !rowInScope(row, d.tenantID, d.id) {
		return nil, apperr.NotFound("Invoice", id)
	}
	return row, nil
}

// sisterOf is the other company an invoice of the desk's company is with, or
// "" when its customer or supplier is none.
func (s *DefaultService) sisterOf(d companyDesk, invoice map[string]any) (string, error) {
	links, err := s.financeRepo.SisterLinks(d.ctx, d.tenantID, d.id)
	if err != nil {
		return "", err
	}
	purchase := invoicekind.Classify(crud.Stringify(invoice["invoice_type"])).IsPurchase()
	customer, supplier := crud.Stringify(invoice["customer_id"]), crud.Stringify(invoice["supplier_id"])
	for _, link := range links {
		if (!purchase && customer != "" && link.CustomerID == customer) || (purchase && supplier != "" && link.SupplierID == supplier) {
			return link.PartnerCompanyID, nil
		}
	}
	return "", nil
}

// GetSisterDocument says whether an invoice, bill or credit note is with a
// sister company, which of the other company's documents is its other side, and
// whether the caller may make it.
func (s *DefaultService) GetSisterDocument(ctx context.Context, req types.SisterDocumentRequest) (*types.SisterDocument, error) {
	own, err := s.ownDesk(ctx)
	if err != nil {
		return nil, err
	}
	invoice, err := s.invoiceAt(own, req.InvoiceID)
	if err != nil {
		return nil, err
	}
	linkedCompany, linkedID, err := s.financeRepo.SisterDocumentOf(ctx, own.tenantID, own.id, crud.Stringify(invoice["id"]))
	if err != nil {
		return nil, err
	}
	partner, err := s.sisterOf(own, invoice)
	if err != nil {
		return nil, err
	}
	if partner = firstNonBlank(linkedCompany, partner); partner == "" {
		return &types.SisterDocument{}, nil
	}
	out := &types.SisterDocument{Sister: true}
	there, err := s.sisterDesk(ctx, own, partner)
	if apperr.IsForbidden(err) || (err == nil && !s.may(there, "invoice", plugincaps.ActionView)) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	out.Known, out.CompanyID, out.Name = true, there.id, there.name
	kind := invoicekind.Classify(crud.Stringify(invoice["invoice_type"]))
	var other map[string]any
	if linkedID != "" {
		if other, err = hookRow(s.Repo().Get(there.ctx, "Invoice", linkedID)); err != nil {
			return nil, fmt.Errorf("load linked document: %w", err)
		}
	}
	if other != nil {
		out.Other = s.sisterPaperAt(there, other)
	}
	if kind.IsPurchase() {
		out.State = types.SisterDocNoInvoice
		if other != nil {
			out.State = sisterState(s.sisterPaperAt(there, other), s.sisterPaperAt(own, invoice))
		}
		return out, nil
	}
	out.State = types.SisterDocNoBill
	if other != nil {
		out.State = sisterState(s.sisterPaperAt(own, invoice), out.Other)
	}
	out.SellsGoods = sellsProducts(invoice)
	if other != nil && !deadDocument(out.Other.Status) {
		return out, nil
	}
	switch status := invoiceStatusOf(invoice); {
	case status == "draft":
		out.Reason = "Issue it first."
	case deadDocument(status):
		out.Reason = "It is cancelled."
	case !s.may(there, "invoice", plugincaps.ActionCreate):
		out.Reason = "Your role there may not add bills."
	default:
		back, err := s.sisterLinkTo(there, own.id)
		if err != nil {
			return nil, err
		}
		if out.CanDraft = back.SupplierID != ""; !out.CanDraft {
			out.Reason = "That company has not said which of its suppliers this one is."
		}
	}
	return out, nil
}

// sisterState compares an invoice with the bill made from it.
func sisterState(invoice, bill *types.SisterPaper) string {
	switch {
	case deadDocument(invoice.Status) && deadDocument(bill.Status):
		return types.SisterDocMatched
	case deadDocument(invoice.Status) || deadDocument(bill.Status):
		return types.SisterDocCancelled
	case !strings.EqualFold(invoice.Currency, bill.Currency) || money.ToMinor(invoice.Total, money.MaxDecimals) != money.ToMinor(bill.Total, money.MaxDecimals):
		return types.SisterDocDiffers
	case bill.Status == "draft":
		return types.SisterDocDraft
	}
	return types.SisterDocMatched
}

const sisterDocumentsPage = 200

func sortSisterDocuments(rows []types.SisterDocumentRow) {
	day := func(r types.SisterDocumentRow) string {
		if r.Invoice != nil {
			return r.Invoice.Date
		}
		return r.Bill.Date
	}
	slices.SortStableFunc(rows, func(a, b types.SisterDocumentRow) int { return strings.Compare(day(b), day(a)) })
}

// GetSisterDocuments lists the invoices between the company at work and its
// sister companies whose two sides do not say the same.
func (s *DefaultService) GetSisterDocuments(ctx context.Context, _ map[string]any) (*types.SisterDocuments, error) {
	own, err := s.ownDesk(ctx)
	if err != nil {
		return nil, err
	}
	links, err := s.financeRepo.SisterLinks(ctx, own.tenantID, own.id)
	if err != nil {
		return nil, err
	}
	out := &types.SisterDocuments{Rows: []types.SisterDocumentRow{}}
	for _, link := range links {
		there, err := s.sisterDesk(ctx, own, link.PartnerCompanyID)
		if apperr.IsForbidden(err) || (err == nil && !s.may(there, "invoice", plugincaps.ActionView)) {
			out.Unreadable++
			continue
		}
		if err != nil {
			return nil, err
		}
		back, err := s.sisterLinkTo(there, own.id)
		if err != nil {
			return nil, err
		}
		for direction, pair := range map[string][2]types.SisterLink{"out": {link, back}, "in": {back, link}} {
			rows, err := s.financeRepo.UnmatchedSisterDocuments(ctx, own.tenantID, pair[0], pair[1], sisterDocumentsPage+1)
			if err != nil {
				return nil, err
			}
			if len(rows) > sisterDocumentsPage {
				out.More, rows = true, rows[:sisterDocumentsPage]
			}
			for i := range rows {
				rows[i].Direction, rows[i].CompanyID, rows[i].Name = direction, there.id, there.name
			}
			out.Rows = append(out.Rows, rows...)
		}
	}
	sortSisterDocuments(out.Rows)
	return out, nil
}

// DraftSisterBill makes the other side of an issued invoice or credit note: a
// draft bill, or draft supplier credit, in the company it was issued to, with
// the same lines, dates, currency and tax rates, linked to it. Nothing posts
// until someone who may issues it there. A live bill that already carries the
// invoice's number is linked instead, and asking again answers with the one
// that is linked.
//
// The lines are text: a product of one company is no product of the other, and
// goods kept in stock are received there before they are billed.
func (s *DefaultService) DraftSisterBill(ctx context.Context, req types.DraftSisterBillRequest) (*types.DraftSisterBillResult, error) {
	ctx = s.ContextWithOp(ctx, "DraftSisterBill")
	own, err := s.ownDesk(ctx)
	if err != nil {
		return nil, err
	}
	seller, buyer := own, companyDesk{}
	if id := strings.TrimSpace(req.CompanyID); id != "" && id != own.id {
		if seller, err = s.sisterDesk(ctx, own, id); err != nil {
			return nil, err
		}
		buyer = own
	}
	if err := s.requireAt(seller, plugincaps.ActionView, "invoice"); err != nil {
		return nil, err
	}
	invoice, err := s.invoiceAt(seller, req.InvoiceID)
	if err != nil {
		return nil, err
	}
	partner, err := s.sisterOf(seller, invoice)
	if err != nil {
		return nil, err
	}
	switch {
	case partner == "" || (buyer.id != "" && partner != buyer.id):
		return nil, apperr.Validation("This invoice is not for a sister company.")
	case buyer.id == "":
		if buyer, err = s.sisterDesk(ctx, own, partner); err != nil {
			return nil, err
		}
	}
	if err := s.requireAt(buyer, plugincaps.ActionCreate, "invoice"); err != nil {
		return nil, err
	}
	var out *types.DraftSisterBillResult
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		out, err = s.draftSisterBill(txCtx, seller.in(txCtx), buyer.in(txCtx), crud.Stringify(invoice["id"]))
		return err
	})
	if err != nil {
		return nil, err
	}
	if !out.AlreadyThere {
		s.InvalidateList(context.WithoutCancel(buyer.ctx), "Invoice")
		logging.LogAuditTrail(ctx, "finance.sister_bill.drafted", "Invoice", out.Bill.ID, "draft_sister_bill", slog.String("company_id", buyer.id))
	}
	return out, nil
}

func (s *DefaultService) draftSisterBill(ctx context.Context, seller, buyer companyDesk, invoiceID string) (*types.DraftSisterBillResult, error) {
	if err := s.financeRepo.LockIntercompany(ctx, seller.tenantID); err != nil {
		return nil, err
	}
	invoice, err := s.lockInvoiceRow(seller.ctx, seller.tenantID, seller.id, invoiceID)
	if err != nil {
		return nil, err
	}
	if invoice == nil {
		return nil, apperr.NotFound("Invoice", invoiceID)
	}
	number := crud.Stringify(invoice["invoice_number"])
	kind := invoicekind.Classify(crud.Stringify(invoice["invoice_type"]))
	switch status := invoiceStatusOf(invoice); {
	case kind.IsPurchase():
		return nil, apperr.Validation("A bill is drafted from an invoice or a credit note.")
	case status == "draft":
		return nil, apperr.Validation("Issue the invoice first: a draft can still change.")
	case deadDocument(status):
		return nil, apperr.Validation(fmt.Sprintf("%s is %s.", number, status))
	}
	answer := func(bill map[string]any, found bool) *types.DraftSisterBillResult {
		paper := s.sisterPaperAt(buyer, bill)
		state := sisterState(s.sisterPaperAt(seller, invoice), paper)
		return &types.DraftSisterBillResult{
			CompanyID: buyer.id, Name: buyer.name, Bill: *paper, AlreadyThere: found, Differs: state == types.SisterDocDiffers, SellsGoods: sellsProducts(invoice),
		}
	}
	if _, linkedID, err := s.financeRepo.SisterDocumentOf(ctx, seller.tenantID, seller.id, invoiceID); err != nil {
		return nil, err
	} else if linkedID != "" {
		linked, err := hookRow(s.Repo().Get(buyer.ctx, "Invoice", linkedID))
		if err != nil {
			return nil, fmt.Errorf("load linked bill: %w", err)
		}
		if linked != nil && linked["deleted_at"] == nil && !deadDocument(invoiceStatusOf(linked)) {
			return answer(linked, true), nil
		}
		// The bill made before was cancelled: the invoice gets a new one.
		if err := s.financeRepo.UnlinkSisterDocument(ctx, seller.tenantID, seller.id, invoiceID); err != nil {
			return nil, err
		}
	}
	back, err := s.sisterLinkTo(buyer, seller.id)
	if err != nil {
		return nil, err
	}
	if back.SupplierID == "" {
		return nil, apperr.Validation(fmt.Sprintf("Say which supplier of %s this company is first, under Finance, Between companies there.", buyer.name))
	}
	billType := invoicekind.TypePurchase
	if kind.IsCredit() {
		billType = invoicekind.TypePurchaseCreditNote
	}
	billID, err := s.financeRepo.UnlinkedBillByReference(ctx, buyer.tenantID, buyer.id, back.SupplierID, number, billType)
	if err != nil {
		return nil, fmt.Errorf("look for the bill: %w", err)
	}
	found := billID != ""
	if !found {
		if billID, err = s.createSisterBill(seller, buyer, invoice, kind, back.SupplierID); err != nil {
			return nil, err
		}
	}
	if err := s.financeRepo.LinkSisterDocuments(ctx, seller.tenantID, seller.id, invoiceID, buyer.id, billID, seller.user); err != nil {
		return nil, fmt.Errorf("link the documents: %w", err)
	}
	bill, err := s.Repo().Get(buyer.ctx, "Invoice", billID)
	if err != nil {
		return nil, fmt.Errorf("reload bill: %w", err)
	}
	action := "draft_sister_bill"
	if found {
		action = "link_sister_bill"
	}
	// Neither company's log names the other company or its document.
	for _, side := range []struct {
		desk companyDesk
		id   string
	}{{seller, invoiceID}, {buyer, billID}} {
		if err := s.recordAudit(side.desk.ctx, side.desk.tenantID, side.desk.id, "Invoice", side.id, action, map[string]any{"document_type": billType}); err != nil {
			return nil, err
		}
	}
	return answer(bill, found), nil
}

func (s *DefaultService) createSisterBill(seller, buyer companyDesk, invoice map[string]any, kind invoicekind.Kind, supplierID string) (string, error) {
	lines, discount, err := soldLines(invoice)
	if err != nil {
		return "", err
	}
	number := crud.Stringify(invoice["invoice_number"])
	day := s.invoiceDay(seller.ctx, seller.id, invoice)
	currency := documentCurrency(invoice, seller.currency)
	if creditedID := strings.TrimSpace(crud.Stringify(invoice["credited_invoice_id"])); kind.IsCredit() && creditedID != "" {
		return s.creditSisterBill(seller, buyer, invoice, lines, creditedID, number, day, currency)
	}
	items, includesTax := sisterBillItems(lines, invoice, discount, money.Decimals(currency))
	bill := map[string]any{
		"tenant_id": buyer.tenantID, "company_id": buyer.id, "invoice_type": invoicekind.TypePurchase, "status": "draft",
		"supplier_id": supplierID, "supplier_invoice_ref": number, "currency": currency, "items": items,
		"discount": discount, "invoice_date": day,
		"raw_payload": map[string]any{"prices_include_tax": includesTax},
	}
	if kind.IsCredit() {
		bill["invoice_type"] = invoicekind.TypePurchaseCreditNote
	} else if due := parseJournalDate(invoice["due_at"]); !due.IsZero() {
		bill["due_at"] = due
	}
	if buyer.user != "" {
		bill["created_by_id"] = buyer.user
	}
	created, err := s.invoices.Create(buyer.ctx, bill)
	if err != nil {
		return "", err
	}
	return crud.Stringify(created["id"]), nil
}

// soldLines are an invoice's lines and the discount still to be taken off them.
// A till writes its lines its own way, after every discount of the sale.
func soldLines(invoice map[string]any) ([]invoiceLine, float64, error) {
	items := conv.ExtractItems(invoice["items"])
	if strings.TrimSpace(crud.Stringify(invoice["sale_id"])) == "" {
		var lines []invoiceLine
		if err := conv.ToStruct(items, &lines); err != nil {
			return nil, 0, fmt.Errorf("read invoice lines: %w", err)
		}
		return lines, conv.ToFloat64(invoice["discount"]), nil
	}
	lines := make([]invoiceLine, 0, len(items))
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			return nil, 0, apperr.Validation("items must be a list of lines")
		}
		lines = append(lines, invoiceLine{
			ProductName: crud.Stringify(item["product_name"]), Quantity: conv.ToFloat64(item["quantity"]), UnitPrice: conv.ToFloat64(item["unit_price"]),
			Discount: conv.ToFloat64(item["discount_total"]), DiscountType: "fixed",
			Subtotal: conv.ToFloat64(item["line_total"]), TaxAmount: conv.ToFloat64(item["tax_total"]), ChargedRate: conv.ToFloat64(item["tax_rate"]),
		})
	}
	return lines, 0, nil
}

// sisterBillItems are an invoice's lines as text lines of a bill, priced on
// the basis the invoice was, and whether that includes tax. A line whose
// quantity and price do not give its amount (one sold in packs) is billed as
// one of its amount.
func sisterBillItems(lines []invoiceLine, invoice map[string]any, documentDiscount float64, decimals int) ([]any, bool) {
	minor := func(v float64) int64 { return money.ToMinor(v, decimals) }
	var net, tax int64
	for _, l := range lines {
		net += minor(l.Subtotal)
		tax += minor(l.TaxAmount)
	}
	discount := minor(documentDiscount)
	includesTax := tax > 0 && net-discount != minor(conv.ToFloat64(invoice["subtotal"])) && net+tax-discount == minor(conv.ToFloat64(invoice["total"]))
	items := make([]any, 0, len(lines))
	for i, l := range lines {
		amount := minor(l.Subtotal)
		if includesTax {
			amount += minor(l.TaxAmount)
		}
		item := map[string]any{"description": billLineName(l, i), "tax_rate": sisterTaxRate(l)}
		off := l.Discount
		if l.DiscountType == "percent" {
			off = l.Quantity * l.UnitPrice * l.Discount / 100
		}
		if l.Quantity > 0 && minor(l.Quantity*l.UnitPrice-off) == amount {
			item["quantity"], item["unit_price"] = l.Quantity, l.UnitPrice
			if l.Discount > 0 {
				item["discount"], item["discount_type"] = l.Discount, l.DiscountType
			}
		} else {
			item["quantity"], item["unit_price"] = 1.0, money.FromMinor(amount, decimals)
		}
		items = append(items, item)
	}
	return items, includesTax
}

// sisterTaxRate is the rate the seller charged on a line, all its taxes
// together.
func sisterTaxRate(l invoiceLine) float64 {
	rate := l.ChargedRate
	if rate == 0 {
		for _, t := range l.Taxes {
			rate += t.Rate
		}
	}
	if rate == 0 && l.TaxAmount > 0 && l.Subtotal > 0 {
		rate = math.Round(l.TaxAmount/l.Subtotal*1e4) / 100
	}
	return money.Round(rate, 4)
}

// creditSisterBill credits the bill made from the credited invoice by what
// the credit note took off each of its lines.
func (s *DefaultService) creditSisterBill(seller, buyer companyDesk, note map[string]any, lines []invoiceLine, creditedID, number, day, currency string) (string, error) {
	_, billID, err := s.financeRepo.SisterDocumentOf(seller.ctx, seller.tenantID, seller.id, creditedID)
	if err != nil {
		return "", err
	}
	if billID == "" {
		return "", apperr.Validation("Draft the bill of the credited invoice first: a supplier credit is taken off a bill.")
	}
	row, err := s.lockInvoiceRow(buyer.ctx, buyer.tenantID, buyer.id, billID)
	if err != nil {
		return "", err
	}
	if row == nil {
		return "", apperr.NotFound("Invoice", billID)
	}
	bill, err := s.creditableBill(buyer.ctx, tenant.ResolvedScope{Scope: tenant.FromContext(buyer.ctx)}, row)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(bill.currency, currency) {
		return "", apperr.Validation(fmt.Sprintf("%s is in %s and the credit note in %s.", bill.number, bill.currency, currency))
	}
	credit, ok := bill.shareCredit(lines, netsAfterDiscount(lines, conv.ToFloat64(note["subtotal"]), bill.decimals))
	if !ok {
		return "", apperr.Validation(fmt.Sprintf("The credit note takes off more than is left of %s.", bill.number))
	}
	made, err := s.CreateSupplierCreditNote(buyer.ctx, types.SupplierCreditNoteRequest{
		BillID: billID, Lines: credit, SupplierReference: number, Date: day,
		Reason: firstNonBlank(crud.Stringify(note["notes"]), "Credit note "+number), Draft: true,
		// The link says whether this note was made already; one cancelled since
		// is made anew.
		IdempotencyKey: "sister:" + uuid.NewString(),
	})
	if err != nil {
		return "", err
	}
	return made.CreditNoteID, nil
}

// shareCredit puts what each credited line took off on the bill line it names,
// and what does not fit there, or names none, on the bill's other lines.
func (b *creditableBill) shareCredit(lines []invoiceLine, nets []float64) ([]types.SupplierCreditLine, bool) {
	left := make([]int64, len(b.left))
	for i, v := range b.left {
		left[i] = money.ToMinor(v, b.decimals)
	}
	taken := make([]int64, len(left))
	take := func(at int, want int64) int64 {
		got := min(want, left[at])
		left[at] -= got
		taken[at] += got
		return want - got
	}
	var spill int64
	for i, l := range lines {
		want := money.ToMinor(nets[i], b.decimals)
		if at := l.CreditLine; at != nil && *at >= 0 && *at < len(left) {
			want = take(*at, want)
		}
		spill += want
	}
	for at := range left {
		spill = take(at, spill)
	}
	var out []types.SupplierCreditLine
	for at, amount := range taken {
		if amount > 0 {
			out = append(out, types.SupplierCreditLine{Line: at, Amount: money.FromMinor(amount, b.decimals)})
		}
	}
	return out, spill == 0 && len(out) > 0
}
