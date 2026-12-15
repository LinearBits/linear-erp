package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/taxsettings"
)

type budgetWarningsKey struct{}

// withBudgetWarnings returns a context that collects the budget warnings of
// the purchase orders approved under it.
func withBudgetWarnings(ctx context.Context) (context.Context, *[]string) {
	sink := &[]string{}
	return context.WithValue(ctx, budgetWarningsKey{}, sink), sink
}

// checkPurchaseOrderBudget charges an approved PO's net value (total less
// tax) against the budgets of the inventory accounts its goods are booked to:
// each line goes to its product's inventory account (raw materials, finished
// goods or inventory, plugincaps.InventoryAccounts), the account the receipt
// debits. Over budget adds warnings (collected for the caller), or refuses the
// approval when the company enforces "block".
func (s *DomainService) checkPurchaseOrderBudget(ctx context.Context, po map[string]any, items []map[string]any) (float64, error) {
	if po == nil {
		return 0, nil
	}
	approvedAt, err := time.Parse(time.RFC3339, strings.TrimSpace(conv.AsString(po["approved_at"])))
	if err != nil {
		return 0, fmt.Errorf("parse purchase order approval time: %w", err)
	}
	// The budget period is the company's day of approval, not the UTC one:
	// an order approved late in the evening charges that day's period.
	date := companyday.Date(approvedAt, companyday.Location(ctx, s.deps.CRUD, strings.TrimSpace(conv.AsString(po["company_id"]))))
	charges, rate, err := s.purchaseOrderBudgetCharges(ctx, po, items, date)
	if err != nil || len(charges) == 0 {
		return rate, err
	}
	// Block mode locks budget lines; every approval must acquire them in the same order.
	sort.Slice(charges, func(i, j int) bool { return charges[i].AccountID < charges[j].AccountID })
	var warnings []string
	for _, charge := range charges {
		res, err := s.budgeting.CheckBudget(ctx, plugincaps.BudgetCheckRequest{
			TenantID:      strings.TrimSpace(conv.AsString(po["tenant_id"])),
			CompanyID:     strings.TrimSpace(conv.AsString(po["company_id"])),
			DocumentType:  plugincaps.BudgetDocPurchaseOrder,
			DocumentID:    strings.TrimSpace(conv.AsString(po["id"])),
			AccountSymbol: charge.AccountID,
			Date:          date,
			Amount:        charge.Debit,
		})
		if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			// Budgeting is switched off for the tenant: nothing to check.
			return rate, nil
		}
		if err != nil {
			return 0, err
		}
		warnings = append(warnings, res.Warnings...)
	}
	if len(warnings) == 0 {
		return rate, nil
	}
	// The warnings stay on the order (raw_payload.budget_warnings): an order
	// approved through its approval chain has no caller to hand them to, and
	// whoever opens the order later still reads that it went over budget.
	raw := map[string]any{}
	if stored, ok := po["raw_payload"].(map[string]any); ok {
		for k, v := range stored {
			raw[k] = v
		}
	}
	raw["budget_warnings"] = warnings
	po["raw_payload"] = raw
	if sink, ok := ctx.Value(budgetWarningsKey{}).(*[]string); ok && sink != nil {
		*sink = append(*sink, warnings...)
	} else {
		logging.InfraEvent(ctx, slog.LevelWarn, "purchasing.po.over_budget",
			slog.String("purchase_order_id", conv.AsString(po["id"])),
			slog.String("warnings", strings.Join(warnings, "; ")))
	}
	return rate, nil
}

// purchaseOrderBudgetCharges splits the PO's value net of tax, as the server
// derives it from the stored PO and its lines, over the inventory accounts of
// the lines' products in proportion to the lines' net values.
func (s *DomainService) purchaseOrderBudgetCharges(ctx context.Context, po map[string]any, items []map[string]any, date time.Time) ([]plugincaps.JournalLine, float64, error) {
	port := s.deps.CRUD
	decimals, err := documentDecimals(ctx, port, po, "")
	if err != nil {
		return nil, 0, err
	}
	// With tax-inclusive supplier prices the stored tax is backed out.
	inclusive, err := taxsettings.PurchasePricesIncludeTax(ctx, port, conv.AsString(po["company_id"]))
	if err != nil {
		return nil, 0, err
	}
	net, _ := purchaseOrderTotals(po, items, decimals, conv.ToFloat64(po["tax_total"]), inclusive)
	if net <= 0 {
		return nil, 0, nil
	}
	tenantID := strings.TrimSpace(conv.AsString(po["tenant_id"]))
	companyID := strings.TrimSpace(conv.AsString(po["company_id"]))
	// Budgets are kept in base currency: a foreign-currency order is charged
	// at its approval-date rate (no rate refuses approval, as it would receipt).
	rate := 1.0
	if currency := strings.TrimSpace(conv.AsString(po["currency"])); currency != "" {
		fx, err := s.financePost.BaseCurrencyRate(ctx, plugincaps.BaseCurrencyRateRequest{
			TenantID: tenantID, CompanyID: companyID, Currency: currency,
			Date: date, Label: "Purchase order " + conv.AsString(po["order_number"]),
		})
		if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			// Without finance there is no rate, and no budget to charge.
			return nil, 0, nil
		}
		if err != nil {
			return nil, 0, err
		}
		if fx.Foreign {
			rate = fx.Rate
		}
	}
	values := make([]plugincaps.ProductValue, 0, len(items))
	ids := make([]string, 0, len(items))
	for _, item := range items {
		productID := strings.TrimSpace(conv.AsString(item["product_id"]))
		values = append(values, plugincaps.ProductValue{ProductID: productID, Value: purchaseOrderLineNet(item, decimals) * rate})
		ids = append(ids, productID)
	}
	accounts, err := plugincaps.InventoryAccounts(ctx, port, tenantID, companyID, ids)
	if err != nil {
		return nil, 0, err
	}
	base, err := plugincaps.CompanyDecimals(ctx, port, companyID)
	if err != nil {
		return nil, 0, err
	}
	return plugincaps.InventoryJournalLines(values, accounts, money.Round(net*rate, base), base, true, ""), rate, nil
}
