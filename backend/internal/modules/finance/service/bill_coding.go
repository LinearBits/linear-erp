package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A supplier bill line for something never received into stock says where its
// cost goes: an expense category or an account, or a fixed asset it buys. A
// line that says nothing is a general expense.

const fixedAssetSymbol = "fixed_asset"

// codeBillLines validates where a supplier document's lines are booked and
// stamps the account each one names. A line of any other document books
// nowhere of its own.
func (s *DefaultService) codeBillLines(ctx context.Context, resolved tenant.ResolvedScope, kind invoicekind.Kind, creditedID string, rawItems any, lines []invoiceLine) error {
	if !kind.IsPurchase() {
		for i := range lines {
			l := &lines[i]
			l.TaxRate, l.AccountID, l.AccountName, l.ExpenseCategory = nil, "", "", ""
			l.FixedAsset, l.AssetCategory, l.AssetID, l.CostCenterID = false, "", "", ""
		}
		return nil
	}
	credited, err := s.creditedBillCoding(ctx, resolved, creditedID, lines)
	if err != nil {
		return err
	}
	var stockless map[string]bool
	accounts := map[string]string{}
	assets := map[string]bool{}
	chosen := make([]string, 0, len(lines))
	for i := range lines {
		if !credited[i] {
			lines[i].CostCenterID = strings.TrimSpace(lines[i].CostCenterID)
			chosen = append(chosen, lines[i].CostCenterID)
		}
	}
	if err := s.checkCostCenters(ctx, resolved.TenantID, resolved.CompanyID, chosen...); err != nil {
		return err
	}
	for i := range lines {
		if credited[i] {
			continue
		}
		l := &lines[i]
		l.AccountID, l.ExpenseCategory = strings.TrimSpace(l.AccountID), strings.TrimSpace(l.ExpenseCategory)
		l.AssetCategory, l.AssetID = strings.TrimSpace(l.AssetCategory), strings.TrimSpace(l.AssetID)
		l.AccountName = ""
		if r := l.TaxRate; r != nil && !(*r >= 0 && *r <= 100) {
			return billLineError(i, "the tax rate must be between 0 and 100")
		}
		if !l.FixedAsset {
			l.AssetCategory, l.AssetID = "", ""
		}
		if l.AccountID == "" && l.ExpenseCategory == "" && !l.FixedAsset {
			continue
		}
		if l.ProductID != "" {
			if stockless == nil {
				var err error
				if stockless, err = s.stocklessBillProducts(ctx, rawItems); err != nil {
					return err
				}
			}
			if !stockless[l.ProductID] {
				return billLineError(i, "a product kept in stock is booked to inventory when it is received, not to an account chosen on the bill")
			}
		}
		switch {
		case l.LandedCost:
			return billLineError(i, "a landed cost is booked to the landed cost account; remove the account or clear landed cost")
		case l.FixedAsset && kind == invoicekind.PurchaseCredit:
			return billLineError(i, "credit the bill line that bought the fixed asset")
		case l.FixedAsset:
			if l.AccountID != "" || l.ExpenseCategory != "" {
				return billLineError(i, "a fixed asset is booked to the fixed assets account; remove the other account")
			}
			if l.AssetID != "" {
				if assets[l.AssetID] {
					return billLineError(i, "two lines buy the same fixed asset")
				}
				assets[l.AssetID] = true
				if _, err := s.draftAsset(ctx, resolved, l.AssetID, false); err != nil {
					return err
				}
			}
			continue
		case l.ExpenseCategory != "":
			// The category picks the account, as on an expense: without one of
			// its own it is a general expense.
			l.AccountID = s.expenseCategoryAccount(ctx, resolved.TenantID, resolved.CompanyID, l.ExpenseCategory)
			if l.AccountID == "" {
				continue
			}
		}
		name, known := accounts[l.AccountID]
		if !known {
			var err error
			if name, err = s.billLineAccount(ctx, resolved, l.AccountID); err != nil {
				return err
			}
			accounts[l.AccountID] = name
		}
		l.AccountName = name
	}
	return nil
}

func billLineError(index int, message string) error {
	return apperr.Validation(fmt.Sprintf("line %d: %s", index+1, message))
}

// billLineAccount is the name of the account a bill line may be booked to: an
// active expense, asset or liability account of the company that no automatic
// posting keeps in step with its documents (payables, inventory, bank...).
func (s *DefaultService) billLineAccount(ctx context.Context, resolved tenant.ResolvedScope, id string) (string, error) {
	account, err := s.Repo().Get(ctx, "Account", id)
	if err != nil && !apperr.IsNotFound(err) {
		return "", fmt.Errorf("load bill line account: %w", err)
	}
	if account == nil || !rowInScope(account, resolved.TenantID, resolved.CompanyID) || crud.ToBool(account["archived"]) {
		return "", apperr.Validation(fmt.Sprintf("account %s does not exist", id))
	}
	name := strings.TrimSpace(crud.Stringify(account["account_code"]) + " " + crud.Stringify(account["account_name"]))
	if !accountActive(account) {
		return "", apperr.Validation(fmt.Sprintf("account %s is inactive", name))
	}
	switch strings.ToLower(crud.Stringify(account["account_type"])) {
	case "expense":
		return name, nil
	case "asset", "liability":
		if strings.EqualFold(crud.Stringify(account["account_subtype"]), "cash") {
			return "", apperr.Validation(fmt.Sprintf("account %s holds cash; a bill line cannot be booked to it", name))
		}
		posting, err := s.accountInPostingProfile(ctx, account)
		if err != nil {
			return "", err
		}
		if posting == "" {
			return name, nil
		}
		if posting == postingSymbolIndex[fixedAssetSymbol].Label {
			return "", apperr.Validation("mark the line as a fixed asset instead of booking it to " + name)
		}
		return "", apperr.Validation(fmt.Sprintf("account %s is kept by its documents (%s); a bill line cannot be booked to it", name, posting))
	}
	return "", apperr.Validation(fmt.Sprintf("a bill line is booked to an expense, asset or liability account, not %s", name))
}

