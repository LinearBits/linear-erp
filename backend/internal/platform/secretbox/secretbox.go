// Package secretbox encrypts secrets at rest (workflow credentials, webhook
// signing secrets, TOTP seeds, workspace secrets) and derives signing keys.
//
// Every key comes from the one application encryption key (APP_ENCRYPTION_KEY)
// through HKDF-SHA256 with a purpose label, so each use has its own key and no
// secret shares key material with the JWT signing keys.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/hkdf"
)

// KeySize is the length of the application encryption key and of every derived key.
const KeySize = 32

// Prefix starts every sealed value, so sealed text can be recognised (and
// scrubbed from logs) without decrypting it.
const Prefix = "enc:v1:"

// ErrOpen is returned when a sealed value is malformed or fails authentication
// (wrong key, wrong associated data, or tampering).
var ErrOpen = errors.New("secretbox: value cannot be decrypted")

// DeriveKey returns the KeySize-byte key for purpose. It panics when the
// application key has the wrong length: config validates it at boot.
func DeriveKey(appKey []byte, purpose string) []byte {
	if len(appKey) != KeySize {
		panic(fmt.Sprintf("secretbox: application key must be %d bytes, got %d", KeySize, len(appKey)))
	}
	if purpose == "" {
		panic("secretbox: purpose is required")
	}
	out := make([]byte, KeySize)
	if _, err := io.ReadFull(hkdf.New(sha256.New, appKey, nil, []byte("linearbits/"+purpose)), out); err != nil {
		panic(fmt.Sprintf("secretbox: derive key: %v", err))
	}
	return out
}

// Box seals and opens values with AES-256-GCM under one purpose's key.
type Box struct {
	aead cipher.AEAD
}

// New returns the Box for purpose.
func New(appKey []byte, purpose string) *Box {
	block, err := aes.NewCipher(DeriveKey(appKey, purpose))
	if err != nil {
		panic(fmt.Sprintf("secretbox: %v", err))
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(fmt.Sprintf("secretbox: %v", err))
	}
	return &Box{aead: aead}
}

// Seal encrypts plaintext and binds it to aad (for example the owning company
// ID), which Open must be given again. The result is printable text.
func (b *Box) Seal(plaintext, aad string) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("secretbox: nonce: %w", err)
	}
	sealed := b.aead.Seal(nonce, nonce, []byte(plaintext), []byte(aad))
	return Prefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Open decrypts a value produced by Seal with the same aad.
func (b *Box) Open(sealed, aad string) (string, error) {
	rest, ok := strings.CutPrefix(sealed, Prefix)
	if !ok {
		return "", ErrOpen
	}
	raw, err := base64.StdEncoding.DecodeString(rest)
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", ErrOpen
	}
	plain, err := b.aead.Open(nil, raw[:b.aead.NonceSize()], raw[b.aead.NonceSize():], []byte(aad))
	if err != nil {
		return "", ErrOpen
	}
	return string(plain), nil
}

// IsSealed reports whether s has the form Seal produces.
func IsSealed(s string) bool { return strings.HasPrefix(s, Prefix) }
