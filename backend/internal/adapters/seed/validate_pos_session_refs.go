package seed

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

func validatePOSSessionRegisters(seedDataDir, profile string) error {
	sessions, err := LoadMergedJSON(seedDataDir, profile, "pos/cashier_sessions.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cashier_sessions.json: %w", err)
	}
	byID := make(map[string]map[string]any, len(sessions))
	for _, session := range sessions {
		byID[strVal(session["id"])] = session
	}
	for _, file := range []string{"pos/sales.json", "pos/returns.json", "pos/cash_movements.json", "pos/cashier_ledgers.json"} {
		if err := forEachMergedSeedItems(seedDataDir, profile, file, file, func(index int, item map[string]any) error {
			sessionID := strVal(item["session_id"])
			if sessionID == "" {
				return nil
			}
			session, ok := byID[sessionID]
			if !ok {
				return fmt.Errorf("%s: item at index %d (id=%s): session_id %q not found in cashier_sessions.json", file, index, strVal(item["id"]), sessionID)
			}
			registerID := strVal(session["register_id"])
			if actual := strVal(item["register_id"]); actual != registerID {
				return fmt.Errorf("%s: item at index %d (id=%s): register_id %q differs from session %q register_id %q", file, index, strVal(item["id"]), actual, sessionID, registerID)
			}
			for _, field := range []string{"tenant_id", "company_id"} {
				if strVal(item[field]) != strVal(session[field]) {
					return fmt.Errorf("%s: item at index %d (id=%s): %s differs from session %q", file, index, strVal(item["id"]), field, sessionID)
				}
			}
			if item["deleted_at"] != nil || file == "pos/cashier_ledgers.json" ||
				(file == "pos/cash_movements.json" && strVal(item["reference_type"]) == "session_variance") {
				return nil
			}
			eventField := map[string]string{"pos/sales.json": "sale_date", "pos/returns.json": "returned_at", "pos/cash_movements.json": "timestamp"}[file]
			eventText := strVal(item[eventField])
			if eventText == "" {
				eventText = strVal(item["created_at"])
			}
			eventAt, eventErr := time.Parse(time.RFC3339Nano, eventText)
			openedAt, openErr := time.Parse(time.RFC3339Nano, strVal(session["opened_at"]))
			closedText := strVal(session["closed_at"])
			var closedAt time.Time
			var closeErr error
			if closedText != "" {
				closedAt, closeErr = time.Parse(time.RFC3339Nano, closedText)
			}
			if eventErr != nil || openErr != nil || closeErr != nil || eventAt.Before(openedAt) ||
				(!closedAt.IsZero() && eventAt.After(closedAt)) {
				return fmt.Errorf("%s: item at index %d (id=%s): event is outside session %q window", file, index, strVal(item["id"]), sessionID)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func validatePOSLedgerSaleRefs(seedDataDir, profile string) error {
	sales, err := LoadMergedJSON(seedDataDir, profile, "pos/sales.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("sales.json: %w", err)
	}
	byID := make(map[string]map[string]any, len(sales))
	for _, sale := range sales {
		byID[strVal(sale["id"])] = sale
	}
	return forEachMergedSeedItems(seedDataDir, profile, "pos/cashier_ledgers.json", "pos/cashier_ledgers.json", func(index int, ledger map[string]any) error {
		if strVal(ledger["transaction_type"]) != "sale" {
			return nil
		}
		saleID := strVal(ledger["transaction_id"])
		if saleID == "" {
			if strings.TrimSpace(strVal(ledger["source_reconciliation_note"])) == "" {
				return fmt.Errorf("cashier_ledgers.json: item at index %d (id=%s): sale without transaction_id requires source_reconciliation_note", index, strVal(ledger["id"]))
			}
			return nil
		}
		sale, ok := byID[saleID]
		if !ok {
			return fmt.Errorf("cashier_ledgers.json: item at index %d (id=%s): sale transaction_id %q not found in sales.json", index, strVal(ledger["id"]), saleID)
		}
		for _, field := range []string{"tenant_id", "company_id", "register_id", "session_id"} {
			if strVal(ledger[field]) != strVal(sale[field]) {
				return fmt.Errorf("cashier_ledgers.json: item at index %d (id=%s): %s differs from sale %q", index, strVal(ledger["id"]), field, saleID)
			}
		}
		return nil
	})
}
