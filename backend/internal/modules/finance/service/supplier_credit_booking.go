package service

import (
	"context"
	"fmt"
	"math"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// creditedBillCoding books a supplier credit note's lines where the bill
// lines they name are booked. Its lines that name none keep their own coding.
func (s *DefaultService) creditedBillCoding(ctx context.Context, resolved tenant.ResolvedScope, creditedID string, lines []invoiceLine) (named map[int]bool, err error) {
	named = map[int]bool{}
	var bill []invoiceLine
	for i := range lines {
		l := &lines[i]
		if l.CreditLine == nil {
			continue
		}
		if bill == nil {
			row, err := hookRow(s.Repo().Get(ctx, "Invoice", creditedID))
			if err != nil {
				return nil, fmt.Errorf("load credited bill: %w", err)
			}
			if row == nil || !rowInScope(row, resolved.TenantID, resolved.CompanyID) {
				return nil, apperr.Validation("the credited invoice was not found in this company")
			}
			bill = decodeCreditLines(row["items"])
		}
		if *l.CreditLine < 0 || *l.CreditLine >= len(bill) {
			return nil, billLineError(i, "the bill has no such line to credit")
		}
		from := bill[*l.CreditLine]
		l.TaxRate, l.LandedCost = from.TaxRate, from.LandedCost
		l.AccountID, l.AccountName, l.ExpenseCategory = from.AccountID, from.AccountName, from.ExpenseCategory
		l.FixedAsset, l.AssetCategory, l.AssetID = from.FixedAsset, from.AssetCategory, from.AssetID
		l.CostCenterID = from.CostCenterID
		named[i] = true
	}
	return named, nil
}

// adjustCreditedAssets moves the cost of the fixed assets a supplier credit
// note credits, in the transaction that posts (sign -1) or reverses (+1) it.
// A credit for all an asset cost takes it off the register.
func (s *DefaultService) adjustCreditedAssets(ctx context.Context, resolved tenant.ResolvedScope, note map[string]any, assets []codedAmount, sign float64) error {
	for _, a := range assets {
		rows, err := s.lockedAssets(ctx, resolved, map[string]any{
			"source_invoice_id": conv.AsString(note["credited_invoice_id"]), "source_invoice_line": a.Asset.CreditedLine,
		})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return apperr.Validation(a.Asset.Name + ": the fixed asset this bill bought was not found")
		}
		asset := rows[0]
		name, cost, value := crud.Stringify(asset["name"]), conv.ToFloat64(asset["purchase_cost"]), conv.ToFloat64(asset["current_value"])
		credited := lowerStatus(asset["status"]) == "disposed" && cost == 0
		if lowerStatus(asset["status"]) != "active" && !(sign > 0 && credited) {
			return apperr.Validation(fmt.Sprintf("fixed asset %s has been disposed of, so its cost cannot change", name))
		}
		cost, value = cost+sign*a.Amount, value+sign*a.Amount
		if value < -0.00005 {
			return apperr.Validation(fmt.Sprintf("fixed asset %s has depreciated below this credit: credit at most %s, or dispose of the asset", name, money.ExactText(conv.ToFloat64(asset["current_value"]))))
		}
		patch := map[string]any{"purchase_cost": math.Max(0, cost), "current_value": math.Max(0, value)}
		switch {
		case cost < 0.00005:
			patch["status"], patch["disposed_at"], patch["dispose_reason"] = "disposed", parseJournalDate(note["invoice_date"]), "Credited in full by the supplier"
		case credited:
			patch["status"], patch["disposed_at"], patch["dispose_reason"] = "active", nil, nil
		}
		id := crud.Stringify(asset["id"])
		adjusted, err := s.Repo().Update(ctx, "FixedAsset", id, patch)
		if err != nil {
			return fmt.Errorf("adjust credited fixed asset: %w", err)
		}
		announceCtx := ctx
		if sign > 0 {
			// The company's rules decided about cancelling the credit note.
			announceCtx = rulehooks.Settled(ctx)
		}
		if err := crud.PublishUpdated(announceCtx, "FixedAsset", id, asset, adjusted); err != nil {
			return err
		}
	}
	return nil
}

// restoreCreditedAssets gives the fixed assets a cancelled supplier credit
// note credited their cost back, as its posting worked it out.
func (s *DefaultService) restoreCreditedAssets(ctx context.Context, resolved tenant.ResolvedScope, note map[string]any) error {
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return err
	}
	fx, err := storedBillFX(note, base)
	if err != nil {
		return err
	}
	stockless, err := s.stocklessBillProducts(ctx, note["items"])
	if err != nil {
		return err
	}
	decimals := money.Decimals(base)
	net := fx.toBase(conv.ToFloat64(note["total"])) - fx.toBase(conv.ToFloat64(note["tax"]))
	spent, landed, err := s.spentBillLines(ctx, resolved.TenantID, resolved.CompanyID, invoicekind.PurchaseCredit, note["items"], fx, stockless, net, decimals)
	if err != nil {
		return err
	}
	var assets []codedAmount
	for _, coded := range codedAmounts(spent, money.Round(net-landed, decimals), decimals) {
		if coded.Asset != nil {
			assets = append(assets, coded)
		}
	}
	return s.adjustCreditedAssets(ctx, resolved, note, assets, 1)
}
