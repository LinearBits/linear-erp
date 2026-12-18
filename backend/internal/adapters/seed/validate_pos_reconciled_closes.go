package seed

import (
	"errors"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/tender"
)

func validatePOSReconciledCloses(seedDataDir, profile string) error {
	sessions, err := LoadMergedJSON(seedDataDir, profile, "pos/cashier_sessions.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cashier_sessions.json: %w", err)
	}
	type closeLedger struct {
		row                       map[string]any
		closedAt                  time.Time
		cash, card, mobile, other float64
		sales, refunds, in, out   float64
		transactions              int
	}
	bySession := make(map[string]*closeLedger)
	for _, session := range sessions {
		payload, _ := session["raw_payload"].(map[string]any)
		if _, ok := payload["local_dev_close_reconciliation_original"]; !ok {
			continue
		}
		closedAt, err := time.Parse(time.RFC3339Nano, strVal(session["closed_at"]))
		if err != nil {
			return fmt.Errorf("cashier_sessions.json: reconciled session %q has invalid closed_at", strVal(session["id"]))
		}
		bySession[strVal(session["id"])] = &closeLedger{row: session, closedAt: closedAt}
	}
	if len(bySession) == 0 {
		return nil
	}
	payments, err := LoadMergedJSON(seedDataDir, profile, "pos/payments.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("payments.json: %w", err)
	}
	paymentsBySale := make(map[string][]map[string]any)
	for _, payment := range payments {
		if strVal(payment["reference_type"]) == "sale" && strVal(payment["payment_type"]) == "sale_payment" && payment["deleted_at"] == nil {
			saleID := strVal(payment["reference_id"])
			paymentsBySale[saleID] = append(paymentsBySale[saleID], payment)
		}
	}
	addTender := func(ledger *closeLedger, method string, amount float64) {
		switch tender.Key(method) {
		case tender.KeyCash:
			ledger.cash += amount
		case tender.KeyCard:
			ledger.card += amount
		case tender.KeyMobile:
			ledger.mobile += amount
		case tender.KeyUnallocated:
		default:
			ledger.other += amount
		}
	}
	sales, err := LoadMergedJSON(seedDataDir, profile, "pos/sales.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("sales.json: %w", err)
	}
	for _, sale := range sales {
		ledger := bySession[strVal(sale["session_id"])]
		if ledger == nil || sale["deleted_at"] != nil {
			continue
		}
		switch strVal(sale["status"]) {
		case "completed", "partially_refunded", "refunded":
		default:
			continue
		}
		at := strVal(sale["sale_date"])
		if at == "" {
			at = strVal(sale["created_at"])
		}
		saleTime, parseErr := time.Parse(time.RFC3339Nano, at)
		if parseErr != nil || saleTime.After(ledger.closedAt) {
			continue
		}
		amount, valid := floatVal(sale["total"])
		if !valid || amount < 0 {
			return fmt.Errorf("sales.json: reconciled session %q has invalid sale total", strVal(sale["session_id"]))
		}
		ledger.sales += amount
		ledger.transactions++
		allocations := paymentsBySale[strVal(sale["id"])]
		if len(allocations) == 0 {
			if strVal(sale["payment_method"]) != "" {
				addTender(ledger, strVal(sale["payment_method"]), amount)
			}
			continue
		}
		for _, payment := range allocations {
			if strVal(payment["status"]) != "completed" || strVal(payment["direction"]) != "in" {
				continue
			}
			paid, valid := floatVal(payment["amount"])
			if !valid || paid < 0 {
				return fmt.Errorf("payments.json: reconciled sale %q has invalid tender amount", strVal(sale["id"]))
			}
			addTender(ledger, strVal(payment["payment_method"]), paid)
		}
	}
	movements, err := LoadMergedJSON(seedDataDir, profile, "pos/cash_movements.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cash_movements.json: %w", err)
	}
	for _, movement := range movements {
		ledger := bySession[strVal(movement["session_id"])]
		if ledger == nil || movement["deleted_at"] != nil || strVal(movement["reference_type"]) == "session_variance" {
			continue
		}
		at := strVal(movement["timestamp"])
		if at == "" {
			at = strVal(movement["created_at"])
		}
		movementTime, parseErr := time.Parse(time.RFC3339Nano, at)
		if parseErr != nil || movementTime.After(ledger.closedAt) {
			continue
		}
		amount, valid := floatVal(movement["amount"])
		if !valid || amount < 0 {
			return fmt.Errorf("cash_movements.json: reconciled session %q has invalid movement amount", strVal(movement["session_id"]))
		}
		switch strVal(movement["movement_type"]) {
		case "cash_in", "pay_in", "overage":
			ledger.in += amount
		case "drop", "refund", "expense", "tip_payout", "commission_payout", "shortage":
			ledger.out += amount
		default:
			return fmt.Errorf("cash_movements.json: reconciled session %q has unknown movement type", strVal(movement["session_id"]))
		}
	}
	returns, err := LoadMergedJSON(seedDataDir, profile, "pos/returns.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("returns.json: %w", err)
	}
	for _, ret := range returns {
		ledger := bySession[strVal(ret["session_id"])]
		if ledger == nil || ret["deleted_at"] != nil || ret["voided"] == true || strVal(ret["status"]) != "completed" {
			continue
		}
		amount, valid := floatVal(ret["total"])
		if !valid || amount < 0 {
			return fmt.Errorf("returns.json: reconciled session %q has invalid refund total", strVal(ret["session_id"]))
		}
		ledger.refunds += amount
	}
	round := func(amount float64) float64 { return math.Round(amount*10000) / 10000 }
	for sessionID, ledger := range bySession {
		opening, valid := floatVal(ledger.row["opening_balance"])
		if !valid {
			return fmt.Errorf("cashier_sessions.json: reconciled session %q has invalid opening balance", sessionID)
		}
		amounts := map[string]float64{
			"expected_balance": round(opening + ledger.cash + ledger.in - ledger.out),
			"total_cash":       round(ledger.cash), "total_card": round(ledger.card),
			"total_mobile": round(ledger.mobile), "total_other": round(ledger.other),
			"total_sales": round(ledger.sales), "total_refunds": round(ledger.refunds),
			"cash_in": round(ledger.in), "cash_out": round(ledger.out),
			"total_transactions": float64(ledger.transactions),
		}
		for field, want := range amounts {
			got, valid := floatVal(ledger.row[field])
			if !valid || math.Abs(got-want) > 0.0001 {
				return fmt.Errorf("cashier_sessions.json: reconciled session %q %s differs from POS ledger", sessionID, field)
			}
		}
	}
	return nil
}
