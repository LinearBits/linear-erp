package seed

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
)

func validateSessionVarianceMovements(seedDataDir, profile string) error {
	movementData, err := readMergedFile(seedDataDir, profile, "pos/cash_movements.json")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cash_movements.json: read: %w", err)
	}
	var movements []map[string]any
	if err := json.Unmarshal(movementData, &movements); err != nil {
		return fmt.Errorf("cash_movements.json: invalid JSON: %w", err)
	}
	var referenced []map[string]any
	for _, movement := range movements {
		if strVal(movement["reference_type"]) == "session_variance" && movement["deleted_at"] == nil {
			referenced = append(referenced, movement)
		}
	}
	if len(referenced) == 0 {
		return nil
	}
	sessionData, err := readMergedFile(seedDataDir, profile, "pos/cashier_sessions.json")
	if err != nil {
		return fmt.Errorf("cash_movements.json: read cashier sessions: %w", err)
	}
	var sessions []map[string]any
	if err := json.Unmarshal(sessionData, &sessions); err != nil {
		return fmt.Errorf("cashier_sessions.json: invalid JSON: %w", err)
	}
	sessionsByID := make(map[string]map[string]any, len(sessions))
	for _, session := range sessions {
		sessionsByID[strVal(session["id"])] = session
	}
	for _, movement := range referenced {
		id := strVal(movement["id"])
		sessionID := strVal(movement["reference_id"])
		session := sessionsByID[sessionID]
		if session == nil || sessionID == "" || strVal(movement["session_id"]) != sessionID ||
			strVal(movement["tenant_id"]) != strVal(session["tenant_id"]) ||
			strVal(movement["company_id"]) != strVal(session["company_id"]) ||
			strVal(movement["register_id"]) != strVal(session["register_id"]) ||
			strVal(movement["cashier_id"]) != strVal(session["cashier_id"]) {
			return fmt.Errorf("cash_movements.json: id=%s: session variance reference is outside its cashier session", id)
		}
		variance, varianceOK := floatVal(session["variance"])
		amount, amountOK := floatVal(movement["amount"])
		closing, closingOK := floatVal(session["closing_balance"])
		if (strVal(session["status"]) != "closed" && strVal(session["status"]) != "force_closed") ||
			session["closing_balance"] == nil || !closingOK || closing < 0 ||
			session["variance"] == nil || !varianceOK || variance == 0 || movement["amount"] == nil || !amountOK ||
			amount != math.Abs(variance) ||
			(variance < 0 && strVal(movement["movement_type"]) != "shortage") ||
			(variance > 0 && strVal(movement["movement_type"]) != "overage") {
			return fmt.Errorf("cash_movements.json: id=%s: session variance movement differs from counted close", id)
		}
	}
	return nil
}
