package seed

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"
)

func validateReturnSeedContract(root, profile string) error {
	returns, err := LoadMergedJSON(root, profile, "pos/returns.json")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("pos/returns.json: read: %w", err)
	}
	if len(returns) == 0 {
		return validateReturnSeedFinancialRefs(root, profile, nil)
	}
	sales, err := LoadMergedJSON(root, profile, "pos/sales.json")
	if err != nil {
		return fmt.Errorf("pos/sales.json: read: %w", err)
	}
	salesByScope := make(map[string]map[string]any, len(sales))
	for _, sale := range sales {
		if key := seedScopeKey(sale, "id"); key != "" {
			salesByScope[key] = sale
		}
	}
	refundedBySale := map[string]float64{}
	returnedByProduct := map[string]float64{}
	returnsByScope := map[string]map[string]any{}
	for index, row := range returns {
		id := strVal(row["id"])
		returnsByScope[seedScopeKey(row, "id")] = row
		key := seedScopeKey(row, "sale_id")
		sale := salesByScope[key]
		if key == "" || sale == nil {
			return fmt.Errorf("pos/returns.json: row %d (%s) needs a sale in its tenant and company", index, id)
		}
		if strings.TrimSpace(strVal(row["status"])) != "completed" {
			return fmt.Errorf("pos/returns.json: row %d (%s) must be completed", index, id)
		}
		if strVal(row["customer_id"]) != strVal(sale["customer_id"]) {
			return fmt.Errorf("pos/returns.json: row %d (%s) has a customer different from its sale", index, id)
		}
		amounts := map[string]float64{}
		for _, field := range []string{"subtotal", "tax", "restocking_fee", "total"} {
			amount, ok := requiredLedgerNumber(row, field)
			if !ok || math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 {
				return fmt.Errorf("pos/returns.json: row %d (%s) needs nonnegative %s", index, id, field)
			}
			amounts[field] = amount
		}
		if math.Abs(amounts["total"]-(amounts["subtotal"]+amounts["tax"]-amounts["restocking_fee"])) > 0.0001 {
			return fmt.Errorf("pos/returns.json: row %d (%s) refund total disagrees with subtotal, tax, and fee", index, id)
		}
		returnDate, dateErr := time.Parse(time.RFC3339Nano, strVal(row["return_date"]))
		returnedAt, stampErr := time.Parse(time.RFC3339Nano, strVal(row["returned_at"]))
		if dateErr != nil || stampErr != nil {
			return fmt.Errorf("pos/returns.json: row %d (%s) needs return_date and returned_at", index, id)
		}
		saleDate, saleDateErr := time.Parse(time.RFC3339Nano, strVal(sale["sale_date"]))
		if saleDateErr != nil {
			return fmt.Errorf("pos/sales.json: sale %s has an invalid sale_date", strVal(sale["id"]))
		}
		if returnDate.Before(saleDate) {
			return fmt.Errorf("pos/returns.json: row %d (%s) predates its sale", index, id)
		}
		voidedAt := strVal(row["voided_at"])
		if (voidedAt != "") != (row["voided"] == true) {
			return fmt.Errorf("pos/returns.json: row %d (%s) needs matching voided and voided_at", index, id)
		}
		if voidedAt != "" {
			if _, err := time.Parse(time.RFC3339Nano, voidedAt); err != nil {
				return fmt.Errorf("pos/returns.json: row %d (%s) has invalid voided_at", index, id)
			}
		}
		if returnedAt.Before(returnDate.Add(-time.Second)) {
			return fmt.Errorf("pos/returns.json: row %d (%s) returned_at precedes return_date", index, id)
		}
		saleTotal, ok := requiredLedgerNumber(sale, "total")
		if !ok || saleTotal < 0 {
			return fmt.Errorf("pos/sales.json: sale %s has an invalid total", strVal(sale["id"]))
		}
		if row["voided_at"] == nil && row["voided"] != true {
			refundedBySale[key] += amounts["total"]
			if refundedBySale[key] > saleTotal+0.0001 {
				return fmt.Errorf("pos/returns.json: sale %s refunds exceed its total", strVal(sale["id"]))
			}
		}
		lines, ok := row["items"].([]any)
		if !ok || len(lines) == 0 {
			return fmt.Errorf("pos/returns.json: row %d (%s) needs return lines", index, id)
		}
		for _, raw := range lines {
			line, ok := raw.(map[string]any)
			if !ok {
				return fmt.Errorf("pos/returns.json: row %d (%s) has an invalid return line", index, id)
			}
			productID := strings.TrimSpace(strVal(line["product_id"]))
			qty, valid := requiredLedgerNumber(line, "quantity_returned")
			if productID == "" || !valid || qty <= 0 {
				return fmt.Errorf("pos/returns.json: row %d (%s) needs product and positive returned quantity", index, id)
			}
			if row["voided_at"] == nil && row["voided"] != true {
				productKey := key + "|" + productID
				returnedByProduct[productKey] += qty
				soldQty := 0.0
				if saleLines, ok := sale["items"].([]any); ok {
					for _, rawSale := range saleLines {
						if saleLine, ok := rawSale.(map[string]any); ok && strVal(saleLine["product_id"]) == productID {
							q, valid := requiredLedgerNumber(saleLine, "quantity")
							if valid {
								soldQty += q
							}
						}
					}
				}
				if returnedByProduct[productKey] > soldQty+1e-9 {
					return fmt.Errorf("pos/returns.json: sale %s returns more %s than sold", strVal(sale["id"]), productID)
				}
			}
		}
	}
	return validateReturnSeedFinancialRefs(root, profile, returnsByScope)
}

