package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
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

// resolveHookSecret decrypts a stored webhook HMAC secret (legacy unbound AAD).
func (s *DefaultWebhookService) resolveHookSecret(stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	return s.crypto.decrypt(stored)
}

// resolveHookSecretForCtx decrypts a webhook secret bound to the caller's
// tenant AAD, falling back to unbound AAD for ciphertexts written before AAD
// binding was introduced.
func (s *DefaultWebhookService) resolveHookSecretForCtx(ctx context.Context, stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	return s.crypto.decryptForTenant(tenant.FromContext(ctx).TenantID, stored)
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

// encryptWebhookSecretForCtx encrypts a raw webhook secret bound to the tenant AAD.
func (s *DefaultWebhookService) encryptWebhookSecretForCtx(ctx context.Context, raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	enc, err := s.crypto.encryptForTenant(tenant.FromContext(ctx).TenantID, raw)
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
	return c.encryptForTenant("", plaintext)
}

func (c *secretCrypto) encryptForTenant(tenantID, plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	return c.box.Seal(plaintext, strings.TrimSpace(tenantID))
}

func (c *secretCrypto) decrypt(stored string) (string, error) {
	return c.decryptForTenant("", stored)
}

func (c *secretCrypto) decryptForTenant(tenantID, stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	tid := strings.TrimSpace(tenantID)
	if tid != "" {
		if plain, err := c.box.Open(stored, tid); err == nil {
			return plain, nil
		}
	}
	return c.box.Open(stored, "")
}
