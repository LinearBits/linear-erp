// Package webpush implements RFC 8291 (aes128gcm) payload encryption and
// RFC 8292 (VAPID ES256) Web Push delivery using only the Go standard library
// and safehttp SSRF-guarded HTTP transport.
package webpush

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"strings"
	"time"
)

const vapidDeriveInfo = "linear-erp-webpush-vapid-v1"

// VAPIDKeys holds a P-256 signing keypair for RFC 8292 VAPID authentication.
type VAPIDKeys struct {
	private *ecdsa.PrivateKey
	pubRaw  []byte // 65-byte uncompressed SEC1 point
}

// ResolveVAPIDKeys loads explicit WEB_PUSH_VAPID_PUBLIC_KEY and
// WEB_PUSH_VAPID_PRIVATE_KEY env vars when present, or deterministically
// derives a P-256 VAPID keypair from encryptionKey via HKDF-SHA256.
// Returns (nil, nil) when neither source is available.
func ResolveVAPIDKeys(encryptionKey []byte) (*VAPIDKeys, error) {
	pubEnv := strings.TrimSpace(os.Getenv("WEB_PUSH_VAPID_PUBLIC_KEY"))
	privEnv := strings.TrimSpace(os.Getenv("WEB_PUSH_VAPID_PRIVATE_KEY"))
	if pubEnv != "" || privEnv != "" {
		if pubEnv == "" || privEnv == "" {
			return nil, errors.New("webpush: both WEB_PUSH_VAPID_PUBLIC_KEY and WEB_PUSH_VAPID_PRIVATE_KEY must be set")
		}
		return parseVAPIDKeys(pubEnv, privEnv)
	}
	if len(encryptionKey) == 0 {
		return nil, nil //nolint:nilnil // Web Push stays gracefully disabled when no key is configured.
	}
	return deriveVAPIDKeys(encryptionKey)
}

func parseVAPIDKeys(pubB64, privB64 string) (*VAPIDKeys, error) {
	pubRaw, err := base64.RawURLEncoding.DecodeString(pubB64)
	if err != nil {
		return nil, fmt.Errorf("webpush: decode vapid public key: %w", err)
	}
	privRaw, err := base64.RawURLEncoding.DecodeString(privB64)
	if err != nil {
		return nil, fmt.Errorf("webpush: decode vapid private key: %w", err)
	}
	ecdhPriv, err := ecdh.P256().NewPrivateKey(privRaw)
	if err != nil {
		return nil, fmt.Errorf("webpush: invalid vapid private key: %w", err)
	}
	derivedPub := ecdhPriv.PublicKey().Bytes()
	if string(derivedPub) != string(pubRaw) {
		return nil, errors.New("webpush: vapid public key does not match private key")
	}
	return fromECDHPrivate(privRaw, derivedPub)
}

func deriveVAPIDKeys(root []byte) (*VAPIDKeys, error) {
	// Derive candidate scalars deterministically until one falls in [1, N-1].
	order := elliptic.P256().Params().N
	for counter := byte(0); counter < 16; counter++ {
		info := append([]byte(vapidDeriveInfo), counter)
		scalarBytes, err := hkdf.Key(sha256.New, root, nil, string(info), 32)
		if err != nil {
			return nil, fmt.Errorf("webpush: derive vapid key: %w", err)
		}
		d := new(big.Int).SetBytes(scalarBytes)
		if d.Sign() <= 0 || d.Cmp(order) >= 0 {
			continue
		}
		ecdhPriv, err := ecdh.P256().NewPrivateKey(scalarBytes)
		if err != nil {
			continue
		}
		return fromECDHPrivate(scalarBytes, ecdhPriv.PublicKey().Bytes())
	}
	return nil, errors.New("webpush: failed to derive valid P-256 scalar")
}

func fromECDHPrivate(privRaw, pubRaw []byte) (*VAPIDKeys, error) {
	curve := elliptic.P256()
	x := new(big.Int).SetBytes(pubRaw[1:33])
	y := new(big.Int).SetBytes(pubRaw[33:65])
	priv := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{Curve: curve, X: x, Y: y},
		D:         new(big.Int).SetBytes(privRaw),
	}
	return &VAPIDKeys{private: priv, pubRaw: append([]byte(nil), pubRaw...)}, nil
}

// PublicKey returns the base64url-encoded uncompressed P-256 VAPID public key.
func (k *VAPIDKeys) PublicKey() string {
	return base64.RawURLEncoding.EncodeToString(k.pubRaw)
}

// SignAuthorization creates the RFC 8292 `vapid t=<jwt>, k=<pub>` header value.
func (k *VAPIDKeys) SignAuthorization(endpoint, subject string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", errors.New("webpush: invalid endpoint url")
	}
	if subject == "" {
		subject = "mailto:notifications@linearbits.local"
	}
	aud := u.Scheme + "://" + u.Host
	headerJSON := `{"typ":"JWT","alg":"ES256"}`
	claimsJSON, err := json.Marshal(struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}{
		Aud: aud,
		Exp: now.Add(12 * time.Hour).Unix(),
		Sub: subject,
	})
	if err != nil {
		return "", fmt.Errorf("webpush: encode vapid claims: %w", err)
	}
	signingInput := base64.RawURLEncoding.EncodeToString([]byte(headerJSON)) + "." +
		base64.RawURLEncoding.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, k.private, digest[:])
	if err != nil {
		return "", fmt.Errorf("webpush: sign vapid jwt: %w", err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	token := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
	return "vapid t=" + token + ", k=" + k.PublicKey(), nil
}
