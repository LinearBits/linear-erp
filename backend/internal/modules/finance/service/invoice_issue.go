package service

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// invoiceSeries is the number series of each invoice type.
func invoiceSeries(kind invoicekind.Kind) (series string, format func(int64) string) {
	switch kind {
	case invoicekind.SalesCredit:
		return "credit_note", func(n int64) string { return docnumber.Format("CN", n) }
	case invoicekind.Purchase:
		return "purchase_bill", func(n int64) string { return docnumber.Format("BILL", n) }
	case invoicekind.PurchaseCredit:
		return "purchase_credit_note", func(n int64) string { return docnumber.Format("PCN", n) }
	}
	return docnumber.SalesInvoiceSeries, docnumber.FormatSalesInvoice
}

// issueInvoice checks an invoice being issued, dates it and gives it its
// number.
func (s *DefaultService) issueInvoice(ctx context.Context, doc map[string]any, kind invoicekind.Kind) error {
	if err := s.rejectOpenSalesOrderInvoice(ctx, doc); err != nil {
		return err
	}
	if items, _ := doc["items"].([]map[string]any); len(items) == 0 {
		return apperr.Validation("add the invoice's lines before issuing it")
	}
	total := conv.ToFloat64(doc["total"])
	// A free sales invoice still ships its goods. A zero total with nothing
	// to ship (a service line, or a supplier bill) is not an issued invoice.
	if total < 0 || (total == 0 && !(kind == invoicekind.Sales && invoiceHasProductLines(doc))) {
		return apperr.Validation("an issued invoice's total must be greater than zero")
	}
	companyID := strings.TrimSpace(conv.AsString(doc["company_id"]))
	if companyID == "" {
		companyID = tenant.FromContext(ctx).CompanyID
	}
	now := s.deps.Now(ctx)
	if kind == invoicekind.SalesCredit {
		if err := s.checkCreditNoteWindow(ctx, companyID, doc, now); err != nil {
			return err
		}
	}
	s.fillBillPaymentTerms(ctx, doc)
	if err := setInvoiceDates(doc, localAccountingDay(now, s.companyLocation(ctx, companyID))); err != nil {
		return err
	}
	if err := s.refuseBlockedInvoiceCustomer(ctx, doc, kind); err != nil {
		return err
	}
	if err := s.checkSalesInvoiceCredit(ctx, doc, kind); err != nil {
		return err
	}
	if !dateValueProvided(doc["issued_at"]) {
		doc["issued_at"] = now.UTC()
	}
	return s.numberInvoice(ctx, doc, kind)
}

// numberInvoice gives an invoice that leaves draft the next number of its
// type's series: every invoice that is not a draft has one (the database
// requires it), a cancelled draft too.
func (s *DefaultService) numberInvoice(ctx context.Context, doc map[string]any, kind invoicekind.Kind) error {
	if strings.TrimSpace(conv.AsString(doc["invoice_number"])) != "" {
		return nil
	}
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(doc["tenant_id"]), conv.AsString(doc["company_id"]))
	if err != nil {
		return err
	}
	series, format := invoiceSeries(kind)
	n, err := docnumber.Next(ctx, s.deps.DB, resolved.TenantID, resolved.CompanyID, series)
	if err != nil {
		return err
	}
	doc["invoice_number"] = format(n)
	return nil
}

