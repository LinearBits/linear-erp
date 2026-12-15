package seed

import (
	"errors"
	"fmt"
	"math"
	"os"
)

func validatePOSCashReturnRefs(seedDataDir, profile string) error {
	returns, err := LoadMergedJSON(seedDataDir, profile, "pos/returns.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("returns.json: %w", err)
	}
	byID := make(map[string]map[string]any, len(returns))
	for _, item := range returns {
		byID[strVal(item["id"])] = item
	}
	type refundTotal struct {
		count  int
		amount float64
	}
	movementsByReturn := make(map[string]refundTotal)
	if err := forEachMergedSeedItems(seedDataDir, profile, "pos/cash_movements.json", "pos/cash_movements.json", func(index int, movement map[string]any) error {
		if strVal(movement["reference_type"]) != "return" || movement["deleted_at"] != nil {
			return nil
		}
		returnID := strVal(movement["reference_id"])
		ret, ok := byID[returnID]
		if !ok {
			return fmt.Errorf("cash_movements.json: item at index %d (id=%s): return %q not found", index, strVal(movement["id"]), returnID)
		}
		if ret["deleted_at"] != nil || ret["voided"] == true || strVal(ret["status"]) != "completed" || strVal(ret["payment_method_refunded"]) != "cash" || strVal(movement["movement_type"]) != "refund" {
			return fmt.Errorf("cash_movements.json: item at index %d (id=%s): return %q is not an active cash refund", index, strVal(movement["id"]), returnID)
		}
		for _, field := range []string{"tenant_id", "company_id", "register_id", "session_id"} {
			if strVal(movement[field]) != strVal(ret[field]) {
				return fmt.Errorf("cash_movements.json: item at index %d (id=%s): %s differs from return %q", index, strVal(movement["id"]), field, returnID)
			}
		}
		amount, valid := floatVal(movement["amount"])
		if !valid || amount <= 0 {
			return fmt.Errorf("cash_movements.json: item at index %d (id=%s): invalid refund amount", index, strVal(movement["id"]))
		}
		total := movementsByReturn[returnID]
		total.count++
		total.amount += amount
		movementsByReturn[returnID] = total
		return nil
	}); err != nil {
		return err
	}
	for returnID, ret := range byID {
		if ret["deleted_at"] != nil || ret["voided"] == true ||
			strVal(ret["status"]) != "completed" || strVal(ret["payment_method_refunded"]) != "cash" {
			continue
		}
		amount, valid := floatVal(ret["total"])
		movement := movementsByReturn[returnID]
		if !valid || movement.count != 1 || math.Abs(movement.amount-amount) > 0.0001 {
			return fmt.Errorf("returns.json: completed cash return %q must have one matching drawer refund", returnID)
		}
	}
	return nil
}
