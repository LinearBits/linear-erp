package seed

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"time"
)

var validDrawerMovementTypes = map[string]bool{
	"cash_in":           true,
	"drop":              true,
	"pay_in":            true,
	"refund":            true,
	"expense":           true,
	"tip_payout":        true,
	"commission_payout": true,
	"overage":           true,
	"shortage":          true,
}

func validateInvoicesAndPayments(seedDataDir, profile string) error {
	customerIDs, err := loadIDSetMerged(seedDataDir, profile, "crm/customers.json")
	if err != nil {
		return err
	}
	supplierIDs, err := loadIDSetMerged(seedDataDir, profile, "inventory/vendors.json")
	if err != nil {
		return err
	}
	partyScopes := map[string]map[string]bool{}
	for kind, file := range map[string]string{"customer": "crm/customers.json", "supplier": "inventory/vendors.json"} {
		rows, loadErr := LoadMergedJSON(seedDataDir, profile, file)
		if loadErr != nil && !os.IsNotExist(loadErr) {
			return fmt.Errorf("%s: read: %w", file, loadErr)
		}
		keys := make(map[string]bool, len(rows))
		for _, row := range rows {
			if key := seedScopeKey(row, "id"); key != "" {
				keys[key] = true
			}
		}
		partyScopes[kind] = keys
	}
	data, err := readMergedFile(seedDataDir, profile, "finance/invoices.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("invoices.json: read: %w", err)
	}
	var invoices []map[string]any
	if err := json.Unmarshal(data, &invoices); err != nil {
		return fmt.Errorf("invoices.json: invalid JSON: %w", err)
	}
	invoiceNumSeen := map[string]string{}
	for i, inv := range invoices {
		id := strVal(inv["id"])
		if seedScopeKey(inv, "id") == "" {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): tenant and company scope is required", i, id)
		}
		kind := strings.ToLower(strings.TrimSpace(strVal(inv["invoice_type"])))
		if strings.TrimSpace(strVal(inv["currency"])) == "" {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): currency is required", i, id)
		}
		cid := strVal(inv["customer_id"])
		if cid != "" && customerIDs != nil && !customerIDs[cid] {
			return fmt.Errorf(
				"invoices.json: item at index %d (id=%s): customer_id %q not found in customers.json",
				i,
				id,
				cid,
			)
		}
		if cid != "" && !partyScopes["customer"][seedScopeKey(inv, "customer_id")] {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): customer_id is outside its company", i, id)
		}
		sid := strVal(inv["supplier_id"])
		if sid != "" && supplierIDs != nil && !supplierIDs[sid] {
			return fmt.Errorf(
				"invoices.json: item at index %d (id=%s): supplier_id %q not found in vendors.json",
				i,
				id,
				sid,
			)
		}
		if sid != "" && !partyScopes["supplier"][seedScopeKey(inv, "supplier_id")] {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): supplier_id is outside its company", i, id)
		}
		if (kind == "purchase" || kind == "purchase_credit_note") && sid == "" {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): purchase invoice requires supplier_id", i, id)
		}
		if (kind == "sales" || kind == "credit_note") && cid == "" && strVal(inv["sale_id"]) == "" {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): sales invoice requires customer_id or sale_id", i, id)
		}
		invNum := strings.TrimSpace(strVal(inv["invoice_number"]))
		if invNum != "" {
			if prev, ok := invoiceNumSeen[invNum]; ok {
				return fmt.Errorf("invoices.json: duplicate invoice_number %q for ids %s and %s", invNum, prev, id)
			}
			invoiceNumSeen[invNum] = id
		}
		subtotal, ok := floatVal(inv["subtotal"])
		if !ok {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): subtotal is not a valid number", i, id)
		}
		tax, ok := floatVal(inv["tax"])
		if !ok {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): tax is not a valid number", i, id)
		}
		discount, ok := floatVal(inv["discount"])
		if !ok {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): discount is not a valid number", i, id)
		}
		total, ok := floatVal(inv["total"])
		if !ok {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): total is not a valid number", i, id)
		}
		balanceDue, ok := floatVal(inv["balance_due"])
		if !ok {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): balance_due is not a valid number", i, id)
		}
		amountPaid, ok := floatVal(inv["amount_paid"])
		if !ok {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): amount_paid is not a valid number", i, id)
		}
		if subtotal < 0 || tax < 0 || discount < 0 || total < 0 || balanceDue < 0 || amountPaid < 0 {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): monetary values must be nonnegative", i, id)
		}
		if math.Abs(total-amountPaid-balanceDue) > 0.0001 {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): amount_paid plus balance_due must equal total", i, id)
		}
		status := strings.ToLower(strVal(inv["status"]))
		if status == "" {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): status is required", i, id)
		}
		paymentStatus := strings.ToLower(strVal(inv["payment_status"]))
		if status == "paid" && balanceDue > 0 {
			return fmt.Errorf(
				"invoices.json: item at index %d (id=%s): status is paid with outstanding balance_due=%v and payment_status=%q",
				i,
				id,
				balanceDue,
				paymentStatus,
			)
		}
		if status == "sent" || status == "partially_paid" || status == "paid" || status == "overdue" {
			for _, field := range []string{"invoice_date", "issued_at"} {
				if strings.TrimSpace(strVal(inv[field])) == "" {
					return fmt.Errorf("invoices.json: item at index %d (id=%s): issued invoice requires %s", i, id, field)
				}
			}
		}
		if status == "paid" && strings.TrimSpace(strVal(inv["paid_at"])) == "" {
			return fmt.Errorf("invoices.json: item at index %d (id=%s): paid invoice requires paid_at", i, id)
		}
		for _, dateField := range []string{"invoice_date", "issued_at", "paid_at", "due_date", "due_at", "created_at"} {
			if !isValidSeedDate(inv[dateField]) {
				return fmt.Errorf("invoices.json: item at index %d (id=%s): %s is not a valid date", i, id, dateField)
			}
		}
	}
	return nil
}

