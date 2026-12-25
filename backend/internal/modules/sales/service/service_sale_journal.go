package service

import (
	"context"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Symbolic accounts of the POS sale journal. Finance's post port resolves each
// through its alias list (account id, account code, then subtype/type/name).
const (
	saleAcctCash           = "cash"
	saleAcctCardClearing   = "card_clearing"
	saleAcctUndeposited    = "undeposited_funds"
	saleAcctBank           = "bank"
	saleAcctReceivable     = "accounts_receivable"
	saleAcctGiftCard       = "gift_card_liability"
	saleAcctCustomerCredit = "customer_credit_liability"
	saleAcctLoyalty        = "loyalty_expense"
	saleAcctRevenue        = "sales_revenue"
	saleAcctServiceCharge  = "service_charge_revenue"
	saleAcctTaxPayable     = "sales_tax_payable"
	saleAcctTipsPayable    = "tips_payable"
	saleAcctCOGS           = "cost_of_goods_sold"
	saleAcctInventory      = plugincaps.InventoryAccount
)

func saleJournalKey(saleID string) string     { return "sale:" + saleID }
func saleVoidJournalKey(saleID string) string { return "sale_void:" + saleID }

// saleTenderAccount is the account a resolved tender is debited to.
func saleTenderAccount(method string) string {
	if method == prepaidOrderTender {
		// The money came in when the guest paid and is owed until now: the sale
		// takes it off that, and puts nothing more into card clearing.
		return saleAcctCustomerCredit
	}
	switch tender.Classify(method) {
	case tender.Cash:
		return saleAcctCash
	case tender.Card:
		return saleAcctCardClearing
	case tender.Account:
		return saleAcctReceivable
	case tender.StoreCredit:
		// Store credit is owed to the customer (issued by returns/deposits);
		// spending it relieves that liability, it is never receivable.
		return saleAcctCustomerCredit
	case tender.GiftCard:
		return saleAcctGiftCard
	case tender.Loyalty:
		return saleAcctLoyalty
	case tender.Bank:
		return saleAcctBank
	}
	return saleAcctUndeposited
}

// saleCOGSLine is one sold stock line valued at its unit cost.
type saleCOGSLine struct {
	ProductID string
	VariantID string
	Quantity  float64
	UnitCost  float64
	// CostKnown is false for returned goods that were sold without a cost.
	CostKnown bool
	// Account is the inventory account the product is carried in (raw
	// materials, finished goods or inventory); empty means inventory.
	Account string
	// SerialNumbers are the units a returned line puts back, for its stock movement.
	SerialNumbers []string
	// Batches are the batch units a returned line puts back, for the same.
	Batches []plugincaps.StockBatch
	// WarehouseID is where a returned line goes back: the warehouse its sale
	// line left from; empty means the sale's warehouse.
	WarehouseID string
}

// inventoryCostLines books total on the inventory accounts of the costed
// lines (debit for stock coming back, credit for stock leaving).
func inventoryCostLines(lines []saleCOGSLine, total float64, decimals int, debit bool, desc string) []plugincaps.JournalLine {
	values := make([]plugincaps.ProductValue, 0, len(lines))
	accounts := make(map[string]string, len(lines))
	for _, c := range lines {
		if c.Quantity > 0 && c.UnitCost > 0 {
			values = append(values, plugincaps.ProductValue{ProductID: c.ProductID, Value: c.Quantity * c.UnitCost})
			if c.Account != "" {
				accounts[c.ProductID] = c.Account
			}
		}
	}
	return plugincaps.InventoryJournalLines(values, accounts, total, decimals, debit, desc)
}

// classifyInventoryAccounts sets each line's inventory account. The lookup
// runs in a savepoint. When it fails the sale fails with it: booking the
// cost against plain Inventory would leave the raw materials or finished
// goods account it came from overstated.
func classifyInventoryAccounts(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID string, lines []saleCOGSLine) error {
	if repo == nil || len(lines) == 0 {
		return nil
	}
	ids := make([]string, 0, len(lines))
	for _, l := range lines {
		ids = append(ids, l.ProductID)
	}
	var accounts map[string]string
	if err := withSavepoint(ctx, func(spCtx context.Context) error {
		var err error
		accounts, err = plugincaps.InventoryAccounts(spCtx, repo, tenantID, companyID, ids)
		return err
	}); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.journal.inventory_account_lookup_failed", "sales.service", "classify_inventory_accounts", err)
	}
	for i := range lines {
		lines[i].Account = accounts[lines[i].ProductID]
	}
	return nil
}

