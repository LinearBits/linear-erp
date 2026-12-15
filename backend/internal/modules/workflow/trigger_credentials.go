package workflow

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	corehandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/core"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// webhookSecretPrefix marks an issued webhook signing secret so it is
// recognisable in an integrator's configuration.
const webhookSecretPrefix = "whsec_"

// WebhookSecret returns the signing secret of one workflow's HTTP webhook,
// or corehandlers.ErrTriggerSecretMissing when none has been issued.
func (s *Service) WebhookSecret(ctx context.Context, workflowID string) (string, error) {
	encrypted, err := s.repo.TriggerSecretCiphertext(ctx, webhookSecretName(workflowID))
	if errors.Is(err, errNotFound) {
		return "", corehandlers.ErrTriggerSecretMissing
	}
	if err != nil {
		return "", err
	}
	secret, err := s.crypto.Decrypt(encrypted, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return "", fmt.Errorf("decrypt webhook secret of workflow %s: %w", workflowID, err)
	}
	return secret, nil
}

// RotateWebhookSecret issues a new signing secret for the workflow's HTTP
// webhook and returns it. The previous secret stops working at once and
// the new one cannot be read again.
func (s *Service) RotateWebhookSecret(ctx context.Context, workflowID string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate webhook secret: %w", err)
	}
	secret := webhookSecretPrefix + hex.EncodeToString(raw)
	encrypted, err := s.crypto.Encrypt(secret, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return "", fmt.Errorf("encrypt webhook secret: %w", err)
	}
	if err := s.repo.PutTriggerSecret(ctx, webhookSecretName(workflowID), encrypted); err != nil {
		return "", err
	}
	return secret, nil
}
