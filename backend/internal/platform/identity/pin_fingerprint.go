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
	sum := PINDigester(key, tenantID)([]byte(pin))
	return hex.EncodeToString(sum[:])
}

// PINDigester returns a function that gives the raw digest of one PIN after
// another. It keeps its state between calls, so it is for one goroutine.
func PINDigester(key []byte, tenantID string) func(pin []byte) [sha256.Size]byte {
	mac := hmac.New(sha256.New, key)
	bound := append([]byte(strings.TrimSpace(tenantID)), 0)
	return func(pin []byte) (sum [sha256.Size]byte) {
		mac.Reset()
		mac.Write(bound)
		mac.Write(pin)
		mac.Sum(sum[:0])
		return sum
	}
}

// PINFingerprints is the PIN's fingerprint under each key, in their order. While
// APP_ENCRYPTION_KEY is being replaced a stored fingerprint may have been made
// with any of them. Empty when there is nothing to make one from.
func PINFingerprints(keys [][]byte, tenantID, pin string) []string {
	fingerprints := make([]string, 0, len(keys))
	for _, key := range keys {
		if fp := PINFingerprint(key, tenantID, pin); fp != "" {
			fingerprints = append(fingerprints, fp)
		}
	}
	return fingerprints
}