// validateCashTransactionReasonsRefs ensures cash_transaction_reasons tenant_id/company_id reference seed tenants/companies when set.
func validateCashTransactionReasonsRefs(seedDataDir, profile string) error {
	tenantIDs, err := loadIDSetMerged(seedDataDir, profile, "tenant/tenants.json")
	if err != nil {
		return err
	}
	companyIDs, err := loadIDSetMerged(seedDataDir, profile, "tenant/companies.json")
	if err != nil {
		return err
	}
	data, err := readMergedFile(seedDataDir, profile, "cash_transaction_reasons.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("cash_transaction_reasons.json: read: %w", err)
	}
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil {
		return fmt.Errorf("cash_transaction_reasons.json: invalid JSON: %w", err)
	}
	for i, item := range items {
		tid := strVal(item["tenant_id"])
		if tid != "" && tenantIDs != nil && !tenantIDs[tid] {
			return fmt.Errorf(
				"cash_transaction_reasons.json: item at index %d (id=%s): tenant_id %q not found in tenants.json",
				i,
				strVal(item["id"]),
				tid,
			)
		}
		cid := strVal(item["company_id"])
		if cid != "" && companyIDs != nil && !companyIDs[cid] {
			return fmt.Errorf(
				"cash_transaction_reasons.json: item at index %d (id=%s): company_id %q not found in companies.json",
				i,
				strVal(item["id"]),
				cid,
			)
		}
	}
	return nil
}

