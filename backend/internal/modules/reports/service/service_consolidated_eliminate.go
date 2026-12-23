package service

import (
	"math"
	"sort"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// mirrored pairs what one company's books hold about another with what the
// other's hold about it.
var mirrored = []struct{ kind, class, mirror string }{
	{types.MismatchInvoices, plugincaps.IntercompanyReceivable, plugincaps.IntercompanyPayable},
	{types.MismatchSales, plugincaps.IntercompanySales, plugincaps.IntercompanyPurchases},
	{types.MismatchPaidFor, plugincaps.IntercompanyDueFrom, plugincaps.IntercompanyDueTo},
}

// The lines that take up what the companies' rates leave of a matched amount.
// On balances it is equity; on trade an expense, so the profit of the group
// stays the sum of its companies'.
var (
	balanceRateLine = plugincaps.FinanceLedgerAggregateRow{AccountName: "Exchange difference on balances between companies", AccountType: "equity"}
	tradeRateLine   = plugincaps.FinanceLedgerAggregateRow{AccountName: "Exchange difference on sales between companies", AccountType: "expense"}
)

// companyBooks is one company of the statements with what its ledger holds
// about the others, in its own currency.
type companyBooks struct {
	id    string
	rate  float64
	about []plugincaps.FinanceIntercompanyRow
}

// eliminate takes out what included companies owe and sold each other, as far
// as both say the same: the smaller of the two document amounts, account by
// account in proportion. What only one of them has stays in the statements and
// is listed. The accounts returned add up to nothing.
func eliminate(companies []companyBooks, out *types.ConsolidatedStatementsResponse) []types.StatementAccount {
	at := map[string]int{}
	for i, c := range companies {
		at[c.id] = i
	}
	type side struct {
		company, partner int
		class            string
		currency         string
	}
	held := map[side][]plugincaps.FinanceIntercompanyRow{}
	outside := map[[2]string]bool{}
	for i, c := range companies {
		for _, row := range c.about {
			partner, ok := at[row.PartnerCompanyID]
			if !ok {
				outside[[2]string{c.id, row.PartnerCompanyID}] = true
				continue
			}
			held[side{i, partner, row.Class, row.Currency}] = append(held[side{i, partner, row.Class, row.Currency}], row)
		}
	}
	out.OutsideLinks = len(outside)

	currencies := map[string]bool{}
	for s := range held {
		currencies[s.currency] = true
	}
	var accounts []types.StatementAccount
	var balanceDifference, tradeDifference float64
	take := func(company int, rows []plugincaps.FinanceIntercompanyRow, share float64) float64 {
		var sum float64
		for _, row := range rows {
			amount := row.Amount * companies[company].rate * share
			sum += amount
			accounts = append(accounts, statementEntry(row.Account, -amount))
		}
		return sum
	}
	for _, currency := range sortedKeys(currencies) {
		for i := range companies {
			for j := range companies {
				if i == j {
					continue
				}
				for _, m := range mirrored {
					ours, theirs := held[side{i, j, m.class, currency}], held[side{j, i, m.mirror, currency}]
					a, b := documentAmount(ours), -documentAmount(theirs)
					matched := 0.0
					if a*b > 0 {
						matched = math.Copysign(math.Min(math.Abs(a), math.Abs(b)), a)
					}
					if matched != 0 {
						left := take(i, ours, matched/a) + take(j, theirs, matched/b)
						if m.kind == types.MismatchSales {
							tradeDifference += left
						} else {
							balanceDifference += left
						}
					}
					if diff := a - b; math.Abs(diff) >= balanceTolerance {
						if m.kind == types.MismatchSales {
							a, b, diff = -a, -b, -diff
						}
						out.Mismatches = append(out.Mismatches, types.ConsolidatedMismatch{
							Kind: m.kind, CompanyID: companies[i].id, OtherCompanyID: companies[j].id, Currency: currency,
							Amount: round4(a), OtherAmount: round4(b), Difference: round4(diff),
						})
					}
				}
			}
		}
	}
	accounts = append(accounts, statementEntry(balanceRateLine, balanceDifference), statementEntry(tradeRateLine, tradeDifference))
	return accounts
}

func statementEntry(a plugincaps.FinanceLedgerAggregateRow, amount float64) types.StatementAccount {
	a.Debit, a.Credit = math.Max(amount, 0), math.Max(-amount, 0)
	if a.AccountID == "" {
		a.AccountID = a.AccountName
	}
	return statementAccounts([]plugincaps.FinanceLedgerAggregateRow{a})[0]
}

func documentAmount(rows []plugincaps.FinanceIntercompanyRow) float64 {
	var sum float64
	for _, row := range rows {
		sum += row.DocumentAmount
	}
	return sum
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
