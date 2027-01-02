package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/taxsettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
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
// approval when the company enforces "block". It returns the order's rate to the
// company's currency, and whether the order has to wait for an approval that the
// company's budget rule wants (approving.mayWait).
func (s *DomainService) checkPurchaseOrderBudget(ctx context.Context, po map[string]any, items []map[string]any, how approving) (rate float64, waits bool, err error) {
	if po == nil {
		return 0, false, nil
	}
	approvedAt, err := time.Parse(time.RFC3339, strings.TrimSpace(conv.AsString(po["approved_at"])))
	if err != nil {
		return 0, false, fmt.Errorf("parse purchase order approval time: %w", err)
	}
	// The budget period is the company's day of approval, not the UTC one:
	// an order approved late in the evening charges that day's period.
	date := companyday.Date(approvedAt, companyday.Location(ctx, s.deps.CRUD, strings.TrimSpace(conv.AsString(po["company_id"]))))
	charges, rate, err := s.purchaseOrderBudgetCharges(ctx, po, items, date)
	if err != nil {
		return rate, false, err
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
			MayWait:       how.mayWait,
			Approved:      how.budgetApproved,
		})
		if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			// Budgeting is switched off for the tenant: nothing to check.
			break
		}
		if err != nil {
			return 0, false, err
		}
		warnings = append(warnings, res.Warnings...)
		waits = waits || res.NeedsApproval
	}
	keepBudgetWarnings(po, warnings)
	if len(warnings) == 0 {
		return rate, waits, nil
	}
	if sink, ok := ctx.Value(budgetWarningsKey{}).(*[]string); ok && sink != nil {
		*sink = append(*sink, warnings...)
	} else {
		logging.InfraEvent(ctx, slog.LevelWarn, "purchasing.po.over_budget",
			slog.String("purchase_order_id", conv.AsString(po["id"])),
			slog.String("warnings", strings.Join(warnings, "; ")))
	}
	return rate, waits, nil
}

const budgetWarningsField = "budget_warnings"

// keepBudgetWarnings puts what the budget check said on the order, in place of
// what an earlier one did: an order approved through its approval chain has no
// caller to hand it to, and whoever opens the order later still reads it.
func keepBudgetWarnings(po map[string]any, warnings []string) {
	stored, _ := conv.JSONObject(po["raw_payload"])
	if _, warned := stored[budgetWarningsField]; !warned && len(warnings) == 0 {
		return
	}
	raw := map[string]any{}
	maps.Copy(raw, stored)
	delete(raw, budgetWarningsField)
	if len(warnings) > 0 {
		raw[budgetWarningsField] = warnings
	}
	po["raw_payload"] = raw
}

// budgetApprovers sends an order that the company's budget rule wants approved
// to those who may approve budgets.
var budgetApprovers = approvalchain.Chain{
	ID: "rule:budgeting.overage_policy", Name: "Budget rule", RecordType: approvalchain.RecordPurchaseOrder, Active: true,
	Stages: []approvalchain.Stage{{
		Name: "Budget", Approver: approvalchain.Approver{Type: approvalchain.ApproverRole, Role: approvalchain.RoleCompanyAdmin}, RequiredApprovals: 1,
	}},
}

// askForBudget leaves an order that was about to be approved submitted, and
// asks the company administrators to let it go past its budget. before is the
// order as it was.
func (s *DomainService) askForBudget(ctx context.Context, data, before map[string]any) error {
	data["status"] = "submitted"
	for _, field := range []string{"approved_at", "approved_by"} {
		delete(data, field)
		if was, had := before[field]; had {
			data[field] = was
		}
	}
	amount, err := s.approvalAmount(ctx, data)
	if err != nil {
		return err
	}
	_, err = approvalchain.Open(ctx, s.deps.CRUD, budgetApprovers, approvalchain.RecordPurchaseOrder, conv.AsString(data["id"]),
		conv.AsString(data["order_number"]), amount, []string{tenant.FromContext(ctx).UserID}, s.deps.Now(ctx))
	return err
}

// decidesBudgetRequest reports whether the request being decided is the one the
// budget rule asked for. Whoever decides it gives that approval, also standing
// in for an absent administrator.
func (s *DomainService) decidesBudgetRequest(ctx context.Context, purchaseOrderID string) (bool, error) {
	request, err := route.LatestApprovalWorkflow(ctx, s.deps.CRUD, approvalchain.RecordPurchaseOrder, purchaseOrderID)
	if err != nil {
		return false, fmt.Errorf("find the approval request: %w", err)
	}
	if request == nil {
		return false, nil
	}
	chain := approvalchain.SnapshotOf(request)
	return chain != nil && chain.ID == budgetApprovers.ID, nil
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
	taxTotal := conv.ToFloat64(po["tax_total"])
	net, err := s.purchaseOrderBudgetNet(ctx, port, po, items, decimals, taxTotal)
	if err != nil {
		return nil, 0, err
	}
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

// purchaseOrderBudgetNet returns the PO's net goods amount using the stored
// PO's own tax-inclusive vs. tax-exclusive totals when determinable, falling
// back to the current company tax setting otherwise.
func (s *DomainService) purchaseOrderBudgetNet(ctx context.Context, port plugincaps.CRUDPort, po map[string]any, items []map[string]any, decimals int, taxTotal float64) (float64, error) {
	storedSub, storedTotal := conv.ToFloat64(po["subtotal"]), conv.ToFloat64(po["total"])
	if taxTotal > 0 && storedSub > 0 && storedTotal > 0 {
		exclSub, exclTotal := purchaseOrderTotals(po, items, decimals, taxTotal, false)
		inclSub, inclTotal := purchaseOrderTotals(po, items, decimals, taxTotal, true)
		const tol = 1e-6
		exclMatches := math.Abs(exclSub-storedSub) < tol && math.Abs(exclTotal-storedTotal) < tol
		inclMatches := math.Abs(inclSub-storedSub) < tol && math.Abs(inclTotal-storedTotal) < tol
		if inclMatches && !exclMatches {
			return inclSub, nil
		}
		if exclMatches && !inclMatches {
			return exclSub, nil
		}
	}
	inclusive, err := taxsettings.PurchasePricesIncludeTax(ctx, port, conv.AsString(po["company_id"]))
	if err != nil {
		return 0, err
	}
	net, _ := purchaseOrderTotals(po, items, decimals, taxTotal, inclusive)
	return net, nil
}