func validateReturnsAndCash(seedDataDir, profile string) error {
	saleIDs, err := loadIDSetMerged(seedDataDir, profile, "pos/sales.json")
	if err != nil {
		return err
	}
	sessionIDs, err := loadIDSetMerged(seedDataDir, profile, "pos/cashier_sessions.json")
	if err != nil {
		return err
	}
	registerIDs, err := loadIDSetMerged(seedDataDir, profile, "pos/registers.json")
	if err != nil {
		return err
	}
	customerIDs, err := loadIDSetMerged(seedDataDir, profile, "crm/customers.json")
	if err != nil {
		return err
	}
	if data, err := readMergedFile(seedDataDir, profile, "pos/returns.json"); err == nil {
		var items []map[string]any
		if err := json.Unmarshal(data, &items); err != nil {
			return fmt.Errorf("returns.json: invalid JSON: %w", err)
		}
		for i, item := range items {
			id := strVal(item["id"])
			saleID := strVal(item["sale_id"])
			if saleID != "" && saleIDs != nil && !saleIDs[saleID] {
				return fmt.Errorf(
					"returns.json: item at index %d (id=%s): sale_id %q not found in sales.json",
					i,
					id,
					saleID,
				)
			}
			sessionID := strVal(item["session_id"])
			if sessionID != "" && sessionIDs != nil && !sessionIDs[sessionID] {
				return fmt.Errorf(
					"returns.json: item at index %d (id=%s): session_id %q not found in cashier_sessions.json",
					i,
					id,
					sessionID,
				)
			}
			registerID := strVal(item["register_id"])
			if registerID != "" && registerIDs != nil && !registerIDs[registerID] {
				return fmt.Errorf(
					"returns.json: item at index %d (id=%s): register_id %q not found in registers.json",
					i,
					id,
					registerID,
				)
			}
			customerID := strVal(item["customer_id"])
			if customerID != "" && customerIDs != nil && !customerIDs[customerID] {
				return fmt.Errorf(
					"returns.json: item at index %d (id=%s): customer_id %q not found in customers.json",
					i,
					id,
					customerID,
				)
			}
		}
	}
	if data, err := readMergedFile(seedDataDir, profile, "pos/cash_movements.json"); err == nil {
		var items []map[string]any
		if err := json.Unmarshal(data, &items); err != nil {
			return fmt.Errorf("cash_movements.json: invalid JSON: %w", err)
		}
		for i, item := range items {
			id := strVal(item["id"])
			mt := strVal(item["movement_type"])
			if !validDrawerMovementTypes[mt] {
				return fmt.Errorf("cash_movements.json: item at index %d (id=%s): movement_type %q is not a drawer movement type", i, id, mt)
			}
			if amount, ok := item["amount"].(float64); !ok || amount <= 0 {
				return fmt.Errorf("cash_movements.json: item at index %d (id=%s): amount must be positive", i, id)
			}
			if _, ok := item["reason"]; ok {
				switch item["reason"].(type) {
				case string, nil:
				default:
					return fmt.Errorf("cash_movements.json: item at index %d (id=%s): reason must be string when present", i, id)
				}
			}
			if _, ok := item["notes"]; ok {
				switch item["notes"].(type) {
				case string, nil:
				default:
					return fmt.Errorf("cash_movements.json: item at index %d (id=%s): notes must be string when present", i, id)
				}
			}
		}
	}
	if data, err := readMergedFile(seedDataDir, profile, "pos/cashier_sessions.json"); err == nil {
		var items []map[string]any
		if err := json.Unmarshal(data, &items); err != nil {
			return fmt.Errorf("cashier_sessions.json: invalid JSON: %w", err)
		}
		for i, item := range items {
			id := strVal(item["id"])
			rid := strVal(item["register_id"])
			if rid != "" && registerIDs != nil && !registerIDs[rid] {
				return fmt.Errorf(
					"cashier_sessions.json: item at index %d (id=%s): register_id %q not found in registers.json",
					i,
					id,
					rid,
				)
			}
			openedAt, openErr := time.Parse(time.RFC3339Nano, strVal(item["opened_at"]))
			if openErr != nil {
				return fmt.Errorf("cashier_sessions.json: item at index %d (id=%s): opened_at is invalid", i, id)
			}
			status := strVal(item["status"])
			closedAt := strVal(item["closed_at"])
			if status == "open" {
				if closedAt != "" || item["closing_balance"] != nil {
					return fmt.Errorf("cashier_sessions.json: item at index %d (id=%s): open session cannot have a close", i, id)
				}
			} else if status == "closed" || status == "force_closed" {
				closeTime, err := time.Parse(time.RFC3339Nano, closedAt)
				if err != nil || closeTime.Before(openedAt) {
					return fmt.Errorf("cashier_sessions.json: item at index %d (id=%s): closed_at must follow opened_at", i, id)
				}
			} else {
				return fmt.Errorf("cashier_sessions.json: item at index %d (id=%s): invalid status %q", i, id, status)
			}
			opening, ok := floatVal(item["opening_balance"])
			if item["opening_balance"] == nil || !ok || opening < 0 {
				return fmt.Errorf("cashier_sessions.json: item at index %d (id=%s): opening_balance must be nonnegative", i, id)
			}
			if item["closing_balance"] == nil {
				if item["variance"] != nil {
					return fmt.Errorf("cashier_sessions.json: item at index %d (id=%s): uncounted drawer cannot have a variance", i, id)
				}
			} else if closing, ok := floatVal(item["closing_balance"]); !ok || closing < 0 {
				return fmt.Errorf("cashier_sessions.json: item at index %d (id=%s): closing_balance must be nonnegative", i, id)
			}
			if item["variance"] != nil && item["expected_balance"] == nil {
				return fmt.Errorf("cashier_sessions.json: item at index %d (id=%s): variance needs a saved expected_balance", i, id)
			}
			if item["closing_balance"] != nil && item["expected_balance"] != nil {
				closing, closingOK := floatVal(item["closing_balance"])
				expected, expectedOK := floatVal(item["expected_balance"])
				variance, varianceOK := floatVal(item["variance"])
				if !closingOK || !expectedOK || item["variance"] == nil || !varianceOK ||
					math.Abs(variance-(closing-expected)) > 1e-7 {
					return fmt.Errorf("cashier_sessions.json: item at index %d (id=%s): counted variance must equal closing_balance minus expected_balance", i, id)
				}
			}
			totalCash, ok := floatVal(item["total_cash"])
			if !ok {
				return fmt.Errorf(
					"cashier_sessions.json: item at index %d (id=%s): total_cash is not a valid number",
					i,
					id,
				)
			}
			if totalCash < 0 {
				return fmt.Errorf(
					"cashier_sessions.json: item at index %d (id=%s): total_cash must be >= 0",
					i,
					id,
				)
			}
		}
	}
	if err := validateEndOfDaySnapshots(seedDataDir, profile); err != nil {
		return err
	}
	return validateSessionVarianceMovements(seedDataDir, profile)
}
