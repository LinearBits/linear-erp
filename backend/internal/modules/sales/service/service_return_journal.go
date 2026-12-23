package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func returnJournalKey(returnID string) string { return "return:" + returnID }

// returnRefundTender is one tender a return pays back through.
type returnRefundTender struct {
	Method string  `json:"method"`
	Amount float64 `json:"amount"`
}

// returnCostLine is a restocked return line valued at the cost it left
// inventory at when it was sold.
type returnCostLine = saleCOGSLine

// returnJournalLines mirrors the POS sale journal for the returned share:
//
//	Dr service charge income for a service charge given back
//	Dr revenue for the rest of the refunded value before tax (the restocking fee stays revenue)
//	Dr tax payable for the refunded tax
//	Cr each refund tender's account (cash drawer, card clearing, receivable, ...)
//	Dr inventory / Cr COGS at the original cost for lines put back in stock
//
// Tenders are rounded to the sale currency's minor units (decimals) and
// revenue takes the rounding, as in the sale.
func returnJournalLines(number string, decimals int, tax, serviceCharge float64, tenders []returnRefundTender, restocked []returnCostLine) []plugincaps.JournalLine {
	desc := "POS return " + number
	var lines []plugincaps.JournalLine
	byAccount := map[string]float64{}
	var order []string
	var credits float64
	for _, t := range tenders {
		amount := money.Round(t.Amount, decimals)
		if amount <= 0 {
			continue
		}
		acct := saleTenderAccount(t.Method)
		if _, seen := byAccount[acct]; !seen {
			order = append(order, acct)
		}
		byAccount[acct] += amount
		credits += amount
	}
	credits = money.Round(credits, decimals)
	if credits > 0 {
		tax = math.Min(money.Round(math.Max(tax, 0), decimals), credits)
		serviceCharge = math.Min(money.Round(math.Max(serviceCharge, 0), decimals), money.Round(credits-tax, decimals))
		if serviceCharge > 0 {
			lines = append(lines, plugincaps.JournalLine{AccountID: saleAcctServiceCharge, Debit: serviceCharge, Description: desc + " (service charge)"})
		}
		if revenue := money.Round(credits-tax-serviceCharge, decimals); revenue > 0 {
			lines = append(lines, plugincaps.JournalLine{AccountID: saleAcctRevenue, Debit: revenue, Description: desc})
		}
		if tax > 0 {
			lines = append(lines, plugincaps.JournalLine{AccountID: saleAcctTaxPayable, Debit: tax, Description: desc + " (tax)"})
		}
		for _, acct := range order {
			lines = append(lines, plugincaps.JournalLine{AccountID: acct, Credit: money.Round(byAccount[acct], decimals), Description: desc})
		}
	}
	var cost float64
	for _, c := range restocked {
		if c.Quantity > 0 && c.UnitCost > 0 {
			cost += c.Quantity * c.UnitCost
		}
	}
	if cost = money.Round(cost, decimals); cost > 0 {
		lines = append(lines, inventoryCostLines(restocked, cost, decimals, true, desc+" (returned to stock)")...)
		lines = append(lines, plugincaps.JournalLine{AccountID: saleAcctCOGS, Credit: cost, Description: desc + " (returned to stock)"})
	}
	return lines
}

// returnedServiceCharge is what the return gives back of the sale's service
// charge, before tax: the sale booked it as income of its own.
func returnedServiceCharge(saleRow map[string]any, validated []plugincaps.ValidatedReturnItem) float64 {
	charges := map[string]bool{}
	for _, raw := range conv.ExtractItems(saleRow["items"]) {
		if m, ok := raw.(map[string]any); ok && conv.ToBool(m["is_service_charge"]) {
			charges[crud.Stringify(m["product_id"])] = true
		}
	}
	var net float64
	for _, v := range validated {
		if charges[v.ProductID] {
			net += v.Subtotal
		}
	}
	return net
}

