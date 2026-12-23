package plugincaps

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// Symbolic accounts a journal line may name. Finance resolves them against
// the company chart and adds the standard template account when the chart
// has none.
const (
	InventoryAccount              = "inventory"                // 1200
	RawMaterialsInventoryAccount  = "raw_materials_inventory"  // 1210
	FinishedGoodsInventoryAccount = "finished_goods_inventory" // 1220
	// GoodsReceivedNotInvoicedAccount is credited when goods are received and
	// debited when the supplier's bill for them is posted.
	GoodsReceivedNotInvoicedAccount = "goods_received_not_invoiced"
	PurchasePriceVarianceAccount    = "purchase_price_variance"
	// GoodsDeliveredNotInvoicedAccount holds the cost of goods a delivery sent
	// until the invoice that bills them moves it to cost of goods sold.
	GoodsDeliveredNotInvoicedAccount = "goods_delivered_not_invoiced"
	// OpeningBalanceEquityAccount is credited for opening stock.
	OpeningBalanceEquityAccount = "opening_balance_equity"
)

// inventoryAccountLookupLimit is the most ids one $in filter accepts.
const inventoryAccountLookupLimit = 500

// NormalizeInventoryAccount returns the inventory account a product may be
// carried in, or false for anything else.
func NormalizeInventoryAccount(v string) (string, bool) {
	switch a := strings.ToLower(strings.TrimSpace(v)); a {
	case InventoryAccount, RawMaterialsInventoryAccount, FinishedGoodsInventoryAccount:
		return a, true
	}
	return "", false
}

// DefaultInventoryAccount is the account a new product is carried in when
// none is chosen: raw materials and finished goods by product type,
// inventory otherwise. A bill of materials created before the product has
// stock reclassifies its output and components.
func DefaultInventoryAccount(productType string) string {
	switch strings.NewReplacer("-", "_", " ", "_").Replace(strings.ToLower(strings.TrimSpace(productType))) {
	case "raw_material", "raw_materials", "component", "material":
		return RawMaterialsInventoryAccount
	case "finished_good", "finished_goods", "manufactured", "produced":
		return FinishedGoodsInventoryAccount
	}
	return InventoryAccount
}

// InventoryAccounts returns the inventory account each product is carried
// in: the account stored on the product (products.inventory_account), fixed
// once the product has stock movements. Every requested product is in the
// result; one that is not found is Inventory.
func InventoryAccounts(ctx context.Context, repo CRUDPort, tenantID, companyID string, productIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(productIDs))
	ids := make([]string, 0, len(productIDs))
	for _, id := range productIDs {
		if _, seen := out[id]; id == "" || seen {
			continue
		}
		out[id] = InventoryAccount
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return out, nil
	}
	for start := 0; start < len(ids); start += inventoryAccountLookupLimit {
		batch := ids[start:min(start+inventoryAccountLookupLimit, len(ids))]
		filters := map[string]any{"id": map[string]any{"$in": batch}}
		if tenantID != "" {
			filters["tenant_id"] = tenantID
		}
		if companyID != "" {
			filters["company_id"] = companyID
		}
		rows, err := repo.ListData(ctx, "Product", filters, int32(len(batch)), 0)
		if err != nil {
			return out, err
		}
		for _, row := range rows {
			id := crudStringify(row["id"])
			if _, requested := out[id]; !requested {
				continue
			}
			if acct, ok := NormalizeInventoryAccount(crudStringify(row["inventory_account"])); ok {
				out[id] = acct
			}
		}
	}
	return out, nil
}

// ProductHasStockMovements reports whether any stock movement was recorded
// for the product: from then on its inventory account is fixed.
func ProductHasStockMovements(ctx context.Context, repo CRUDPort, tenantID, companyID, productID string) (bool, error) {
	if repo == nil || strings.TrimSpace(productID) == "" {
		return false, nil
	}
	filters := map[string]any{"product_id": productID, "__skip_total": true}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	rows, err := repo.ListData(ctx, "StockMovement", filters, 1, 0)
	if err != nil {
		return false, err
	}
	return len(rows) > 0, nil
}