// saleJournalLines builds the balanced sale journal in the sale currency (the
// company base currency, see resolveSalePricing), every amount rounded to its
// minor units:
//
//	Dr each resolved tender's account (cash drawer, card clearing, AR, gift
//	   card liability, loyalty expense, ...), net of change
//	Cr tax payable per tax rule, Cr tips payable, Cr gift card liability for
//	   gift cards sold (their value is owed until redeemed, not revenue),
//	   Cr service charge income, Cr revenue (net of discounts; it takes the rounding so the entry
//	   balances)
//	Dr COGS / Cr inventory at cost for stocked lines with a known cost.
func saleJournalLines(p saleParams, cogs []saleCOGSLine) []plugincaps.JournalLine {
	desc := "POS sale " + p.InvoiceNumber
	var lines []plugincaps.JournalLine
	var debits float64
	byAccount := map[string]float64{}
	var order []string
	for _, t := range p.Tenders {
		amount := saleRound(p, t.Amount.InexactFloat64())
		if amount <= 0 {
			continue
		}
		acct := saleTenderAccount(t.Method)
		if _, seen := byAccount[acct]; !seen {
			order = append(order, acct)
		}
		byAccount[acct] += amount
		debits += amount
	}
	for _, acct := range order {
		lines = append(lines, plugincaps.JournalLine{AccountID: acct, Debit: saleRound(p, byAccount[acct]), Description: desc})
	}
	debits = saleRound(p, debits)
	if debits > 0 {
		credits := 0.0
		tip := saleRound(p, p.TipAmount.InexactFloat64())
		if tip > 0 {
			lines = append(lines, plugincaps.JournalLine{AccountID: saleAcctTipsPayable, Credit: tip, Description: desc + " (tip)"})
			credits += tip
		}
		for _, tl := range saleTaxByRule(p) {
			lines = append(lines, plugincaps.JournalLine{AccountID: saleAcctTaxPayable, Credit: tl.amount, Description: desc + tl.label})
			credits += tl.amount
		}
		if sold := saleGiftCardsSold(p); sold > 0 {
			lines = append(lines, plugincaps.JournalLine{AccountID: saleAcctGiftCard, Credit: sold, Description: desc + " (gift card sold)"})
			credits += sold
		}
		if charge := saleServiceChargeNet(p); charge > 0 {
			lines = append(lines, plugincaps.JournalLine{AccountID: saleAcctServiceCharge, Credit: charge, Description: desc + " (service charge)"})
			credits += charge
		}
		revenue := saleRound(p, debits-credits)
		switch {
		case revenue > 0:
			lines = append(lines, plugincaps.JournalLine{AccountID: saleAcctRevenue, Credit: revenue, Description: desc})
		case revenue < 0:
			lines = append(lines, plugincaps.JournalLine{AccountID: saleAcctRevenue, Debit: -revenue, Description: desc})
		}
	}
	var cost float64
	for _, c := range cogs {
		if c.Quantity > 0 && c.UnitCost > 0 {
			cost += c.Quantity * c.UnitCost
		}
	}
	if cost = saleRound(p, cost); cost > 0 {
		lines = append(lines, plugincaps.JournalLine{AccountID: saleAcctCOGS, Debit: cost, Description: desc + " (cost of goods sold)"})
		lines = append(lines, inventoryCostLines(cogs, cost, money.Decimals(p.Currency), false, desc+" (cost of goods sold)")...)
	}
	return lines
}

// isGiftCardProduct reports a catalog product that is a gift card.
func isGiftCardProduct(product *types.Product) bool {
	if product == nil {
		return false
	}
	switch strings.NewReplacer("-", "_", " ", "_").Replace(strings.ToLower(strings.TrimSpace(product.ProductType))) {
	case "gift_card", "giftcard", "gift_certificate":
		return true
	}
	return false
}

// saleGiftCardsSold is the value of the gift cards the sale sells: the net
// (after discount, before tax) of its gift-card product lines.
func saleGiftCardsSold(p saleParams) float64 {
	var sold float64
	for _, item := range p.Items {
		if item.Quantity <= 0 || !isGiftCardProduct(p.ProductByID[item.ProductID]) {
			continue
		}
		if net := item.LineTotal.InexactFloat64(); net > 0 {
			sold += net
		}
	}
	return saleRound(p, sold)
}

type saleTaxLine struct {
	label  string
	amount float64
}

// saleTaxByRule splits the sale tax per tax rule (the attribution
// reconcileSaleTotals recorded on each line); tax not attributed to a rule is
// one more line. Rounding differences stay with the unattributed line.
func saleTaxByRule(p saleParams) []saleTaxLine {
	total := saleMinor(p, p.Tax.InexactFloat64())
	if total <= 0 {
		return nil
	}
	byRule := map[string]int64{}
	for _, item := range p.Items {
		for _, t := range item.Taxes {
			byRule[t.RuleID] += saleMinor(p, t.Amount)
		}
	}
	rules := make([]string, 0, len(byRule))
	for rule := range byRule {
		rules = append(rules, rule)
	}
	sort.Strings(rules)
	var out []saleTaxLine
	var attributed int64
	for _, rule := range rules {
		amount := byRule[rule]
		if amount <= 0 || attributed+amount > total {
			continue
		}
		out = append(out, saleTaxLine{label: " (tax rule " + rule + ")", amount: saleFromMinor(p, amount)})
		attributed += amount
	}
	if rest := total - attributed; rest > 0 {
		out = append(out, saleTaxLine{label: " (tax)", amount: saleFromMinor(p, rest)})
	}
	return out
}

