package service

import (
	"strings"
	"time"

	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// statementPaper draws a customer's statement. For a reader of the company it
// leaves out what their roles hide of the customer.
func (s *DefaultService) statementPaper(ctx context.Context, st *plugincaps.FinanceCustomerStatement, forReader bool) (*documents.Document, error) {
	companyID := tenant.FromContext(ctx).CompanyID
	company, err := s.Repo().Get(ctx, "Company", companyID)
	if err != nil {
		return nil, err
	}
	customer, err := s.Repo().Get(ctx, "Customer", st.CustomerID)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if forReader && customer != nil {
		customer = s.records.Readable(ctx, "Customer", customer)
	}
	d := statementDocument(st, company, customer)
	d.Logo = s.logos.Of(ctx, tenant.FromContext(ctx).TenantID, conv.AsString(company["logo_url"]))
	return d, nil
}

func statementDocument(st *plugincaps.FinanceCustomerStatement, company, customer map[string]any) *documents.Document {
	balance := func(v float64) string { return documents.Amount(st.Currency, v, st.Decimals) }
	moved := func(v float64) string {
		if v == 0 {
			return ""
		}
		return balance(v)
	}
	day := func(v string) string { return documents.Day(v, time.UTC) }
	number := func(title string) documents.Column { return documents.Column{Title: title, Number: true} }
	d := &documents.Document{
		Title:   "Statement of account",
		Seller:  documents.SellerParty(company),
		Parties: []documents.Party{documents.CustomerParty("To", map[string]any{"customer_name": st.CustomerName}, customer)},
		Facts:   []documents.Fact{{Label: "Period", Value: day(st.From) + " to " + day(st.To)}},
		Lines:   documents.Table{Columns: []documents.Column{{Title: "Date"}, {Title: "Details"}, number("Charges"), number("Credits"), number("Balance")}},
	}
	row := func(date, details, due, debit, credit, after string, strong bool) {
		d.Lines.Rows = append(d.Lines.Rows, documents.Row{Strong: strong, Cells: []documents.Cell{
			{Text: date}, {Text: details, Detail: due}, {Text: debit}, {Text: credit}, {Text: after},
		}})
	}
	row(day(st.From), "Balance brought forward", "", "", "", balance(st.OpeningBalance), false)
	for _, l := range st.Lines {
		due := ""
		if l.DueDate != "" {
			due = "Due " + day(l.DueDate)
		}
		row(day(l.Date), strings.TrimSpace(l.Description+" "+l.Number), due, moved(l.Debit), moved(l.Credit), balance(l.Balance), false)
	}
	row("", "Balance due", "", "", "", balance(st.ClosingBalance), true)
	d.After = []documents.Table{{
		Columns: []documents.Column{number("Current"), number("1-30 days"), number("31-60 days"), number("61-90 days"), number("Over 90 days")},
		Rows: []documents.Row{{Cells: []documents.Cell{
			{Text: balance(st.Aging.Current)}, {Text: balance(st.Aging.Days1To30)}, {Text: balance(st.Aging.Days31To60)},
			{Text: balance(st.Aging.Days61To90)}, {Text: balance(st.Aging.Over90)},
		}}},
	}}
	return d
}
