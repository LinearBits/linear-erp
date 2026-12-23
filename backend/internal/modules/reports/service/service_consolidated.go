package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// maxConsolidatedCompanies caps the companies of one tenant that are read.
const maxConsolidatedCompanies = 100

// readableCompany is a company whose books the caller may read, with the
// context that reads them.
type readableCompany struct {
	types.ConsolidatedCompany
	ctx context.Context
}

// GetConsolidatedStatements adds the books of several companies up. Each is
// read with the caller's own roles there: a company whose financial statements
// they could not open by switching to it is refused, never left out quietly.
// Another currency is turned into the active company's at one rate for every
// line, so each company's trial balance still balances. What the companies owe
// and sold each other is taken out as far as both say so (eliminate).
func (s *DefaultReportService) GetConsolidatedStatements(ctx context.Context, req types.ConsolidatedStatementsRequest) (*types.ConsolidatedStatementsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetConsolidatedStatements")
	defer span.End()
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	_, resolved, err := s.buildScopeFilters(ctx, types.ReportRequest{DateFrom: req.DateFrom, DateTo: req.DateTo})
	if err != nil {
		return nil, err
	}
	companies, unreadable, err := s.readableCompanies(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	out := &types.ConsolidatedStatementsResponse{
		Companies: []types.ConsolidatedCompany{}, Unreadable: unreadable, MissingRates: []string{},
		TrialBalance: []types.ConsolidatedLine{}, ProfitLoss: []types.ProfitLossResponse{}, Mismatches: []types.ConsolidatedMismatch{},
		DateFrom: req.DateFrom, DateTo: req.DateTo,
	}
	for _, id := range req.CompanyIDs {
		if !slices.ContainsFunc(companies, func(c readableCompany) bool { return c.ID == id }) {
			return nil, apperr.Forbidden("you cannot read the financial statements of every company you chose")
		}
	}
	for _, c := range companies {
		if c.ID == resolved.CompanyID {
			out.Currency = c.Currency
		}
	}
	if err := s.setRates(ctx, resolved.TenantID, resolved.CompanyID, companies, req, out); err != nil {
		return nil, err
	}
	for _, c := range companies {
		out.Companies = append(out.Companies, c.ConsolidatedCompany)
	}
	if len(out.MissingRates) > 0 {
		return out, nil
	}
	var rows [][]plugincaps.FinanceLedgerAggregateRow
	var books []companyBooks
	for _, c := range companies {
		if !c.Included {
			continue
		}
		ledger, err := s.financeLookup.AggregateLedgers(c.ctx, resolved.TenantID, c.ID, req.DateFrom, req.DateTo)
		if err != nil {
			return nil, logging.LogAndReturn(ctx, "reports.consolidated.ledger_failed", fmt.Errorf("aggregate the ledger of company %s: %w", c.ID, err))
		}
		for i := range ledger {
			ledger[i].Debit *= c.Rate
			ledger[i].Credit *= c.Rate
		}
		rows = append(rows, ledger)
		about, err := s.financeLookup.IntercompanyLedger(c.ctx, resolved.TenantID, c.ID, req.DateFrom, req.DateTo)
		if err != nil {
			return nil, logging.LogAndReturn(ctx, "reports.consolidated.intercompany_failed", fmt.Errorf("read what company %s holds about the others: %w", c.ID, err))
		}
		books = append(books, companyBooks{id: c.ID, rate: c.Rate, about: about})
	}
	consolidate(rows, eliminate(books, out), out)
	return out, nil
}

// readableCompanies are the tenant's companies whose statements the caller may
// read, the active one first, and how many there are besides.
func (s *DefaultReportService) readableCompanies(ctx context.Context, tenantID, activeID string) ([]readableCompany, int, error) {
	acting, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.CompanyActingCapability)
	if err != nil {
		return nil, 0, err
	}
	rows, _, err := s.repo.List(ctx, "Company", map[string]any{"tenant_id": tenantID, "deleted_at": nil, "__skip_total": true}, maxConsolidatedCompanies, 0)
	if err != nil {
		return nil, 0, logging.LogAndReturn(ctx, "reports.consolidated.companies_failed", fmt.Errorf("list companies: %w", err))
	}
	var companies []readableCompany
	unreadable := 0
	for _, row := range rows {
		company := readableCompany{ConsolidatedCompany: types.ConsolidatedCompany{
			ID: crud.Stringify(row["id"]), Name: crud.Stringify(row["name"]), Currency: strings.ToUpper(strings.TrimSpace(crud.Stringify(row["currency"]))),
		}, ctx: ctx}
		if active, set := row["is_active"].(bool); company.ID == "" || crud.Stringify(row["tenant_id"]) != tenantID || (set && !active) {
			continue
		}
		if company.ID != activeID {
			allowed := false
			if ok {
				company.ctx, allowed = acting.ActInCompany(ctx, company.ID)
			}
			if !allowed || s.authz == nil || s.authz.CheckPermission(plugincaps.WithSilentPermissionCheck(company.ctx), "journalentry", plugincaps.ActionView) != nil || s.requireCompanyWideScope(company.ctx) != nil {
				unreadable++
				continue
			}
		}
		companies = append(companies, company)
	}
	sort.SliceStable(companies, func(i, j int) bool {
		if (companies[i].ID == activeID) != (companies[j].ID == activeID) {
			return companies[i].ID == activeID
		}
		return companies[i].Name < companies[j].Name
	})
	return companies, unreadable, nil
}

