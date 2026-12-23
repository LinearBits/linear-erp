// Package secretbox encrypts secrets at rest (workflow credentials, webhook
// signing secrets, TOTP seeds, workspace secrets) and derives signing keys.
//
// Implementation lives in github.com/LinearBits/linear-bits/shared/crypto so
// LinearBits repos share one audited HKDF-SHA256 AES-256-GCM envelope.
package secretbox

import (
	sharedcrypto "github.com/LinearBits/linear-bits/shared/crypto"
)

// KeySize is the length of the application encryption key and of every derived key.
const KeySize = sharedcrypto.SecretBoxKeySize

// Prefix starts every sealed value, so sealed text can be recognised (and
// scrubbed from logs) without decrypting it.
const Prefix = sharedcrypto.SecretBoxPrefix

// ErrOpen is returned when a sealed value is malformed or fails authentication
// (wrong key, wrong associated data, or tampering).
var ErrOpen = sharedcrypto.ErrSecretBoxOpen

// Box seals and opens values with AES-256-GCM under one purpose's key.
type Box = sharedcrypto.SecretBox

// DeriveKey returns the KeySize-byte key for purpose. It panics when the
// application key has the wrong length: config validates it at boot.
func DeriveKey(appKey []byte, purpose string) []byte {
	return sharedcrypto.DerivePurposeKey(appKey, purpose)
}

// DeriveKeys returns the keys for purpose, the one to sign with first and those
// of the previous application keys after it.
func DeriveKeys(appKey []byte, previousKeys [][]byte, purpose string) [][]byte {
	keys := [][]byte{DeriveKey(appKey, purpose)}
	for _, previous := range previousKeys {
		keys = append(keys, DeriveKey(previous, purpose))
	}
	return keys
}

// New returns the Box for purpose.
func New(appKey []byte, purpose string) *Box {
	return sharedcrypto.NewSecretBox(appKey, purpose)
}

// NewWithRotation returns a Box that seals with appKey and opens against appKey
// followed by previousKeys derived for purpose.
func NewWithRotation(appKey []byte, previousKeys [][]byte, purpose string) *Box {
	return sharedcrypto.NewSecretBoxWithRotation(appKey, previousKeys, purpose)
}

// IsSealed reports whether s has the form Seal produces.
func IsSealed(s string) bool { return sharedcrypto.IsSecretBoxSealed(s) }