// saleCOGS values the sale's stocked lines at the unit cost recorded on the
// sale's stock movement, the value inventory took off the books (zero for
// stock that came in without a cost). A bundle costs what its parts did. Only a line with no movement (stock
// not kept by inventory) falls back to the variant's or product's current
// cost price. Lines of untracked products, services and products without a
// cost are left out.
func (s *DefaultService) saleCOGS(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) ([]saleCOGSLine, error) {
	movementCost := map[string]float64{}
	moved := map[string]bool{}
	if repo != nil && p.SaleID != "" {
		// In a savepoint: a failed read must not abort the sale transaction.
		var rows []map[string]any
		err := withSavepoint(ctx, func(spCtx context.Context) error {
			var listErr error
			rows, listErr = listAllRows(spCtx, repo, "StockMovement", saleStockMovementFilters(p.TenantID, p.CompanyID, p.SaleID))
			return listErr
		})
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "sales.journal.movement_cost_lookup_failed", "sales.service", "sale_cogs", err)
		}
		for _, row := range rows {
			key := saleStockLineKey(crud.Stringify(row["product_id"]), crud.Stringify(row["product_variant_id"]))
			moved[key] = true
			if c := math.Abs(conv.ToFloat64(row["unit_cost"])); c > 0 {
				movementCost[key] = c
			}
		}
	}
	isTrackedCOGSProduct := func(product *types.Product, qty float64) bool {
		if product == nil || qty <= 0 || !product.TrackInventory || isGiftCardProduct(product) {
			return false
		}
		switch strings.ToLower(strings.TrimSpace(product.ProductType)) {
		case "service", "non_inventory", "non-inventory", "digital", plugincaps.ProductTypeBundle:
			return false
		}
		return true
	}

	variantCost := map[string]float64{}
	if repo != nil {
		seenVariants := map[string]bool{}
		var variantIDs []any
		for _, item := range p.Items {
			product := p.ProductByID[item.ProductID]
			if !isTrackedCOGSProduct(product, item.Quantity) {
				continue
			}
			key := saleStockLineKey(item.ProductID, item.VariantID)
			if moved[key] || item.VariantID == "" || seenVariants[item.VariantID] {
				continue
			}
			seenVariants[item.VariantID] = true
			variantIDs = append(variantIDs, item.VariantID)
		}
		if len(variantIDs) > 0 {
			if err := withSavepoint(ctx, func(spCtx context.Context) error {
				for part := range slices.Chunk(variantIDs, pagination.InternalScanBatch) {
					rows, _, listErr := repo.List(spCtx, "ProductVariant", map[string]any{
						"id":                        map[string]any{"$in": part},
						"include_archived":          true,
						"include_archived_products": true,
						"__skip_total":              true,
					}, int32(len(part)), 0)
					if listErr != nil {
						return listErr
					}
					for _, variant := range rows {
						variantCost[crud.Stringify(variant["id"])] = conv.ToFloat64(variant["cost_price"])
					}
				}
				return nil
			}); err != nil {
				return nil, logging.LogInfraErrorAndReturn(ctx, "sales.journal.variant_cost_lookup_failed", "sales.service", "sale_cogs", err)
			}
		}
	}

	var out []saleCOGSLine
	for _, item := range p.Items {
		if len(item.Components) > 0 {
			out = append(out, componentCOGS(item, movementCost)...)
			continue
		}
		product := p.ProductByID[item.ProductID]
		if !isTrackedCOGSProduct(product, item.Quantity) {
			continue
		}
		key := saleStockLineKey(item.ProductID, item.VariantID)
		cost := movementCost[key]
		if moved[key] {
			if cost > 0 {
				out = append(out, saleCOGSLine{ProductID: item.ProductID, VariantID: item.VariantID, Quantity: item.Quantity, UnitCost: cost})
			}
			continue
		}
		if item.VariantID != "" {
			cost = variantCost[item.VariantID]
		}
		if cost <= 0 {
			cost = product.CostPrice
		}
		if cost <= 0 {
			continue
		}
		out = append(out, saleCOGSLine{ProductID: item.ProductID, VariantID: item.VariantID, Quantity: item.Quantity, UnitCost: cost})
	}
	if err := classifyInventoryAccounts(ctx, repo, p.TenantID, p.CompanyID, out); err != nil {
		return nil, err
	}
	return out, nil
}