func validateReturnSeedFinancialRefs(root, profile string, returnsByScope map[string]map[string]any) error {
	cash, err := LoadMergedJSON(root, profile, "pos/cash_movements.json")
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("pos/cash_movements.json: read: %w", err)
	}
	refundedCash := map[string]float64{}
	for index, row := range cash {
		if strVal(row["reference_type"]) != "return" {
			continue
		}
		key := seedScopeKey(row, "reference_id")
		ret := returnsByScope[key]
		if ret == nil {
			return fmt.Errorf("pos/cash_movements.json: row %d needs a return in its tenant and company", index)
		}
		if strVal(row["movement_type"]) != "refund" {
			return fmt.Errorf("pos/cash_movements.json: row %d return reference must be a refund", index)
		}
		if row["deleted_at"] == nil {
			if ret["voided"] == true || ret["voided_at"] != nil {
				return fmt.Errorf("pos/cash_movements.json: row %d pays a voided return", index)
			}
			amount, ok := requiredLedgerNumber(row, "amount")
			if !ok || amount <= 0 {
				return fmt.Errorf("pos/cash_movements.json: row %d needs a positive refund amount", index)
			}
			refundedCash[key] += amount
			returnTotal, _ := requiredLedgerNumber(ret, "total")
			if refundedCash[key] > returnTotal+0.0001 {
				return fmt.Errorf("pos/cash_movements.json: return %s has cash refunds above its total", strVal(ret["id"]))
			}
		}
	}
	journals, err := LoadMergedJSON(root, profile, "finance/journals.json")
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("finance/journals.json: read: %w", err)
	}
	postedReversals := map[string]bool{}
	for _, row := range journals {
		if strVal(row["reference_type"]) == "journal" && strVal(row["journal_type"]) == "reversal" && strVal(row["status"]) == "posted" {
			postedReversals[seedScopeKey(row, "reference_id")] = true
		}
	}
	for index, row := range journals {
		if strVal(row["reference_type"]) != "return" {
			continue
		}
		ret := returnsByScope[seedScopeKey(row, "reference_id")]
		if ret == nil {
			return fmt.Errorf("finance/journals.json: row %d needs a return in its tenant and company", index)
		}
		if ret["voided"] == true || ret["voided_at"] != nil {
			if strVal(row["status"]) != "reversed" || !postedReversals[seedScopeKey(row, "id")] {
				return fmt.Errorf("finance/journals.json: row %d for a voided return needs a posted reversal", index)
			}
		}
	}
	return nil
}
