package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// statementDefaultDays is the period a statement covers when none is asked.
const statementDefaultDays = 90

var statementKindLabels = map[string]string{
	"invoice":          "Invoice",
	"sale":             "Sale on account",
	"credit_note":      "Credit note",
	"payment":          "Payment received",
	"return":           "Return credited",
	"invoice_void":     "Invoice voided",
	"credit_note_void": "Credit note voided",
	"payment_void":     "Payment voided",
	"return_void":      "Return credit reversed",
	"refund":           "Refund to customer",
	"refund_void":      "Refund voided",
	"deposit":          "Deposit used",
	"deposit_void":     "Deposit given back",
}

// CustomerStatement is the customer's account from one day to another in
// the company's timezone: the balance brought forward, what moved it (with
// the running balance) and the closing balance aged by days past due. The
// balances are the open-items balances on those days, so the statement
// agrees with the customer's balance and the aging report; a realized
// exchange difference shows as its own line.
func (s *DefaultService) CustomerStatement(ctx context.Context, customerID, from, to string) (*plugincaps.FinanceCustomerStatement, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	customerID = strings.TrimSpace(customerID)
	if customerID == "" {
		return nil, apperr.Validation("customer_id is required")
	}
	customer, err := s.Repo().Get(ctx, "Customer", customerID)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if customer == nil || crud.Stringify(customer["company_id"]) != resolved.CompanyID {
		return nil, apperr.NotFound("Customer", customerID)
	}
	loc := s.companyLocation(ctx, resolved.CompanyID)
	now := time.Now().In(loc)
	parseDay := func(raw string, fallback time.Time) (time.Time, error) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return time.Date(fallback.Year(), fallback.Month(), fallback.Day(), 0, 0, 0, 0, time.UTC), nil
		}
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			return time.Time{}, apperr.Validation("from and to must be YYYY-MM-DD dates")
		}
		return d, nil
	}
	toDay, err := parseDay(to, now)
	if err != nil {
		return nil, err
	}
	fromDay, err := parseDay(from, toDay.AddDate(0, 0, -statementDefaultDays))
	if err != nil {
		return nil, err
	}
	if fromDay.After(toDay) {
		return nil, apperr.Validation("the statement must start on or before its end")
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	d := money.Decimals(base)
	round := func(v float64) float64 { return money.Round(v, d) }

	openingItems, err := s.customerOpenItems(ctx, resolved, customerID, fromDay.AddDate(0, 0, -1).Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	closingItems, err := s.customerOpenItems(ctx, resolved, customerID, toDay.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	returnIDs, err := s.financeRepo.CustomerStatementReturnIDs(ctx, resolved.TenantID, resolved.CompanyID, customerID)
	if err != nil {
		return nil, err
	}
	returnNumbers, err := s.statementReturnNumbers(ctx, resolved.TenantID, returnIDs)
	if err != nil {
		return nil, err
	}
	moves, err := s.financeRepo.CustomerStatementLines(ctx, resolved.TenantID, resolved.CompanyID, customerID, fromDay, toDay, loc.String(), returnNumbers)
	if err != nil {
		return nil, err
	}

	addresses, err := pluginkit.InvoiceAddresses(ctx, s.deps.Registry, customerID, crud.Stringify(customer["email"]))
	if err != nil {
		return nil, err
	}
	out := &plugincaps.FinanceCustomerStatement{
		CustomerID:    customerID,
		CustomerName:  crud.Stringify(customer["full_name"]),
		CustomerEmail: strings.Join(addresses, ", "),
		Currency:      base,
		Decimals:      d,
		From:          fromDay.Format(time.DateOnly),
		To:            toDay.Format(time.DateOnly),
		Lines:         []plugincaps.FinanceStatementLine{},
	}
	if company, err := s.Repo().Get(ctx, "Company", resolved.CompanyID); err == nil && company != nil {
		out.CompanyName = crud.Stringify(company["name"])
	}
	for _, it := range openingItems {
		out.OpeningBalance += it.Amount
	}
	out.OpeningBalance = round(out.OpeningBalance)
	balance := out.OpeningBalance
	add := func(line plugincaps.FinanceStatementLine, amount float64) {
		amount = round(amount)
		if amount >= 0 {
			line.Debit = amount
		} else {
			line.Credit = -amount
		}
		balance = round(balance + amount)
		line.Balance = balance
		out.TotalDebit = round(out.TotalDebit + line.Debit)
		out.TotalCredit = round(out.TotalCredit + line.Credit)
		out.Lines = append(out.Lines, line)
	}
	for _, m := range moves {
		line := plugincaps.FinanceStatementLine{
			Date: m.Day.Format(time.DateOnly), Kind: m.Kind, ID: m.ID, Number: m.Number,
			Description: statementKindLabels[m.Kind],
		}
		if !m.DueDay.IsZero() && (m.Kind == "invoice" || m.Kind == "sale") && !m.DueDay.Equal(m.Day) {
			line.DueDate = m.DueDay.Format(time.DateOnly)
		}
		add(line, m.Amount)
	}
	var closing float64
	for _, it := range closingItems {
		closing += it.Amount
	}
	closing = round(closing)
	if diff := round(closing - balance); diff != 0 {
		add(plugincaps.FinanceStatementLine{Date: out.To, Kind: "adjustment", Description: "Exchange differences"}, diff)
	}
	out.ClosingBalance = closing
	out.Aging = ageStatementItems(closingItems, toDay, round)
	return out, nil
}

// customerOpenItems are the customer's receivable open items at the end of a
// day.
func (s *DefaultService) customerOpenItems(ctx context.Context, resolved tenant.ResolvedScope, customerID, day string) ([]types.OpenItemRow, error) {
	asOf, err := s.asOfEndOfDay(ctx, resolved.CompanyID, day)
	if err != nil {
		return nil, err
	}
	// The customer's items only: the company's whole receivable list was
	// read twice per statement (opening and closing) and filtered here.
	return s.financeRepo.PartyOpenItems(ctx, resolved.TenantID, resolved.CompanyID, types.SideReceivable, customerID, asOf)
}

// ageStatementItems buckets what is open at the statement's end by days past
// due on that day. Unapplied credits (payments, credit notes) count against
// the current bucket.
func ageStatementItems(items []types.OpenItemRow, asOf time.Time, round func(float64) float64) plugincaps.FinanceStatementAging {
	var a plugincaps.FinanceStatementAging
	for _, it := range items {
		if it.Amount < 0 {
			a.Current += it.Amount
			continue
		}
		due := it.DueDate.UTC()
		dueDay := time.Date(due.Year(), due.Month(), due.Day(), 0, 0, 0, 0, time.UTC)
		days := int(asOf.Sub(dueDay).Hours() / 24)
		switch {
		case days <= 0:
			a.Current += it.Amount
		case days <= 30:
			a.Days1To30 += it.Amount
		case days <= 60:
			a.Days31To60 += it.Amount
		case days <= 90:
			a.Days61To90 += it.Amount
		default:
			a.Over90 += it.Amount
		}
	}
	a.Current, a.Days1To30, a.Days31To60, a.Days61To90, a.Over90 =
		round(a.Current), round(a.Days1To30), round(a.Days31To60), round(a.Days61To90), round(a.Over90)
	return a
}

// statementReturnNumbers asks the sales module, which owns the returns, for
// the numbers of the returns credited on the statement. Without sales the
// return moves are listed unnumbered.
func (s *DefaultService) statementReturnNumbers(ctx context.Context, tenantID string, returnIDs []string) (map[string]string, error) {
	if len(returnIDs) == 0 || s.deps.Registry == nil {
		return map[string]string{}, nil
	}
	sales, err := pluginkit.NewPort(s.deps.Registry, pluginkit.SalesReportingCapability).Resolve(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	return sales.ReturnNumbers(ctx, tenantID, returnIDs)
}
