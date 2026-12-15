package users

import (
	"context"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
)

// EnsureCompanyEmployee gives a staff account that joins companyID an
// employee record there (authrepo.EnsureCompanyEmployee).
func (s *Service) EnsureCompanyEmployee(ctx context.Context, userID, tenantID, companyID, roleType string) error {
	return authrepo.EnsureCompanyEmployee(ctx, s.crud, s.userRepo, userID, tenantID, companyID, roleType)
}
