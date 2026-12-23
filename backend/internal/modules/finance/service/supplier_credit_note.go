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

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxSupplierCreditReason = 1000

// creditableBill is an issued bill with what its credit notes took off each
// line. Amounts are before tax, after the bill's own discount.
type creditableBill struct {
	row      map[string]any
	lines    []invoiceLine
	nets     []float64
	left     []float64
	credited float64
	drafts   []types.SupplierCreditDraft
	number   string
	currency string
	decimals int
}

// CreateSupplierCreditNote records a supplier's credit against one of their
// bills in one transaction: it is priced at the bill's tax, capped at what is
// left of the bill, and, unless it is kept a draft, numbered, journaled (the
// payable reduced, the cost and input tax reversed) and applied to the bill
// and then the supplier's other open bills by the invoice hooks. A retry with
// the same idempotency_key returns the first note.
func (s *DefaultService) CreateSupplierCreditNote(ctx context.Context, req types.SupplierCreditNoteRequest) (*types.SupplierCreditNoteResult, error) {
	ctx = s.ContextWithOp(ctx, "CreateSupplierCreditNote")
	billID, reason, key := strings.TrimSpace(req.BillID), strings.TrimSpace(req.Reason), strings.TrimSpace(req.IdempotencyKey)
	switch {
	case billID == "":
		return nil, apperr.Validation("bill_id is required")
	case reason == "":
		return nil, apperr.Validation("give the reason for the credit")
	case len([]rune(reason)) > maxSupplierCreditReason:
		return nil, apperr.Validation(fmt.Sprintf("keep the reason under %d characters", maxSupplierCreditReason))
	case key == "":
		return nil, apperr.Validation("idempotency_key is required")
	}
	date := strings.TrimSpace(req.Date)
	if _, err := time.Parse(time.DateOnly, date); date != "" && err != nil {
		return nil, apperr.Validation("date must be a YYYY-MM-DD date")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if resolved.CompanyID == "" {
		return nil, apperr.Validation("select a company to record a supplier's credit")
	}
	noteID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(resolved.TenantID+"|"+resolved.CompanyID+"|supplier-credit|"+key)).String()
	asked, err := supplierCreditFingerprint(req)
	if err != nil {
		return nil, err
	}

	var out *types.SupplierCreditNoteResult
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		locked, err := s.lockInvoiceRow(txCtx, resolved.TenantID, resolved.CompanyID, billID)
		if err != nil {
			return err
		}
		if locked == nil {
			return apperr.NotFound("Invoice", billID)
		}
		// Two requests at once take turns: the later one is retried and then
		// sees the first one's note.
		if err := touchCreditedInvoice(txCtx, resolved.TenantID, billID); err != nil {
			return err
		}
		bill, err := s.creditableBill(txCtx, resolved, locked)
		if err != nil {
			return err
		}
		existing, err := hookRow(s.Repo().Get(txCtx, "Invoice", noteID))
		if err != nil {
			return fmt.Errorf("load supplier credit note: %w", err)
		}
		if existing != nil {
			if conv.AsString(invoicePayload(existing)["request"]) != asked {
				return apperr.Conflict("idempotency_key already belongs to a different credit note")
			}
			out = supplierCreditResult(bill, locked, existing, locked)
			out.AlreadyRecorded = true
			return nil
		}
		if date != "" && date < s.invoiceDay(txCtx, resolved.CompanyID, locked) {
			return apperr.Validation("the credit note is dated before the bill it credits")
		}
		items, err := bill.creditItems(req.Lines)
		if err != nil {
			return err
		}
		note := map[string]any{
			"id": noteID, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
			"invoice_type": invoicekind.TypePurchaseCreditNote, "status": "sent",
			"credited_invoice_id": billID, "reference": bill.number,
			"supplier_id": locked["supplier_id"], "supplier_name": locked["supplier_name"],
			"currency": bill.currency, "items": items, "notes": reason,
			"raw_payload": map[string]any{"prices_include_tax": false, "request": asked},
		}
		if req.Draft {
			note["status"] = "draft"
		}
		if ref := strings.TrimSpace(req.SupplierReference); ref != "" {
			note["supplier_invoice_ref"] = ref
		}
		if date != "" {
			note["invoice_date"] = date
		}
		if user := strings.TrimSpace(tenant.FromContext(ctx).UserID); user != "" {
			note["created_by_id"] = user
		}
		created, err := s.invoices.Create(txCtx, note)
		if err != nil {
			return err
		}
		fresh, err := s.Repo().Get(txCtx, "Invoice", noteID)
		if err != nil {
			return fmt.Errorf("reload supplier credit note: %w", err)
		}
		if fresh == nil {
			fresh = created
		}
		after, err := s.Repo().Get(txCtx, "Invoice", billID)
		if err != nil {
			return fmt.Errorf("reload credited bill: %w", err)
		}
		out = supplierCreditResult(bill, locked, fresh, after)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PreviewSupplierCreditNote reads what is left to credit of a bill, by line.
func (s *DefaultService) PreviewSupplierCreditNote(ctx context.Context, req types.PreviewSupplierCreditNoteRequest) (*types.SupplierCreditPreview, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.BillID)
	if id == "" {
		return nil, apperr.Validation("bill_id is required")
	}
	row, err := hookRow(s.Repo().Get(ctx, "Invoice", id))
	if err != nil {
		return nil, fmt.Errorf("load bill: %w", err)
	}
	if row == nil || !rowInScope(row, resolved.TenantID, resolved.CompanyID) {
		return nil, apperr.NotFound("Invoice", id)
	}
	bill, err := s.creditableBill(ctx, resolved, row)
	if err != nil {
		return nil, err
	}
	out := &types.SupplierCreditPreview{
		BillID: id, BillNumber: bill.number, BillDate: s.invoiceDay(ctx, resolved.CompanyID, row),
		SupplierID: conv.AsString(row["supplier_id"]), SupplierName: conv.AsString(row["supplier_name"]),
		Currency: bill.currency, Total: conv.ToFloat64(row["total"]), Balance: conv.ToFloat64(row["balance_due"]),
		Credited: bill.credited, Drafts: bill.drafts, Lines: make([]types.SupplierCreditable, len(bill.lines)),
	}
	for i, l := range bill.lines {
		out.Lines[i] = types.SupplierCreditable{
			Line: i, Description: billLineName(l, i), BookedTo: l.AccountName,
			Amount: bill.nets[i], Tax: l.TaxAmount, Left: bill.left[i],
		}
	}
	return out, nil
}

