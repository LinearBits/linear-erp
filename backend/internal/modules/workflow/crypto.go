package workflow

import "github.com/LinearBits/linear-erp/internal/platform/secretbox"

// SecretCrypto encrypts workflow credentials and bot tokens at rest, bound to
// the owning company so a value copied to another company does not decrypt.
type SecretCrypto struct {
	box *secretbox.Box
}

// NewSecretCrypto builds the helper from the application encryption key and the
// keys it replaces, which still open what they sealed.
func NewSecretCrypto(appKey []byte, previousKeys ...[]byte) *SecretCrypto {
	return &SecretCrypto{box: secretbox.NewWithRotation(appKey, previousKeys, "workflow-secrets")}
}

// Encrypt seals plaintext for companyID.
func (c *SecretCrypto) Encrypt(plaintext, companyID string) (string, error) {
	return c.box.Seal(plaintext, companyID)
}

// Decrypt opens a value Encrypt produced for companyID.
func (c *SecretCrypto) Decrypt(ciphertext, companyID string) (string, error) {
	return c.box.Open(ciphertext, companyID)
}
