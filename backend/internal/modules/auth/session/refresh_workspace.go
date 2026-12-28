package session

import (
	"context"
	"errors"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// refreshWorkspaceTenant is the workspace a refresh is made for: the request
// host's tenant, or, when the API runs on its own host (api.<domain>) and every
// workspace page shares its refresh cookie, the workspace the page names in
// X-Tenant-Hint. "" when neither names one (the main site).
func (s *Service) refreshWorkspaceTenant(ctx context.Context, expectedTenantID string) (string, error) {
	if expectedTenantID != "" {
		return expectedTenantID, nil
	}
	workspace := tenant.SignupHintFromContext(ctx)
	if workspace == "" {
		return "", nil
	}
	t, err := s.resolveWorkspaceTenant(ctx, workspace)
	if err != nil {
		if errors.Is(err, types.ErrWorkspaceNotFound) {
			return "", types.ErrWrongWorkspace
		}
		return "", err
	}
	return t.ID, nil
}

// checkRefreshWorkspace refuses a refresh made on another workspace's address
// before the token is claimed, so the session stays usable on its own address
// (one browser shares the refresh cookie across workspace pages).
func (s *Service) checkRefreshWorkspace(ctx context.Context, refreshToken, expectedTenantID string) error {
	if expectedTenantID == "" {
		return nil
	}
	rec, err := s.refreshStore.Get(ctx, refreshToken)
	if err != nil || rec == nil {
		//nolint:nilerr // intentional fallback/not-found return
		return nil // validateRefreshToken reports it
	}
	if own := tenant.SanitizeID(rec.TenantID); own != "" && own != expectedTenantID {
		return types.ErrWrongWorkspace
	}
	return nil
}
