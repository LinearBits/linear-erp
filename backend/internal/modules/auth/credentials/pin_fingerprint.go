package credentials

import (
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
)

// PINFingerprintPurpose names the key, derived from APP_ENCRYPTION_KEY, that
// till PIN fingerprints are made with.
const PINFingerprintPurpose = platformidentity.PINFingerprintPurpose

// pinFingerprintIndex keeps a PIN to one employee per company among those who
// have not left (migration erp_employee_pos_pin_uniqueness).
const pinFingerprintIndex = "employees_pos_pin_fingerprint_uidx"

// errPINInUse refuses a PIN another employee of the company already uses: a
// till PIN identifies who approves a refund or a void.
var errPINInUse = apperr.Conflict("someone else in this company already uses this PIN; choose another").
	WithDetails(map[string]any{"field": "new_pin", "reason": "pin_in_use"})

func pinFingerprint(key []byte, tenantID, pin string) string {
	return platformidentity.PINFingerprint(key, tenantID, pin)
}
