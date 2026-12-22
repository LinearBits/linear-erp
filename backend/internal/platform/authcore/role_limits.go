package authcore

import (
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RoleLimits defines operational limits per role for security-sensitive operations.
// Port of shared/ROLE_LIMITS from the frontend.
type RoleLimits struct {
	MaxDiscountPercent float64 // Maximum manual discount percentage (shared/rbac/manifest.yaml)
	CanVoidSale        bool    // Whether the role can void completed sales
	CanRefund          bool    // Whether the role can process refunds
	MaxRefundAmount    float64 // Maximum refund amount (0 = no limit)
	CanAdjustStock     bool    // Whether the role can adjust stock levels
	MaxStockAdjustment int     // Maximum stock adjustment qty (0 = no limit)
	CanApproveOrders   bool    // Whether the role can approve purchase/sales orders
	CanManageUsers     bool    // Whether the role can manage other users
	CanExportData      bool    // Whether the role can export data
	CanConfigureSystem bool    // Whether the role can change system settings
	// DiscountTier is the till tier whose company discount cap (Settings →
	// POS) replaces MaxDiscountPercent at checkout: cashier, supervisor or
	// manager; "" for roles outside the till tiers.
	DiscountTier string
	// Discounts holds each allowing role's own tier and percentage when a
	// person has several: a company sets its cap per tier, so which one is the
	// most generous is only known once those caps are applied
	// (plugincaps.RoleLimits.DiscountCap).
	Discounts []plugincaps.DiscountLimit
	// Roles are the built-in roles that allow the action, for a person with
	// several.
	Roles []string
}

// roleLimits maps base_role_type → operational limits.
// These are enforced server-side to prevent client bypass.
var roleLimits = map[string]RoleLimits{
	"platform_admin": {
		CanVoidSale: true, CanRefund: true,
		CanAdjustStock: true, CanApproveOrders: true, CanManageUsers: true,
		CanExportData: true, CanConfigureSystem: true,
	},
	"tenant_admin": {
		CanVoidSale: true, CanRefund: true,
		CanAdjustStock: true, CanApproveOrders: true, CanManageUsers: true,
		CanExportData: true, CanConfigureSystem: true,
	},
	"company_admin": {
		CanVoidSale: true, CanRefund: true,
		CanAdjustStock: true, CanApproveOrders: true, CanManageUsers: true,
		CanExportData: true, CanConfigureSystem: true,
	},
	"manager": {
		CanVoidSale: true, CanRefund: true,
		MaxRefundAmount: 0, CanAdjustStock: true, CanApproveOrders: true,
		CanManageUsers: false, CanExportData: true, CanConfigureSystem: false,
	},
	// Supervisors void sales and approve cashiers' voids (sale:void).
	"supervisor": {
		CanVoidSale: true, CanRefund: true,
		MaxRefundAmount: 500, CanAdjustStock: false, CanApproveOrders: false,
		CanManageUsers: false, CanExportData: true, CanConfigureSystem: false,
	},
	"inventory_manager": {
		CanVoidSale: false, CanRefund: false,
		CanAdjustStock: true, MaxStockAdjustment: 0, CanApproveOrders: true,
		CanManageUsers: false, CanExportData: true, CanConfigureSystem: false,
	},
	"cashier": {
		CanVoidSale: false, CanRefund: false,
		CanAdjustStock: false, CanApproveOrders: false,
		CanManageUsers: false, CanExportData: false, CanConfigureSystem: false,
	},
	"sales_rep": {
		CanVoidSale: false, CanRefund: false,
		CanAdjustStock: false, CanApproveOrders: false,
		CanManageUsers: false, CanExportData: false, CanConfigureSystem: false,
	},
	"inventory_staff": {
		CanVoidSale: false, CanRefund: false,
		CanAdjustStock: true, MaxStockAdjustment: 100,
		CanManageUsers: false, CanExportData: true, CanConfigureSystem: false,
	},
	"inventory_clerk": {
		CanVoidSale: false, CanRefund: false,
		CanAdjustStock: false, CanApproveOrders: false,
		CanManageUsers: false, CanExportData: false, CanConfigureSystem: false,
	},
	"accountant": {
		CanVoidSale: false, CanRefund: false,
		CanAdjustStock: false, CanApproveOrders: false,
		CanManageUsers: false, CanExportData: true, CanConfigureSystem: false,
	},
	"viewer": {
		CanVoidSale: false, CanRefund: false,
		CanAdjustStock: false, CanApproveOrders: false,
		CanManageUsers: false, CanExportData: false, CanConfigureSystem: false,
	},
}

// GetRoleLimits returns the operational limits for a role. The tenant-admin
// aliases (owner, admin) share tenant_admin's limits. POS session JWT markers
// share the till tier they stand in for (supervisor, company admin). Other
// unknown roles get the most restrictive defaults (viewer-like).
func GetRoleLimits(role string) RoleLimits {
	role = strings.ToLower(strings.TrimSpace(role))
	switch role {
	case "pos_supervisor":
		role = "supervisor"
	case "pos_admin":
		role = "company_admin"
	}
	limits, ok := roleLimits[role]
	switch {
	case ok:
	case tenant.IsTenantAdminRole(role):
		role, limits = "tenant_admin", roleLimits["tenant_admin"]
	default:
		limits = roleLimits["viewer"]
	}
	limits.MaxDiscountPercent = float64(generatedRoleMaxDiscountPercent[role])
	limits.DiscountTier = discountTier(role)
	return limits
}

// mergeRoleLimits is the most generous of the limits of the roles that allow
// one action. A maximum counts only with the permission it bounds: a role that
// cannot refund has no refund maximum, and its zero must not read as another
// role's "no limit".
func mergeRoleLimits(all []RoleLimits) RoleLimits {
	if len(all) == 1 {
		return all[0]
	}
	var out RoleLimits
	for _, l := range all {
		if l.CanRefund {
			if !out.CanRefund {
				out.MaxRefundAmount = l.MaxRefundAmount
			} else if out.MaxRefundAmount != 0 && (l.MaxRefundAmount == 0 || l.MaxRefundAmount > out.MaxRefundAmount) {
				out.MaxRefundAmount = l.MaxRefundAmount
			}
			out.CanRefund = true
		}
		if l.CanAdjustStock {
			if !out.CanAdjustStock {
				out.MaxStockAdjustment = l.MaxStockAdjustment
			} else if out.MaxStockAdjustment != 0 && (l.MaxStockAdjustment == 0 || l.MaxStockAdjustment > out.MaxStockAdjustment) {
				out.MaxStockAdjustment = l.MaxStockAdjustment
			}
			out.CanAdjustStock = true
		}
		out.CanVoidSale = out.CanVoidSale || l.CanVoidSale
		out.CanApproveOrders = out.CanApproveOrders || l.CanApproveOrders
		out.CanManageUsers = out.CanManageUsers || l.CanManageUsers
		out.CanExportData = out.CanExportData || l.CanExportData
		out.CanConfigureSystem = out.CanConfigureSystem || l.CanConfigureSystem
		discount := plugincaps.DiscountLimit{Tier: l.DiscountTier, Percent: l.MaxDiscountPercent}
		if len(out.Discounts) == 0 || l.MaxDiscountPercent > out.MaxDiscountPercent {
			out.MaxDiscountPercent, out.DiscountTier = l.MaxDiscountPercent, l.DiscountTier
		}
		if !slices.Contains(out.Discounts, discount) {
			out.Discounts = append(out.Discounts, discount)
		}
	}
	return out
}

// PluginLimits are the limits as modules read them.
func (l RoleLimits) PluginLimits() plugincaps.RoleLimits {
	return plugincaps.RoleLimits{
		MaxDiscountPercent: l.MaxDiscountPercent,
		CanVoidSale:        l.CanVoidSale,
		CanRefund:          l.CanRefund,
		MaxRefundAmount:    l.MaxRefundAmount,
		CanAdjustStock:     l.CanAdjustStock,
		MaxStockAdjustment: l.MaxStockAdjustment,
		CanApproveOrders:   l.CanApproveOrders,
		CanManageUsers:     l.CanManageUsers,
		CanExportData:      l.CanExportData,
		CanConfigureSystem: l.CanConfigureSystem,
		DiscountTier:       l.DiscountTier,
		Discounts:          l.Discounts,
		Roles:              l.Roles,
	}
}

// discountTier is the till tier of a base role: the tier a company sets one
// discount cap for in Settings → POS.
func discountTier(role string) string {
	switch role {
	case "cashier", "pos_cashier", "pos_user":
		return "cashier"
	case "supervisor":
		return "supervisor"
	case "manager":
		return "manager"
	}
	return ""
}

// IsTenantWideRole returns true for roles that operate at the tenant or platform
// level and are NOT scoped to a single company. These roles bypass per-company
// enforcement because they inherently have cross-company access.
//
// The tenant-admin authority set is the single source of truth
// (tenant.IsTenantAdminRole — tenant_admin, owner, admin, and platform-admin
// aliases). "owner" in particular is a full tenant authority everywhere else
// (tenant.IsTenantAdminRole, rbac.go), so it must also be exempt from
// per-company hard rejection. setup_admin is additionally tenant-wide for
// company-scope purposes even though it is not a tenant-admin role.
func IsTenantWideRole(role string) bool {
	if tenant.IsTenantAdminRole(role) {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "setup_admin":
		return true
	default:
		return false
	}
}
