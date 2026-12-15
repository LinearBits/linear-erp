package seed

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"
)

const paymentSeedFile = "pos/payments.json"

func validatePaymentSeedContract(root, profile string) error {
	payments, err := LoadMergedJSON(root, profile, paymentSeedFile)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s: read: %w", paymentSeedFile, err)
	}
	if len(payments) == 0 {
		return nil
	}
	targets := make(map[string]map[string]bool)
	for kind, file := range map[string]string{"sale": "pos/sales.json", "invoice": "finance/invoices.json"} {
		rows, loadErr := LoadMergedJSON(root, profile, file)
		if loadErr != nil && !os.IsNotExist(loadErr) {
			return fmt.Errorf("%s: read: %w", file, loadErr)
		}
		keys := make(map[string]bool, len(rows))
		for _, row := range rows {
			if key := seedScopeKey(row, "id"); key != "" {
				keys[key] = true
			}
		}
		targets[kind] = keys
	}
	for index, row := range payments {
		id := strVal(row["id"])
		if seedScopeKey(row, "id") == "" {
			return fmt.Errorf("%s: row %d (%s) needs tenant and company scope", paymentSeedFile, index, id)
		}
		amount, ok := requiredLedgerNumber(row, "amount")
		if !ok || math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 {
			return fmt.Errorf("%s: row %d (%s) needs a positive amount", paymentSeedFile, index, id)
		}
		if strVal(row["status"]) == "completed" {
			if _, err := time.Parse(time.RFC3339Nano, strVal(row["paid_at"])); err != nil {
				return fmt.Errorf("%s: row %d (%s) needs a completed payment date", paymentSeedFile, index, id)
			}
		}
		if strVal(row["payment_type"]) == "sale_payment" {
			method := strings.ToLower(strings.TrimSpace(strVal(row["payment_method"])))
			if method == "" || method == "split" {
				return fmt.Errorf("%s: row %d (%s) needs an allocated sale tender or an explicit unallocated marker", paymentSeedFile, index, id)
			}
		}
		kind := strings.ToLower(strings.TrimSpace(strVal(row["reference_type"])))
		referenceID := strings.TrimSpace(strVal(row["reference_id"]))
		if referenceID != "" && kind == "" {
			return fmt.Errorf("%s: row %d (%s) has an ID without a reference type", paymentSeedFile, index, id)
		}
		if kind == "sale" || kind == "invoice" {
			if referenceID == "" || !targets[kind][seedScopeKey(row, "reference_id")] {
				return fmt.Errorf("%s: row %d (%s) has an unresolved %s reference in its company", paymentSeedFile, index, id, kind)
			}
		}
	}
	return nil
}