// creditableBill checks that a bill can be credited and works out what is
// left of its lines.
func (s *DefaultService) creditableBill(ctx context.Context, resolved tenant.ResolvedScope, row map[string]any) (*creditableBill, error) {
	number := firstNonBlank(conv.AsString(row["invoice_number"]), "this bill")
	if invoicekind.Classify(conv.AsString(row["invoice_type"])) != invoicekind.Purchase {
		return nil, apperr.Validation("a supplier credit note credits a supplier bill")
	}
	switch status := invoiceStatusOf(row); status {
	case "sent", "partially_paid", "paid", "overdue":
	case "draft":
		return nil, apperr.Validation("the bill is still a draft: correct or cancel it instead of crediting it")
	default:
		return nil, apperr.Validation(fmt.Sprintf("%s is %s and cannot be credited", number, status))
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	bill := &creditableBill{row: row, number: number, currency: documentCurrency(row, base), drafts: []types.SupplierCreditDraft{}}
	bill.decimals = money.Decimals(bill.currency)
	if err := conv.ToStruct(conv.ExtractItems(row["items"]), &bill.lines); err != nil {
		return nil, fmt.Errorf("read bill lines: %w", err)
	}
	bill.nets = netsAfterDiscount(bill.lines, conv.ToFloat64(row["subtotal"]), bill.decimals)
	bill.left = append([]float64(nil), bill.nets...)
	notes, err := s.creditNotesOf(ctx, resolved, conv.AsString(row["id"]))
	if err != nil {
		return nil, err
	}
	for _, note := range notes {
		status := invoiceStatusOf(note)
		if status == "draft" {
			bill.drafts = append(bill.drafts, types.SupplierCreditDraft{ID: conv.AsString(note["id"]), Total: conv.ToFloat64(note["total"])})
		}
		if !creditCounts(status) {
			continue
		}
		bill.credited = money.Round(bill.credited+conv.ToFloat64(note["total"]), bill.decimals)
		var lines []invoiceLine
		if err := conv.ToStruct(conv.ExtractItems(note["items"]), &lines); err != nil {
			return nil, fmt.Errorf("read credit note lines: %w", err)
		}
		for i, net := range netsAfterDiscount(lines, conv.ToFloat64(note["subtotal"]), bill.decimals) {
			bill.take(lines[i], net)
		}
	}
	return bill, nil
}

// creditNotesOf are the credit notes of an invoice, drafts included.
func (s *DefaultService) creditNotesOf(ctx context.Context, resolved tenant.ResolvedScope, invoiceID string) ([]map[string]any, error) {
	const pageSize int32 = 200
	var out []map[string]any
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.Repo().List(ctx, "Invoice", map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "credited_invoice_id": invoiceID,
			"__skip_total": true, "__fields": []string{"id", "status", "total", "subtotal", "items"},
		}, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list credit notes of bill: %w", err)
		}
		out = append(out, rows...)
		if int32(len(rows)) < pageSize {
			return out, nil
		}
	}
}

// netsAfterDiscount are a priced document's line amounts before tax with its
// header discount spread over them, as pricing spread it.
func netsAfterDiscount(lines []invoiceLine, subtotal float64, decimals int) []float64 {
	gross := make([]float64, len(lines))
	var sum int64
	for i, l := range lines {
		gross[i] = l.Subtotal
		sum += money.ToMinor(l.Subtotal, decimals)
	}
	return docpricing.DiscountedNets(gross, max(0, sum-money.ToMinor(subtotal, decimals)), decimals)
}