// rejectOpenSalesOrderInvoice refuses a second open sales invoice for the
// same order. Cancelled and voided invoices do not count. The invoice being
// saved (its id, when it has one) is skipped.
func (s *DefaultService) rejectOpenSalesOrderInvoice(ctx context.Context, doc map[string]any) error {
	kind, err := invoiceKindOf(doc)
	if err != nil {
		return err
	}
	if kind != invoicekind.Sales {
		return nil
	}
	orderID := strings.TrimSpace(conv.AsString(doc["sales_order_id"]))
	if orderID == "" {
		return nil
	}
	// Serialize invoice checks for the same persisted sales order.
	filters := map[string]any{"id": orderID, "__fields": []string{"id", "customer_id"}, "__skip_total": true}
	if tenantID := strings.TrimSpace(conv.AsString(doc["tenant_id"])); tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	companyID := strings.TrimSpace(conv.AsString(doc["company_id"]))
	if companyID != "" {
		filters["company_id"] = companyID
	}
	orders, _, err := s.Repo().ListForUpdate(ctx, "SalesOrder", filters, 1, 0)
	if err != nil {
		return fmt.Errorf("lock sales order for invoice: %w", err)
	}
	if len(orders) == 0 {
		return apperr.Validation("sales_order_id must identify a sales order in this company")
	}
	if orderCustomer := strings.TrimSpace(conv.AsString(orders[0]["customer_id"])); orderCustomer != "" && orderCustomer != strings.TrimSpace(conv.AsString(doc["customer_id"])) {
		return apperr.Validation("the invoice customer must match the linked sales order's customer")
	}
	self := strings.TrimSpace(conv.AsString(doc["id"]))
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.Repo().List(ctx, "Invoice", map[string]any{
			"sales_order_id": orderID, "__skip_total": true,
			"__fields": []string{"id", "company_id", "status"},
		}, pageSize, offset)
		if err != nil {
			return fmt.Errorf("list invoices for sales order: %w", err)
		}
		for _, row := range rows {
			if id := strings.TrimSpace(conv.AsString(row["id"])); id != "" && id == self {
				continue
			}
			if companyID != "" {
				if other := strings.TrimSpace(conv.AsString(row["company_id"])); other != "" && other != companyID {
					continue
				}
			}
			switch strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))) {
			case "cancelled", "canceled", "voided", "void":
				continue
			default:
				return apperr.Conflict("this sales order already has an open invoice")
			}
		}
		if len(rows) < int(pageSize) {
			return nil
		}
	}
}

var paymentTermsDaysRe = regexp.MustCompile(`(?i)^(?:(?:\d+/\d+\s+)?net[ _-]*)?(\d+)(?:\s*days?)?$`)

func paymentTermDays(raw string) (int, error) {
	term := strings.TrimSpace(raw)
	if term == "" {
		return 0, nil
	}
	match := paymentTermsDaysRe.FindStringSubmatch(term)
	if match == nil {
		if !strings.ContainsAny(term, "0123456789") {
			return 0, nil
		}
		return 0, apperr.Validation("payment_terms must give one Net period or a day count")
	}
	days, err := strconv.Atoi(match[1])
	if err != nil || days < 1 || days > 3650 {
		return 0, apperr.Validation("payment_terms days must be between 1 and 3650")
	}
	return days, nil
}

// setInvoiceDates dates an invoice being issued (today unless given) and sets
// when it falls due: the due date given, else the invoice date plus its
// payment terms ("Net 30", "net_30", "30"), else the invoice date.
func setInvoiceDates(doc map[string]any, now time.Time) error {
	invoiceDate, dueDate := doc["invoice_date"], doc["due_at"]
	issued := parseJournalDate(invoiceDate)
	if dateValueProvided(invoiceDate) && issued.IsZero() {
		return apperr.Validation("invalid invoice_date")
	}
	if dateValueProvided(dueDate) && parseJournalDate(dueDate).IsZero() {
		return apperr.Validation("invalid due_at")
	}
	var days int
	if !dateValueProvided(dueDate) {
		var err error
		days, err = paymentTermDays(conv.AsString(doc["payment_terms"]))
		if err != nil {
			return err
		}
	}
	if issued.IsZero() {
		issued = now
		doc["invoice_date"] = issued
	}
	if dateValueProvided(dueDate) {
		return nil
	}
	due := issued
	if days > 0 {
		due = issued.AddDate(0, 0, days)
	}
	doc["due_at"] = due
	return nil
}