// ReceiptAccrualLines books the actual inventory value change, credits GRNI
// for supplier cost, and puts their difference in purchase price variance.
func ReceiptAccrualLines(values []ProductValue, valuationChanges map[string]float64, accounts map[string]string, total float64, decimals int) ([]JournalLine, error) {
	if total < 0 || math.IsNaN(total) || math.IsInf(total, 0) {
		return nil, fmt.Errorf("invalid receipt accrual total")
	}
	byAccount := map[string]float64{}
	var order []string
	supplierByProduct := map[string]float64{}
	var products []string
	var supplierTotal float64
	for _, value := range values {
		if value.ProductID == "" || value.Value < 0 || math.IsNaN(value.Value) || math.IsInf(value.Value, 0) {
			return nil, fmt.Errorf("invalid receipt product value")
		}
		if _, seen := supplierByProduct[value.ProductID]; !seen {
			products = append(products, value.ProductID)
		}
		supplierByProduct[value.ProductID] += value.Value
		supplierTotal += value.Value
	}
	if money.Round(supplierTotal, decimals) != money.Round(total, decimals) {
		return nil, fmt.Errorf("receipt product values do not match accrual total")
	}
	var varianceDebit, varianceCredit float64
	for _, productID := range products {
		delta, ok := valuationChanges[productID]
		if !ok || math.IsNaN(delta) || math.IsInf(delta, 0) {
			return nil, fmt.Errorf("missing inventory valuation for product %s", productID)
		}
		delta = money.Round(delta, decimals)
		account := accounts[productID]
		if account == "" {
			account = InventoryAccount
		}
		if _, ok := byAccount[account]; !ok {
			order = append(order, account)
		}
		byAccount[account] += delta
		variance := money.Round(supplierByProduct[productID]-delta, decimals)
		if variance > 0 {
			varianceDebit += variance
		} else if variance < 0 {
			varianceCredit -= variance
		}
	}
	var lines []JournalLine
	for _, account := range order {
		amount := money.Round(byAccount[account], decimals)
		line := JournalLine{AccountID: account, Description: "Goods received"}
		if amount > 0 {
			line.Debit = amount
		} else if amount < 0 {
			line.Credit = -amount
		} else {
			continue
		}
		lines = append(lines, line)
	}
	if variance := money.Round(varianceDebit, decimals); variance > 0 {
		lines = append(lines, JournalLine{AccountID: PurchasePriceVarianceAccount, Debit: variance, Description: "Receipt cost variance"})
	}
	if variance := money.Round(varianceCredit, decimals); variance > 0 {
		lines = append(lines, JournalLine{AccountID: PurchasePriceVarianceAccount, Credit: variance, Description: "Receipt cost variance"})
	}
	if total > 0 {
		lines = append(lines, JournalLine{AccountID: GoodsReceivedNotInvoicedAccount, Credit: total, Description: "Goods received not invoiced"})
	}
	return lines, nil
}

// ProductValue is an inventory value attributed to one product.
type ProductValue struct {
	ProductID string
	Value     float64
}

// InventoryJournalLines books total (already rounded to the currency's
// decimals) on the inventory accounts of the products it values, one line per
// account in the order the accounts first appear. Each account gets its
// products' share of total (their value over all values), rounded to the
// decimals; the rounding remainder goes to the largest line so the lines sum
// to total exactly. Products missing from accounts use Inventory.
func InventoryJournalLines(values []ProductValue, accounts map[string]string, total float64, decimals int, debit bool, description string) []JournalLine {
	if total <= 0 {
		return nil
	}
	byAccount := map[string]float64{}
	var order []string
	var valued float64
	for _, v := range values {
		if v.Value <= 0 {
			continue
		}
		acct := accounts[v.ProductID]
		if acct == "" {
			acct = InventoryAccount
		}
		if _, seen := byAccount[acct]; !seen {
			order = append(order, acct)
		}
		byAccount[acct] += v.Value
		valued += v.Value
	}
	if len(order) == 0 {
		order = []string{InventoryAccount}
		byAccount[InventoryAccount] = total
		valued = total
	}
	lines := make([]JournalLine, len(order))
	var booked float64
	largest := 0
	for i, acct := range order {
		amount := money.Round(byAccount[acct]*total/valued, decimals)
		booked += amount
		lines[i] = JournalLine{AccountID: acct, Description: description}
		if debit {
			lines[i].Debit = amount
		} else {
			lines[i].Credit = amount
		}
		if byAccount[acct] > byAccount[order[largest]] {
			largest = i
		}
	}
	if rest := money.Round(total-booked, decimals); rest != 0 {
		if debit {
			lines[largest].Debit = money.Round(lines[largest].Debit+rest, decimals)
		} else {
			lines[largest].Credit = money.Round(lines[largest].Credit+rest, decimals)
		}
	}
	out := lines[:0]
	for _, l := range lines {
		if l.Debit > 0 || l.Credit > 0 {
			out = append(out, l)
		}
	}
	return out
}
