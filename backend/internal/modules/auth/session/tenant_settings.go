package session

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// tenantHost returns the tenant's workspace host ("" when the tenant has none).
func (s *Service) tenantHost(ctx context.Context, tenantID string) (string, error) {
	if tenantID == "" {
		return "", nil
	}
	tenantData, err := s.tenants.GetTenant(ctx, tenantID)
	if err != nil || tenantData == nil {
		return "", err
	}
	host, _ := tenantData["host"].(string)
	return host, nil
}

// checkTenantLive refuses a session in a suspended or deleted tenant: the
// active-user check would reject every request after sign-in anyway, and the
// person should be told why instead of seeing an expired session.
func (s *Service) checkTenantLive(ctx context.Context, tenantID string) error {
	if strings.TrimSpace(tenantID) == "" {
		return nil
	}
	state, err := s.userRepo.GetTenantLifecycle(ctx, tenantID)
	if err != nil {
		return apperr.Internal("check workspace status", err)
	}
	switch state {
	case "suspended":
		return types.ErrWorkspaceSuspended
	case "deleted":
		return types.ErrWorkspaceDeleted
	}
	return nil
}

// tenantMFAEnforcement returns the tenant's MFA policy ("off", "admins", "all").
// A failed read is an error, never "off": that would let a user of an
// enforcing tenant in without a second factor.
func (s *Service) tenantMFAEnforcement(ctx context.Context, tenantID string) (string, error) {
	if tenantID == "" {
		return "off", nil
	}
	policy, err := s.userRepo.GetTenantMFAEnforcement(ctx, tenantID)
	if err != nil {
		return "", err
	}
	return strings.ToLower(strings.TrimSpace(policy)), nil
}
