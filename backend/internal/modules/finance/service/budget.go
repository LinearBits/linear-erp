package service

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"math"
	"sort"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// budgetOverageLogicKey is the rule by which a company decides what happens to
// a document that uses up a budget. The Budgeting app evaluates it.
const budgetOverageLogicKey = "budgeting.overage_policy"

// checkBudget runs the budgeting check for a document. Over budget returns
// warnings, or an error when the company enforces "block" or its budget rule
// holds the document back.
func (s *DefaultService) checkBudget(ctx context.Context, req plugincaps.BudgetCheckRequest) ([]string, error) {
	res, err := s.askBudget(ctx, req)
	if err != nil {
		return nil, err
	}
	return res.Warnings, nil
}

// askBudget is the budgeting check's whole answer. With the Budgeting app off
// for the company there are no budgets to check against.
func (s *DefaultService) askBudget(ctx context.Context, req plugincaps.BudgetCheckRequest) (plugincaps.BudgetCheckResult, error) {
	res, err := s.budgeting.CheckBudget(ctx, req)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return plugincaps.BudgetCheckResult{}, nil
	}
	return res, err
}

// budgetWarningsField is the raw_payload key a document keeps its budget
// warnings under, as purchase orders do: one approved in the Approvals inbox
// has no caller to hand them to, and whoever opens it later still reads them.
const budgetWarningsField = "budget_warnings"

// payloadAfterChecks is a document's raw_payload with the rules that decided on
// it and the warnings of its budget check, which take the place of an earlier
// check's. ok is false when that changes nothing.
func payloadAfterChecks(raw any, decisions []logicinvoke.Decision, warnings []string) (map[string]any, bool) {
	payload, changed := logicinvoke.PayloadWithDecisions(raw, decisions)
	if !changed {
		stored, _ := conv.JSONObject(raw)
		payload = maps.Clone(stored)
	}
	if len(warnings) > 0 {
		if payload == nil {
			payload = map[string]any{}
		}
		payload[budgetWarningsField] = warnings
		return payload, true
	}
	if _, warned := payload[budgetWarningsField]; warned {
		delete(payload, budgetWarningsField)
		return payload, true
	}
	return payload, changed
}

// purchaseInvoiceBudgetRequests charges what a bill spends to the accounts its
// lines are booked to: their share of the bill's net value that is neither
// goods received into stock (the order was checked when approved, the goods
// reached the ledger when received) nor landed costs already allocated into
// stock. A receipt's bill is checked for its freight-like extras too.
func (s *DefaultService) purchaseInvoiceBudgetRequests(
	ctx context.Context,
	tenantID, companyID, invoiceID string,
	raw map[string]any,
	date time.Time,
	net float64,
) ([]plugincaps.BudgetCheckRequest, error) {
	if net <= 0 {
		return nil, nil
	}
	stockless, err := s.stocklessBillProducts(ctx, raw["items"])
	if err != nil {
		return nil, err
	}
	lines, err := billLinesFromItems(raw["items"], documentFX{}, stockless)
	if err != nil {
		return nil, err
	}
	forReceivedGoods := crud.Stringify(raw["goods_receipt_id"]) != "" || crud.Stringify(raw["purchase_order_id"]) != ""
	spent := expensedLines(lines, forReceivedGoods)
	var all, expensed float64
	for _, l := range lines {
		all += l.Value
	}
	for _, l := range spent {
		expensed += l.Value
	}
	amount := net
	if all > 0 {
		amount = net * math.Min(1, math.Max(0, expensed/all))
	} else if forReceivedGoods {
		amount = 0
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.Repo(), companyID)
	if err != nil {
		return nil, err
	}
	if amount = money.Round(amount, decimals); amount <= 0 {
		return nil, nil
	}
	var out []plugincaps.BudgetCheckRequest
	byAccount := map[string]int{}
	for _, coded := range codedAmounts(spent, amount, decimals) {
		account := coded.AccountID
		if coded.Asset != nil {
			account = s.budgetAccount(ctx, tenantID, companyID, fixedAssetSymbol)
		} else if account == "" {
			account = s.budgetAccount(ctx, tenantID, companyID, expenseAccountSymbol)
		}
		if at, ok := byAccount[account]; ok {
			out[at].Amount = money.Round(out[at].Amount+coded.Amount, decimals)
			continue
		}
		byAccount[account] = len(out)
		out = append(out, plugincaps.BudgetCheckRequest{
			TenantID:     tenantID,
			CompanyID:    companyID,
			DocumentType: plugincaps.BudgetDocPurchaseInvoice,
			DocumentID:   invoiceID,
			AccountID:    account,
			Date:         date,
			Amount:       coded.Amount,
		})
	}
	// The same order for every bill: a check locks its account's budget.
	sort.Slice(out, func(i, j int) bool { return out[i].AccountID < out[j].AccountID })
	return out, nil
}

// Posting symbols of expenses: an approved expense claim, a petty cash
// payment and a supplier bill for goods or services not received into stock
// are booked to the general expense account; an expense claim is owed to the
// employee until it is reimbursed.
const (
	expenseAccountSymbol = "general_expense"
	expensePayableSymbol = "employee_payable"
)

// expenseBudgetRequest charges an approved expense to the expense account its
// accrual posts to: its category's account, else the general expense account.
func (s *DefaultService) expenseBudgetRequest(ctx context.Context, tenantID, companyID, expenseID string, expense map[string]any) plugincaps.BudgetCheckRequest {
	account := s.expenseDebitLine(ctx, tenantID, companyID, expense, 0, "").AccountID
	if account == "" {
		account = s.budgetAccount(ctx, tenantID, companyID, expenseAccountSymbol)
	}
	return plugincaps.BudgetCheckRequest{
		TenantID:     tenantID,
		CompanyID:    companyID,
		DocumentType: plugincaps.BudgetDocExpense,
		DocumentID:   expenseID,
		AccountID:    account,
		Date:         s.expenseAccountingDay(ctx, companyID, expense),
		Amount:       expenseAmount(expense) - expenseTax(expense),
	}
}

// budgetAccount is the account a budget check is made against: the posting
// account of symbol, or none when the profile lacks it (the posting itself
// then refuses).
func (s *DefaultService) budgetAccount(ctx context.Context, tenantID, companyID, symbol string) string {
	id, err := s.postingAccount(ctx, tenantID, companyID, symbol)
	if err != nil {
		if !apperr.IsBadRequest(err) {
			logging.InfraEvent(ctx, slog.LevelWarn, "finance.budget.resolve_posting_account_failed",
				logging.ErrorAttr(err),
				slog.String("symbol", symbol),
			)
		}
		return ""
	}
	return id
}
