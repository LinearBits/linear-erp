package session

import (
	"context"
	"strings"

	loginplatform "github.com/LinearBits/linear-erp/internal/modules/auth/http/login/platform"
	loginpos "github.com/LinearBits/linear-erp/internal/modules/auth/http/login/pos"
	loginpublic "github.com/LinearBits/linear-erp/internal/modules/auth/http/login/public"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
)

// shopSetupPath is the shop setup page an owner who signed up but has no
// workspace yet lands on.
const shopSetupPath = "/tenantonboarding"

// ResolveLoginRedirect resolves the post-login navigation target: platform
// operators the admin panel, cashiers the till, customers the portal, an
// owner without a workspace the shop setup, and other tenant users the
// Companies hub (/companies). Every path is below the ERP's own address (/erp).
func (s *Service) ResolveLoginRedirect(
	ctx context.Context,
	identity *Identity,
	user *types.User,
	tenantHost string,
) LoginRedirect {
	_ = ctx
	_ = tenantHost
	return defaultLoginRedirect(identity, user)
}

func defaultLoginRedirect(identity *Identity, user *types.User) LoginRedirect {
	role := resolveLoginRole(identity, user)
	if isPlatformAdminRole(role) {
		return LoginRedirect{URL: loginplatform.AdminPanelPath, Surface: loginplatform.SurfacePlatform}
	}
	if isPOSLoginRole(role) {
		return LoginRedirect{URL: loginpos.POSPath, Surface: loginpos.SurfacePOS}
	}
	if strings.EqualFold(role, "customer") || (identity != nil && strings.EqualFold(identity.BaseRoleType, "customer")) {
		return LoginRedirect{URL: "/customers/portal", Surface: loginpublic.SurfaceTenant}
	}
	if needsShopSetup(identity, role) {
		return LoginRedirect{URL: shopSetupPath, Surface: loginpublic.SurfaceTenant}
	}
	return LoginRedirect{
		URL:     loginpublic.CompaniesPath,
		Surface: loginpublic.SurfaceTenant,
	}
}

// needsShopSetup reports an account that signed up as a shop owner
// (setup_admin) and has not created its workspace yet.
func needsShopSetup(identity *Identity, role string) bool {
	if identity == nil || strings.TrimSpace(identity.TenantID) != "" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(role), "setup_admin")
}

func resolveLoginRole(identity *Identity, user *types.User) string {
	if identity != nil {
		if role := strings.TrimSpace(identity.Role); role != "" {
			return role
		}
		if role := strings.TrimSpace(identity.BaseRoleType); role != "" {
			return role
		}
	}
	if user != nil {
		if role := strings.TrimSpace(user.RoleType); role != "" {
			return role
		}
	}
	return ""
}

func isPlatformAdminRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "platform_admin":
		return true
	default:
		return false
	}
}

func isPOSLoginRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "cashier", "pos_cashier", "pos_user":
		return true
	default:
		return false
	}
}
