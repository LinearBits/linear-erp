package workflow

import "github.com/LinearBits/linear-erp/internal/platform/secretbox"

// SecretCrypto encrypts workflow credentials and bot tokens at rest, bound to
// the owning company so a value copied to another company does not decrypt.
type SecretCrypto struct {
	box *secretbox.Box
}

// NewSecretCrypto builds the helper from the application encryption key.
func NewSecretCrypto(appKey []byte) *SecretCrypto {
	return &SecretCrypto{box: secretbox.New(appKey, "workflow-secrets")}
}

// Encrypt seals plaintext for companyID.
func (c *SecretCrypto) Encrypt(plaintext, companyID string) (string, error) {
	return c.box.Seal(plaintext, companyID)
}

// Decrypt opens a value Encrypt produced for companyID.
func (c *SecretCrypto) Decrypt(ciphertext, companyID string) (string, error) {
	return c.box.Open(ciphertext, companyID)
}
