package service

import "strings"

// encryptWorkspaceSecret seals a tenant's secret (the OIDC client secret),
// bound to the tenant so it cannot be replayed onto another tenant's row.
func (s *DefaultService) encryptWorkspaceSecret(tenantID, plaintext string) (string, error) {
	plaintext = strings.TrimSpace(plaintext)
	if plaintext == "" {
		return "", nil
	}
	return s.workspaceSecrets.Seal(plaintext, tenantID)
}

func (s *DefaultService) decryptWorkspaceSecret(tenantID, stored string) (string, error) {
	stored = strings.TrimSpace(stored)
	if stored == "" {
		return "", nil
	}
	return s.workspaceSecrets.Open(stored, tenantID)
}