// setRates marks the companies asked for and gives each its rate: the caller's
// own, else the active company's on the last day of the period.
func (s *DefaultReportService) setRates(ctx context.Context, tenantID, activeID string, companies []readableCompany, req types.ConsolidatedStatementsRequest, out *types.ConsolidatedStatementsResponse) error {
	today := calendarDay(time.Now(), s.companyLocation(ctx, activeID))
	day := today
	if to, _, err := parseReportDate(req.DateTo); err == nil && to.Before(today) {
		day = to
	}
	for i := range companies {
		c := &companies[i]
		c.Included = len(req.CompanyIDs) == 0 || slices.Contains(req.CompanyIDs, c.ID)
		if c.Currency == out.Currency {
			c.Rate = 1
			continue
		}
		if own, ok := req.Rates[c.Currency]; ok {
			if !(own > 0) || math.IsInf(own, 0) {
				return apperr.Validation("the rate of " + c.Currency + " must be above zero")
			}
			c.Rate = own
			continue
		}
		rate, rateDay, found, err := s.financeLookup.ExchangeRateOn(ctx, tenantID, activeID, c.Currency, out.Currency, day)
		if err != nil {
			return logging.LogAndReturn(ctx, "reports.consolidated.rate_failed", fmt.Errorf("exchange rate of %s: %w", c.Currency, err))
		}
		if found {
			c.Rate, c.RateDay = rate, rateDay.Format(time.DateOnly)
		} else if c.Included && !slices.Contains(out.MissingRates, c.Currency) {
			out.MissingRates = append(out.MissingRates, c.Currency)
		}
	}
	return nil
}

// consolidate fills the statements from each company's ledger and from what is
// taken out between them. Accounts of the same type, code and name are one
// line; a code two companies use for different things stays two.
func consolidate(companies [][]plugincaps.FinanceLedgerAggregateRow, eliminated []types.StatementAccount, out *types.ConsolidatedStatementsResponse) {
	key := func(a types.StatementAccount) string {
		return a.AccountType + "|" + strings.ToLower(strings.TrimSpace(a.AccountCode)) + "|" + strings.ToLower(strings.TrimSpace(a.AccountName))
	}
	at := map[string]int{}
	var total []types.StatementAccount
	add := func(a types.StatementAccount) *types.ConsolidatedLine {
		line, ok := at[key(a)]
		if !ok {
			line = len(total)
			at[key(a)] = line
			total = append(total, types.StatementAccount{AccountCode: a.AccountCode, AccountName: a.AccountName, AccountType: a.AccountType, AccountSubtype: a.AccountSubtype})
			out.TrialBalance = append(out.TrialBalance, types.ConsolidatedLine{Code: a.AccountCode, Name: a.AccountName, Type: a.AccountType, Amounts: make([]float64, len(companies))})
		}
		total[line].Debit += a.Debit
		total[line].Credit += a.Credit
		total[line].Balance += a.Balance
		out.TrialBalance[line].Total += a.Debit - a.Credit
		return &out.TrialBalance[line]
	}
	for i, rows := range companies {
		accounts := statementAccounts(rows)
		statement := buildProfitLoss(accounts)
		roundStatementAmounts(&statement)
		out.ProfitLoss = append(out.ProfitLoss, statement)
		for _, a := range accounts {
			add(a).Amounts[i] += a.Debit - a.Credit
		}
	}
	for _, a := range eliminated {
		add(a).Elimination += a.Debit - a.Credit
	}
	out.EliminationProfitLoss = buildProfitLoss(eliminated)
	roundStatementAmounts(&out.EliminationProfitLoss)
	out.TotalProfitLoss = buildProfitLoss(total)
	roundStatementAmounts(&out.TotalProfitLoss)
	// The totals count every line, the ones too small to show among them, so
	// both sides come to the same.
	for _, line := range out.TrialBalance {
		out.TotalDebit += max(line.Total, 0)
		out.TotalCredit += max(-line.Total, 0)
	}
	roundStatementAmounts(&out.TotalDebit)
	roundStatementAmounts(&out.TotalCredit)
	out.TrialBalance = slices.DeleteFunc(out.TrialBalance, func(line types.ConsolidatedLine) bool {
		return round2(line.Elimination) == 0 && !slices.ContainsFunc(line.Amounts, func(v float64) bool { return round2(v) != 0 })
	})
	sort.SliceStable(out.TrialBalance, func(i, j int) bool {
		a, b := out.TrialBalance[i], out.TrialBalance[j]
		switch {
		case (a.Code == "") != (b.Code == ""):
			return b.Code == ""
		case a.Code != b.Code:
			return a.Code < b.Code
		}
		return a.Name < b.Name
	})
	roundStatementAmounts(&out.TrialBalance)
}
