package credentials

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// PINFingerprintPurpose names the key, derived from APP_ENCRYPTION_KEY, that
// till PIN fingerprints are made with.
const PINFingerprintPurpose = "pos-pin-fingerprint"

// pinFingerprintIndex keeps a PIN to one employee per company among those who
// have not left (migration erp_employee_pos_pin_uniqueness).
const pinFingerprintIndex = "employees_pos_pin_fingerprint_uidx"

// errPINInUse refuses a PIN another employee of the company already uses: a
// till PIN identifies who approves a refund or a void.
var errPINInUse = apperr.Conflict("someone else in this company already uses this PIN; choose another").
	WithDetails(map[string]any{"field": "new_pin", "reason": "pin_in_use"})

// pinFingerprint is the keyed digest stored beside a PIN's bcrypt hash so the
// database can hold PINs unique (bcrypt hashes are salted, so equal PINs never
// compare). It is keyed with a server secret, so a copy of the database alone
// cannot be searched for PINs, and bound to the tenant, so equal PINs of two
// workspaces do not match. "" without a key or a tenant: the PIN is then
// stored without one and takes no part in the uniqueness check.
func pinFingerprint(key []byte, tenantID, pin string) string {
	tenantID = strings.TrimSpace(tenantID)
	if len(key) == 0 || tenantID == "" || pin == "" {
		return ""
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(tenantID))
	mac.Write([]byte{0})
	mac.Write([]byte(pin))
	return hex.EncodeToString(mac.Sum(nil))
}