// codedAmount is what a bill books to one account in one cost center ("" is
// the bill's own), or for one fixed asset: Asset is the bill line that buys it,
// nil for an expense.
type codedAmount struct {
	AccountID    string
	CostCenterID string
	Asset        *billLine
	Amount       float64
}

// codedAmounts splits amount, the part of a bill that is expensed or
// capitalised, over where its lines are booked, in proportion to their value.
// It splits in minor units, so the parts add up to amount. A bill without
// such lines is a general expense.
func codedAmounts(lines []billLine, amount float64, decimals int) []codedAmount {
	var out []codedAmount
	var values []float64
	var all float64
	booked := map[codedAmount]int{}
	for i := range lines {
		l := &lines[i]
		if l.Value <= 0 {
			continue
		}
		all += l.Value
		if l.FixedAsset {
			out, values = append(out, codedAmount{Asset: l, CostCenterID: l.CostCenterID}), append(values, l.Value)
			continue
		}
		place := codedAmount{AccountID: l.AccountID, CostCenterID: l.CostCenterID}
		at, ok := booked[place]
		if !ok {
			at = len(out)
			booked[place] = at
			out, values = append(out, place), append(values, 0)
		}
		values[at] += l.Value
	}
	if len(out) == 0 {
		return []codedAmount{{Amount: amount}}
	}
	var before, split float64
	for i := range out {
		before += values[i]
		upTo := money.Round(amount*before/all, decimals)
		if i == len(out)-1 {
			upTo = amount
		}
		out[i].Amount = money.Round(upTo-split, decimals)
		split = upTo
	}
	return out
}

// expensedLines are the lines of a bill that are neither goods received into
// stock nor landed costs already allocated into it. Only a bill for received
// goods has lines for stock.
func expensedLines(lines []billLine, forReceivedGoods bool) []billLine {
	out := make([]billLine, 0, len(lines))
	for _, l := range lines {
		if !l.Landed && (!forReceivedGoods || strings.HasPrefix(l.Key, billLineWithoutProduct)) {
			out = append(out, l)
		}
	}
	return out
}

// codedLedgerLines debits amount to where the bill's lines are booked, and
// records in assets what each fixed asset line cost.
func (s *DefaultService) codedLedgerLines(
	ctx context.Context,
	tenantID, companyID, supplierID, note string,
	lines []billLine,
	amount float64,
	decimals int,
	assets *[]codedAmount,
) ([]types.TransactionLedger, error) {
	var out []types.TransactionLedger
	for _, coded := range codedAmounts(lines, amount, decimals) {
		if math.Abs(coded.Amount) < halfMinor(decimals) {
			continue
		}
		entry := types.TransactionLedger{
			BaseModel: types.BaseModel{TenantID: tenantID, CompanyID: companyID},
			AccountID: coded.AccountID, TransactionType: "debit",
			Debit: coded.Amount, Amount: coded.Amount, SupplierID: supplierID, Notes: note,
			CostCenterID: coded.CostCenterID,
		}
		switch {
		case coded.Asset != nil:
			account, err := s.postingAccount(ctx, tenantID, companyID, fixedAssetSymbol)
			if err != nil {
				return nil, err
			}
			entry.AccountID, entry.AccountType = account, fixedAssetSymbol
			entry.Notes = "Fixed asset " + coded.Asset.Name + ": " + note
			*assets = append(*assets, coded)
		case coded.AccountID == "":
			account, err := s.postingAccount(ctx, tenantID, companyID, expenseAccountSymbol)
			if err != nil {
				return nil, err
			}
			entry.AccountID, entry.AccountType = account, expenseAccountSymbol
		}
		out = append(out, entry)
	}
	return out, nil
}

// billLineCoding reads a stored bill line's coding.
func billLineCoding(l *billLine, index int, row map[string]any) {
	l.Index = index
	l.Name = firstNonEmptyString(crud.Stringify(row["description"]), crud.Stringify(row["product_name"]))
	l.CostCenterID = crud.Stringify(row["cost_center_id"])
	if l.FixedAsset = conv.ToBool(row["fixed_asset"]); l.FixedAsset {
		l.AssetID = crud.Stringify(row["asset_id"])
		l.CreditedLine = int(conv.ToFloat64(row["credited_invoice_line"]))
		l.AssetCategory = crud.Stringify(row["asset_category"])
		return
	}
	l.AccountID = crud.Stringify(row["account_id"])
}
