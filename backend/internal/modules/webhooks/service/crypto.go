package service

import (
	"fmt"
	"regexp"

	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

// cipherTokenRe matches a sealed token so any encrypted secret that somehow
// reaches an error/log string can be scrubbed before persistence.
var cipherTokenRe = regexp.MustCompile(regexp.QuoteMeta(secretCipherPrefix) + `[A-Za-z0-9+/=]+`)

// redactSecretMaterial removes encrypted-secret tokens from a free-text string
// (e.g. an error message) so webhook HMAC secrets are never written to logs.
func redactSecretMaterial(s string) string {
	if s == "" {
		return s
	}
	return cipherTokenRe.ReplaceAllString(s, "[redacted-secret]")
}

// secretCipherPrefix starts every stored (encrypted) webhook secret.
const secretCipherPrefix = secretbox.Prefix

const maskedWebhookSecret = "***"

// resolveHookSecret decrypts a stored webhook HMAC secret.
func (s *DefaultWebhookService) resolveHookSecret(stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	return s.crypto.decrypt(stored)
}

// encryptWebhookSecretForStorage encrypts a raw secret before persisting on the webhook entity.
func (s *DefaultWebhookService) encryptWebhookSecretForStorage(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	enc, err := s.crypto.encrypt(raw)
	if err != nil {
		return "", fmt.Errorf("encrypt webhook secret: %w", err)
	}
	return enc, nil
}

// secretCrypto encrypts webhook HMAC secrets at rest.
type secretCrypto struct {
	box *secretbox.Box
}

func newSecretCrypto(appKey []byte, previousKeys ...[]byte) *secretCrypto {
	return &secretCrypto{box: secretbox.NewWithRotation(appKey, previousKeys, "webhook-secrets")}
}

func (c *secretCrypto) encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	return c.box.Seal(plaintext, "")
}

func (c *secretCrypto) decrypt(stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	return c.box.Open(stored, "")
}
