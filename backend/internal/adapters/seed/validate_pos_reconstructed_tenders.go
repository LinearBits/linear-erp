package seed

import (
	"errors"
	"fmt"
	"math"
	"os"
)

func validatePOSReconstructedTenders(seedDataDir, profile string) error {
	sales, err := LoadMergedJSON(seedDataDir, profile, "pos/sales.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("sales.json: %w", err)
	}
	repaired := make(map[string]map[string]any)
	for _, sale := range sales {
		payload, _ := sale["raw_payload"].(map[string]any)
		if _, ok := payload["local_dev_split_tender_repair"]; ok {
			repaired[strVal(sale["id"])] = sale
		}
	}
	if len(repaired) == 0 {
		return nil
	}
	transactions, err := LoadMergedJSON(seedDataDir, profile, "pos/customer_transactions.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("customer_transactions.json: %w", err)
	}
	creditByID := make(map[string]map[string]any)
	creditBySale := make(map[string]float64)
	for _, transaction := range transactions {
		if strVal(transaction["reference_type"]) != "sale" ||
			strVal(transaction["payment_method"]) != "account_credit" || transaction["deleted_at"] != nil {
			continue
		}
		saleID := strVal(transaction["reference_id"])
		if _, ok := repaired[saleID]; !ok {
			continue
		}
		amount, ok := floatVal(transaction["amount"])
		if !ok || amount >= 0 {
			return fmt.Errorf("customer_transactions.json: credit sale %q needs a negative amount", saleID)
		}
		creditByID[strVal(transaction["id"])] = transaction
		creditBySale[saleID] -= amount
	}
	payments, err := LoadMergedJSON(seedDataDir, profile, "pos/payments.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("payments.json: %w", err)
	}
	type tenderTotals struct {
		count, cashCount        int
		total, external, credit float64
	}
	bySale := make(map[string]tenderTotals)
	for _, payment := range payments {
		if strVal(payment["reference_type"]) != "sale" ||
			strVal(payment["payment_type"]) != "sale_payment" ||
			strVal(payment["status"]) != "completed" || payment["deleted_at"] != nil || payment["voided"] == true {
			continue
		}
		saleID := strVal(payment["reference_id"])
		sale, ok := repaired[saleID]
		if !ok {
			continue
		}
		amount, valid := floatVal(payment["amount"])
		if !valid || amount <= 0 || strVal(payment["company_id"]) != strVal(sale["company_id"]) ||
			strVal(payment["tenant_id"]) != strVal(sale["tenant_id"]) ||
			strVal(payment["customer_id"]) != strVal(sale["customer_id"]) {
			return fmt.Errorf("payments.json: sale %q has an invalid reconstructed tender", saleID)
		}
		totals := bySale[saleID]
		totals.count++
		totals.total += amount
		switch strVal(payment["payment_method"]) {
		case "cash":
			totals.cashCount++
			totals.external += amount
		case "card":
			totals.external += amount
		case "account_credit":
			totals.credit += amount
			payload, _ := payment["raw_payload"].(map[string]any)
			marker, _ := payload["local_dev_split_tender_reconstruction"].(map[string]any)
			transaction := creditByID[strVal(marker["source_customer_transaction_id"])]
			posted, _ := floatVal(transaction["amount"])
			if transaction == nil || strVal(transaction["reference_id"]) != saleID ||
				strVal(transaction["customer_id"]) != strVal(payment["customer_id"]) || math.Abs(posted+amount) > 0.0001 {
				return fmt.Errorf("payments.json: sale %q account credit differs from customer transaction", saleID)
			}
		default:
			return fmt.Errorf("payments.json: sale %q has an unsupported reconstructed tender", saleID)
		}
		bySale[saleID] = totals
	}
	for saleID, sale := range repaired {
		totals := bySale[saleID]
		total, totalOK := floatVal(sale["total"])
		received, receivedOK := floatVal(sale["amount_received"])
		change, changeOK := floatVal(sale["change_given"])
		if !totalOK || !receivedOK || !changeOK || totals.count == 0 ||
			math.Abs(totals.total-total) > 0.0001 ||
			math.Abs(totals.external-(received-change)) > 0.0001 ||
			math.Abs(totals.credit-creditBySale[saleID]) > 0.0001 ||
			(strVal(sale["payment_method"]) == "split" && totals.count < 2) ||
			(strVal(sale["payment_method"]) == "cash" && (totals.count != 1 || totals.cashCount != 1)) {
			return fmt.Errorf("sales.json: reconstructed sale %q tender amounts do not reconcile", saleID)
		}
	}
	return nil
}
