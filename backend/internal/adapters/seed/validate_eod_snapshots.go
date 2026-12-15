package seed

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// validateEndOfDaySnapshots holds the seed to what the database guard
// (validate_end_of_day_snapshot_session, migration 000245) enforces: a
// snapshot is dated by the calendar day of its session's close in the
// company's time zone. A company with no zone, or one the zone database does
// not know, is read in UTC, as the guard and the close itself do.
func validateEndOfDaySnapshots(seedDataDir, profile string) error {
	snapshotData, err := readMergedFile(seedDataDir, profile, "pos/end_of_day_snapshots.json")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("end_of_day_snapshots.json: read: %w", err)
	}
	sessionData, err := readMergedFile(seedDataDir, profile, "pos/cashier_sessions.json")
	if err != nil {
		return fmt.Errorf("end_of_day_snapshots.json: read cashier sessions: %w", err)
	}
	var snapshots, sessions []map[string]any
	if err := json.Unmarshal(snapshotData, &snapshots); err != nil {
		return fmt.Errorf("end_of_day_snapshots.json: invalid JSON: %w", err)
	}
	if err := json.Unmarshal(sessionData, &sessions); err != nil {
		return fmt.Errorf("cashier_sessions.json: invalid JSON: %w", err)
	}
	zones := seedCompanyZones(seedDataDir, profile)
	sessionsByID := make(map[string]map[string]any, len(sessions))
	for _, session := range sessions {
		sessionsByID[strVal(session["id"])] = session
	}
	for i, snapshot := range snapshots {
		id := strVal(snapshot["id"])
		session := sessionsByID[strVal(snapshot["session_id"])]
		if session == nil || strVal(snapshot["tenant_id"]) != strVal(session["tenant_id"]) ||
			strVal(snapshot["company_id"]) != strVal(session["company_id"]) ||
			strVal(snapshot["register_id"]) != strVal(session["register_id"]) {
			return fmt.Errorf("end_of_day_snapshots.json: item at index %d (id=%s): session is missing or outside register scope", i, id)
		}
		closedAt, err := time.Parse(time.RFC3339Nano, strVal(session["closed_at"]))
		if err != nil || (strVal(session["status"]) != "closed" && strVal(session["status"]) != "force_closed") ||
			strVal(snapshot["snapshot_date"]) != closedAt.In(seedCompanyZone(zones, strVal(session["company_id"]))).Format("2006-01-02") {
			return fmt.Errorf("end_of_day_snapshots.json: item at index %d (id=%s): date must match a closed session", i, id)
		}
		for _, field := range []string{"total_sales", "total_refunds", "total_cash", "total_card"} {
			got, gotOK := floatVal(snapshot[field])
			want, wantOK := floatVal(session[field])
			if !wantOK && session[field] == nil {
				want, wantOK = 0, true
			}
			if snapshot[field] == nil || !gotOK || !wantOK || got != want {
				return fmt.Errorf("end_of_day_snapshots.json: item at index %d (id=%s): %s differs from its session", i, id, field)
			}
		}
		payload, ok := snapshot["raw_payload"].(map[string]any)
		if !ok || payload["drawer_uncounted"] != (session["closing_balance"] == nil) {
			return fmt.Errorf("end_of_day_snapshots.json: item at index %d (id=%s): drawer count flag differs from its session", i, id)
		}
		for _, field := range []string{"opening_balance", "closing_balance", "expected_balance", "variance"} {
			if _, exists := payload[field]; !exists || !sameNullableSeedAmount(payload[field], session[field]) {
				return fmt.Errorf("end_of_day_snapshots.json: item at index %d (id=%s): %s differs from its session", i, id, field)
			}
		}
	}
	return nil
}

// seedCompanyZones maps each seeded company to its time zone name.
func seedCompanyZones(seedDataDir, profile string) map[string]string {
	zones := map[string]string{}
	data, err := readMergedFile(seedDataDir, profile, "tenant/companies.json")
	if err != nil {
		return zones
	}
	var companies []map[string]any
	if json.Unmarshal(data, &companies) != nil {
		return zones
	}
	for _, company := range companies {
		zones[strVal(company["id"])] = strings.TrimSpace(strVal(company["timezone"]))
	}
	return zones
}

func seedCompanyZone(zones map[string]string, companyID string) *time.Location {
	if name := zones[companyID]; name != "" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	return time.UTC
}

func sameNullableSeedAmount(left, right any) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	l, leftOK := floatVal(left)
	r, rightOK := floatVal(right)
	return leftOK && rightOK && l == r
}
