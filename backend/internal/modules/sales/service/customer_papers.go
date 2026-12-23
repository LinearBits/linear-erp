package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var errNoCustomerDocument = apperr.NotFoundMsg("This document is not available.")

// customerPaperList is one list on a customer's own page.
type customerPaperList struct {
	document, entity, title, number, date string
	filters                               map[string]any
}

// A quotation is answered through its own link, so it is not in these lists.
var (
	customerInvoices = customerPaperList{
		"invoice", "Invoice", "Invoice", "invoice_number", "invoice_date", map[string]any{
			"invoice_type": map[string]any{"$in": []string{"sales", "credit_note"}},
			"status":       map[string]any{"$in": []string{"sent", "paid", "partially_paid", "overdue", "voided", "cancelled"}},
		},
	}
	customerOrders = customerPaperList{"sales_order", entitySalesOrder, "Sales order", "order_number", "order_date", map[string]any{}}
	// A purchase at the till has a receipt, given at the till.
	customerPurchases = customerPaperList{"", "Sale", "Purchase", "invoice_number", "sale_date", map[string]any{
		"status": map[string]any{"$in": []string{"completed", "refunded", "partially_refunded"}},
	}}
)

// paperListFields are the fields the lists are written from; a record without
// one of them leaves it out.
var paperListFields = []string{
	"id", "company_id", "customer_id", "status", "total", "currency", "created_at", "invoice_number", "invoice_date", "invoice_type",
	"balance_due", "due_at", "order_number", "order_date", "sale_number", "sale_date",
}

var _ plugincaps.CustomerPapersPort = (*DefaultService)(nil)

// CustomerPapers lists what the customer in the scope's company was sent or
// bought. It is the whole company's: a customer deals with the shop, not with
// one branch of it.
func (s *DefaultService) CustomerPapers(ctx context.Context, customerID string) (*plugincaps.CustomerPapers, error) {
	scope := tenant.FromContext(ctx)
	company, err := s.Repo().Get(ctx, "Company", scope.CompanyID)
	if err != nil {
		return nil, err
	}
	w := paperWriter{s: s, company: company, loc: companyday.LocationNamed(conv.AsString(company["timezone"])), decimals: map[string]int{}}
	w.today = companyday.Date(s.deps.Now(ctx), w.loc)
	out := &plugincaps.CustomerPapers{}
	if out.Invoices, err = w.list(ctx, customerInvoices, customerID); err != nil {
		return nil, err
	}
	if out.Orders, err = w.list(ctx, customerOrders, customerID); err != nil {
		return nil, err
	}
	if s.deps.IsPluginEnabled(ctx, scope.TenantID, "pos") {
		out.Purchases, err = w.list(ctx, customerPurchases, customerID)
	}
	return out, err
}

// paperWriter writes rows of a company's documents as the papers do.
type paperWriter struct {
	s        *DefaultService
	company  map[string]any
	loc      *time.Location
	today    time.Time
	decimals map[string]int
}

func (w paperWriter) list(ctx context.Context, l customerPaperList, customerID string) ([]plugincaps.CustomerPaper, error) {
	filters := map[string]any{"customer_id": customerID, "deleted_at": nil, "__fields": paperListFields}
	for key, value := range l.filters {
		filters[key] = value
	}
	rows, err := w.s.Repo().QueryEntityData(ctx, l.entity, plugincaps.QueryPageParams{
		Filters: filters, Sort: "-created_at", Limit: plugincaps.CustomerPageRows,
	})
	if err != nil {
		return nil, fmt.Errorf("list the %s records of a customer: %w", l.entity, err)
	}
	slices.SortStableFunc(rows, func(a, b map[string]any) int { return w.day(l, b).Compare(w.day(l, a)) })
	out := make([]plugincaps.CustomerPaper, 0, len(rows))
	for _, row := range rows {
		if conv.AsString(row["customer_id"]) != customerID {
			continue
		}
		amount, err := w.amounts(ctx, row)
		if err != nil {
			return nil, err
		}
		paper := plugincaps.CustomerPaper{
			Document: l.document, ID: conv.AsString(row["id"]), Title: l.title,
			Number: firstNonBlankString(conv.AsString(row[l.number]), conv.AsString(row["sale_number"])),
			Date:   w.day(l, row).Format("2 Jan 2006"), Status: strings.ToLower(conv.AsString(row["status"])), Total: amount("total"),
		}
		if conv.AsString(row["invoice_type"]) == "credit_note" {
			paper.Title = creditNoteTitle
		} else if l.entity == "Invoice" && paperMark(paper.Status) == "" && conv.ToFloat64(row["balance_due"]) > 0 {
			paper.Owed = amount("balance_due")
			if due := conv.ToTime(row["due_at"]); !due.IsZero() {
				day := companyday.OfDocument(due, w.loc)
				paper.Due, paper.Overdue = day.Format("2 Jan 2006"), day.Before(w.today)
			}
		}
		out = append(out, paper)
	}
	return out, nil
}

// day is the document's own date.
func (w paperWriter) day(l customerPaperList, row map[string]any) time.Time {
	for _, field := range []string{l.date, "created_at"} {
		if at := conv.ToTime(row[field]); !at.IsZero() {
			return companyday.OfDocument(at, w.loc)
		}
	}
	return time.Time{}
}

// amounts writes a row's amounts in its own currency.
func (w paperWriter) amounts(ctx context.Context, row map[string]any) (func(field string) string, error) {
	currency := firstNonBlankString(conv.AsString(row["currency"]), conv.AsString(w.company["currency"]))
	if _, known := w.decimals[currency]; !known {
		pricing, err := docpricing.CompanyPricing(ctx, w.s.Repo(), conv.AsString(w.company["id"]), currency)
		if err != nil {
			return nil, err
		}
		w.decimals[currency] = pricing.Decimals
	}
	return func(field string) string {
		return documents.Amount(currency, conv.ToFloat64(row[field]), w.decimals[currency])
	}, nil
}

// CustomerDocument is one of the documents in the lists.
func (s *DefaultService) CustomerDocument(ctx context.Context, customerID, document, id string) (any, error) {
	kind, row, err := s.customerDocumentRow(ctx, customerID, document, id)
	if err != nil {
		return nil, err
	}
	out := &SharedDocument{Kind: document}
	if err := s.drawRow(ctx, out, kind, row); err != nil {
		return nil, err
	}
	return out, nil
}

// CustomerDocumentPDF is its PDF, a *documents.File.
func (s *DefaultService) CustomerDocumentPDF(ctx context.Context, customerID, document, id string) (any, error) {
	kind, row, err := s.customerDocumentRow(ctx, customerID, document, id)
	if err != nil {
		return nil, err
	}
	p, err := s.paperOf(ctx, kind, row)
	if err != nil {
		return nil, err
	}
	return s.paperFile(ctx, kind, row, p)
}

func (s *DefaultService) customerDocumentRow(ctx context.Context, customerID, document, id string) (paperKind, map[string]any, error) {
	kind, id := paperKinds[document], strings.TrimSpace(id)
	if (document != customerInvoices.document && document != customerOrders.document) || id == "" || customerID == "" {
		return kind, nil, errNoCustomerDocument
	}
	row, err := s.Repo().Get(ctx, kind.entity, id)
	if err != nil && !apperr.IsNotFound(err) {
		return kind, nil, err
	}
	if !showsCustomers(kind, row, customerID) {
		return kind, nil, errNoCustomerDocument
	}
	return kind, row, nil
}