// take takes a credit note line's amount off the bill line it names, or, for
// an older note that names none, off the lines of the same product or
// description.
func (b *creditableBill) take(credit invoiceLine, amount float64) {
	if at := credit.CreditLine; at != nil {
		if *at >= 0 && *at < len(b.left) {
			b.left[*at] = money.Round(math.Max(0, b.left[*at]-amount), b.decimals)
		}
		return
	}
	for i, l := range b.lines {
		if amount <= 0 {
			return
		}
		if l.ProductID != credit.ProductID || l.VariantID != credit.VariantID ||
			(l.ProductID == "" && !strings.EqualFold(billLineName(l, i), billLineName(credit, i))) {
			continue
		}
		taken := math.Min(amount, b.left[i])
		b.left[i] = money.Round(b.left[i]-taken, b.decimals)
		amount = money.Round(amount-taken, b.decimals)
	}
}

// creditItems are the credit note's lines: one of the credited amount for each
// bill line asked for, or for every line with something left.
func (b *creditableBill) creditItems(asked []types.SupplierCreditLine) ([]any, error) {
	if len(asked) == 0 {
		for i, left := range b.left {
			if left > 0 {
				asked = append(asked, types.SupplierCreditLine{Line: i, Amount: left})
			}
		}
		if len(asked) == 0 {
			return nil, apperr.Validation(b.number + " is already fully credited")
		}
	}
	seen := map[int]bool{}
	items := make([]any, 0, len(asked))
	for _, a := range asked {
		if a.Line < 0 || a.Line >= len(b.lines) {
			return nil, apperr.Validation(fmt.Sprintf("line %d is not on %s; reload the bill and try again", a.Line+1, b.number))
		}
		l := b.lines[a.Line]
		name := billLineName(l, a.Line)
		if seen[a.Line] {
			return nil, apperr.Validation(name + " is listed twice; credit each line once")
		}
		seen[a.Line] = true
		amount := money.Round(a.Amount, b.decimals)
		if !(amount > 0) || math.IsInf(amount, 0) {
			return nil, apperr.Validation("enter an amount greater than zero for " + name)
		}
		if left := b.left[a.Line]; money.ToMinor(amount, b.decimals) > money.ToMinor(left, b.decimals) {
			return nil, apperr.Validation(fmt.Sprintf("only %s %.*f is left to credit on %s", b.currency, b.decimals, left, name))
		}
		item := map[string]any{
			"description": name, "quantity": 1.0, "unit_price": amount, "credited_invoice_line": a.Line,
		}
		for key, value := range map[string]string{
			"product_id": l.ProductID, "variant_id": l.VariantID, "product_name": l.ProductName, "sku": l.SKU,
		} {
			if value != "" {
				item[key] = value
			}
		}
		items = append(items, item)
	}
	return items, nil
}

func billLineName(l invoiceLine, index int) string {
	return firstNonBlank(l.Description, l.ProductName, fmt.Sprintf("line %d", index+1))
}

// supplierCreditFingerprint tells a retry of a request from another request
// that reuses its key.
func supplierCreditFingerprint(req types.SupplierCreditNoteRequest) (string, error) {
	raw, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("fingerprint supplier credit request: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// supplierCreditResult reports a note and where the invoice hooks applied it:
// before is the bill as it was, after as it is now.
func supplierCreditResult(bill *creditableBill, before, note, after map[string]any) *types.SupplierCreditNoteResult {
	d := bill.decimals
	out := &types.SupplierCreditNoteResult{
		CreditNoteID: conv.AsString(note["id"]), CreditNoteNumber: conv.AsString(note["invoice_number"]),
		BillID: conv.AsString(bill.row["id"]), BillNumber: bill.number, Status: invoiceStatusOf(note),
		Currency: bill.currency, Total: money.Round(conv.ToFloat64(note["total"]), d),
		BillBalance: money.Round(conv.ToFloat64(after["balance_due"]), d),
	}
	if out.Status == "draft" {
		return out
	}
	applied := conv.ToFloat64(note["amount_paid"])
	out.AppliedToBill = money.Round(math.Min(applied, math.Max(0, conv.ToFloat64(before["balance_due"])-out.BillBalance)), d)
	out.AppliedElsewhere = money.Round(applied-out.AppliedToBill, d)
	out.LeftWithSupplier = money.Round(conv.ToFloat64(note["balance_due"]), d)
	return out
}

// invoiceDay is the company's day an invoice is dated, as the ledger books it.
func (s *DefaultService) invoiceDay(ctx context.Context, companyID string, row map[string]any) string {
	t, dated := parseJournalDate(row["invoice_date"]), true
	if t.IsZero() {
		t, dated = parseJournalDate(row["created_at"]), false
	}
	return s.accountingDay(ctx, companyID, t, dated).Format(time.DateOnly)
}
