package capabilities

import (
	"context"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type userLookupPort struct {
	repo authrepo.UserRepository
}

// NewUserLookupPort adapts the auth user repository to plugincaps.UserLookupPort.
func NewUserLookupPort(repo authrepo.UserRepository) plugincaps.UserLookupPort {
	return &userLookupPort{repo: repo}
}

func (p *userLookupPort) FindByID(ctx context.Context, id string) (map[string]any, error) {
	u, err := p.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":        u.ID,
		"tenant_id": u.TenantID,
		"email":     u.Email,
		"full_name": u.FullName,
		"status":    u.Status,
		"pos_only":  u.PosOnly,
	}, nil
}

func (p *userLookupPort) FindByEmail(ctx context.Context, email string) (map[string]any, error) {
	u, err := p.repo.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":        u.ID,
		"tenant_id": u.TenantID,
		"email":     u.Email,
		"full_name": u.FullName,
		"status":    u.Status,
	}, nil
}

func (p *userLookupPort) GetEffectiveRoleForUser(ctx context.Context, userID string) (string, error) {
	return p.repo.GetEffectiveRoleForUser(ctx, userID)
}

func (p *userLookupPort) GetCompanyTenantID(ctx context.Context, companyID string) (string, error) {
	return p.repo.GetCompanyTenantID(ctx, companyID)
}

func (p *userLookupPort) GetRoleForCompany(ctx context.Context, userID, companyID string) (string, error) {
	r, err := p.repo.GetRoleForCompany(ctx, userID, companyID)
	if err != nil {
		return "", err
	}
	if r == nil {
		return "", nil
	}
	return r.RoleType, nil
}

var _ plugincaps.UserLookupPort = (*userLookupPort)(nil)
