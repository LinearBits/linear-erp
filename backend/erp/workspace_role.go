package erp

import (
	"context"
	"strings"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// workspaceRole is the role an account holds in a workspace, and in a company
// of it when companyID is set, by ERP's own sign-in rule: the strongest grant
// in effect there (authrepo.SelectEffectiveUserRole), a custom role carrying
// its base role. Without a company it is the role in the company a sign-in
// lands in. Nil means the account holds no role there and cannot open it.
//
// The LinearBits session, the workspace list, and ERP's password sign-in all
// read roles through this one rule, so a member sees and gets the same role
// whichever way they come in.
func (r *Runtime) workspaceRole(ctx context.Context, userID, tenantID, companyID string) (*authrepo.ResolvedRoleIdentity, error) {
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	ri, err := authrepo.NewUserRepository(r.app.DBPool()).GetResolvedRoleIdentity(scoped, userID)
	if err != nil || ri == nil || strings.TrimSpace(ri.RoleType) == "" {
		return nil, err
	}
	return ri, nil
}

// seesEveryCompany reports whether a role administers the whole workspace,
// and so may open each of its companies without a grant in it.
func seesEveryCompany(ri *authrepo.ResolvedRoleIdentity) bool {
	if ri == nil {
		return false
	}
	for _, role := range []string{ri.RoleType, ri.BaseRoleType} {
		switch strings.ToLower(strings.TrimSpace(role)) {
		case "tenant_admin", "owner", "admin", "platform_admin":
			return true
		}
	}
	return false
}
