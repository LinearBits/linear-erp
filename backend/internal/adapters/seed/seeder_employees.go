package seed

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

func seedFileSkipReason(loaded bool, count int) string {
	if loaded && count == 0 {
		return "file found but empty"
	}
	return "file not found"
}

func hashDevEmployeePIN(profile string) (string, error) {
	devPIN := resolveEmployeePINForProfile(profile)
	if devPIN == "" {
		return "", nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(devPIN), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func prepareEmployeeRecordsForSeed(records []map[string]any, devPinHash string) {
	for _, rec := range records {
		if uid, ok := rec["user_id"].(string); ok && uid != "" {
			rec["user_id"] = nil
		}
		if devPinHash != "" {
			rec["pos_pin_hash"] = devPinHash
		}
	}
}

func prepareEmployeeSeedPIN(filename, profile string, records []map[string]any) error {
	if filename != "hr/employees.json" {
		return nil
	}
	devPinHash, err := hashDevEmployeePIN(profile)
	if err != nil {
		return fmt.Errorf("seed %s: hash development employee pin: %w", filename, err)
	}
	prepareEmployeeRecordsForSeed(records, devPinHash)
	return nil
}
