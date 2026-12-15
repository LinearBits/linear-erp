package capabilities

import (
	"context"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// authcorePermissionEngine adapts platform/authcore's package-level RBAC/ABAC
// functions to the pluginkit.PermissionEngine port. It is the single place in
// the codebase that is allowed to call platformauth.CheckPermission directly
// on behalf of the authorization port — every other consumer of permission
// checks goes through the injected engine (or, further out, the injected
// plugincaps.AuthorizationPort).
type authcorePermissionEngine struct{}

// NewAuthcorePermissionEngine returns the production PermissionEngine backed
// by platform/authcore's RBAC + custom-role + ABAC resolution.
func NewAuthcorePermissionEngine() pluginkit.PermissionEngine {
	return authcorePermissionEngine{}
}

func (authcorePermissionEngine) CheckPermission(ctx context.Context, resource, action string) error {
	return platformauth.CheckPermission(ctx, resource, platformauth.Action(action))
}

func (authcorePermissionEngine) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	limits, err := platformauth.CheckPermissionWithLimits(ctx, resource, platformauth.Action(action))
	if err != nil {
		return plugincaps.RoleLimits{}, err
	}
	return plugincaps.RoleLimits{
		MaxDiscountPercent: limits.MaxDiscountPercent,
		CanVoidSale:        limits.CanVoidSale,
		CanRefund:          limits.CanRefund,
		MaxRefundAmount:    limits.MaxRefundAmount,
		CanAdjustStock:     limits.CanAdjustStock,
		MaxStockAdjustment: limits.MaxStockAdjustment,
		CanApproveOrders:   limits.CanApproveOrders,
		CanManageUsers:     limits.CanManageUsers,
		CanExportData:      limits.CanExportData,
		CanConfigureSystem: limits.CanConfigureSystem,
		DiscountTier:       limits.DiscountTier,
	}, nil
}

func (authcorePermissionEngine) ListEffectivePermissions(ctx context.Context, role, roleID, baseRoleType string) map[string]map[string]bool {
	return platformauth.ListEffectivePermissions(ctx, role, roleID, baseRoleType)
}

func (authcorePermissionEngine) NormalizeAction(action string) string {
	return string(platformauth.NormalizeAction(action))
}

var _ pluginkit.PermissionEngine = authcorePermissionEngine{}
