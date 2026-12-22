package identity

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// PINFingerprintPurpose names the key, derived from APP_ENCRYPTION_KEY, that
// till PIN fingerprints are made with.
const PINFingerprintPurpose = "pos-pin-fingerprint"

// PINFingerprint is the keyed digest stored beside a PIN's bcrypt hash so the
// database can keep PINs unique per company and quick PIN-only till login can
// locate the matching employee without scanning bcrypt hashes. It is keyed with
// a server secret and bound to the tenant, so equal PINs across workspaces do
// not match. Returns "" when key, tenantID, or pin is empty.
func PINFingerprint(key []byte, tenantID, pin string) string {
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