// postReturnJournal posts the return's journal through finance's single
// posting path inside the caller's transaction, idempotent per return (dedupe
// key "return:<id>"). strict (a return made at the till now): when the
// ledger refuses it, the return is refused. Otherwise a refused journal, or
// one while finance is off, is kept by finance's journal request ledger, or
// the outbox, and the return still commits. Reports "posted", "queued" or
// "none".
func (s *DefaultService) postReturnJournal(
	ctx context.Context,
	companyID, returnID, number, saleID, registerID string,
	decimals int,
	tax, serviceCharge float64,
	tenders []returnRefundTender,
	restocked []returnCostLine,
	strict bool,
) (string, error) {
	lines := returnJournalLines(number, decimals, tax, serviceCharge, tenders, restocked)
	if len(lines) == 0 {
		return "none", nil
	}
	req := plugincaps.JournalEntryRequest{
		CompanyID:       companyID,
		Date:            companyFiscalDate(ctx, s.deps.CRUD, companyID),
		Description:     "POS return " + number,
		Lines:           lines,
		DedupeKey:       returnJournalKey(returnID),
		ReferenceType:   "return",
		ReferenceID:     returnID,
		ReferenceNumber: number,
		JournalType:     "return",
		// The branch the sale's income was booked to, else that of the till
		// that sold the goods.
		CostSource: plugincaps.CostSource{RegisterID: registerID, Follows: saleJournalKey(saleID)},
	}
	out, err := s.submitJournal(ctx, types.JournalSourceReturn, returnID, number, req, strict)
	if err != nil {
		return "", err
	}
	if !out.Posted {
		return "queued", nil
	}
	return "posted", nil
}

// returnRestockCosts uses the sold movements' quantity-weighted unit cost.
// Goods sold before they had a cost come back without one, as a void puts them
// back; a line no movement took out of stock fails the return.
func (s *DefaultService) returnRestockCosts(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID string,
	lines []returnCostLine,
) ([]returnCostLine, error) {
	if len(lines) == 0 {
		return nil, nil
	}
	rows, err := listAllRows(ctx, repo, "StockMovement", saleStockMovementFilters(tenantID, companyID, saleID))
	if err != nil {
		return nil, apperr.Wrap("load sale movement costs", err)
	}
	type saleMovementCost struct {
		quantity float64
		value    float64
		known    bool
		invalid  bool
	}
	movementCosts := map[string]saleMovementCost{}
	for _, row := range rows {
		if !strings.EqualFold(crud.Stringify(row["movement_type"]), "sale") && crud.Stringify(row["movement_type"]) != "" {
			continue
		}
		key := saleStockLineKey(crud.Stringify(row["product_id"]), crud.Stringify(row["product_variant_id"]))
		movement := movementCosts[key]
		qty, qtyOK := conv.AsFloat64(row["quantity"])
		cost, costOK := 0.0, true
		if row["unit_cost"] != nil {
			cost, costOK = conv.AsFloat64(row["unit_cost"])
			movement.known = true
		}
		if !qtyOK || qty >= 0 || !costOK || cost < 0 || math.IsInf(qty*cost, 0) {
			movement.invalid = true
		} else {
			movement.quantity -= qty
			movement.value -= qty * cost
			if math.IsInf(movement.quantity, 0) || math.IsInf(movement.value, 0) {
				movement.invalid = true
			}
		}
		movementCosts[key] = movement
	}
	out := make([]returnCostLine, 0, len(lines))
	for _, line := range lines {
		movement, found := movementCosts[saleStockLineKey(line.ProductID, line.VariantID)]
		if !found || movement.invalid || movement.quantity <= 0 {
			return nil, apperr.Validation(fmt.Sprintf("the sale has no cost for returned product %s", line.ProductID))
		}
		line.CostKnown = movement.known
		line.UnitCost = money.Round(movement.value/movement.quantity, money.MaxDecimals)
		out = append(out, line)
	}
	if err := classifyInventoryAccounts(ctx, repo, tenantID, companyID, out); err != nil {
		return nil, err
	}
	return out, nil
}
