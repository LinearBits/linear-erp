package loyalty

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// customerPointsMirror keeps the points copy on the customer row in step
// through customers.loyalty_mirror, resolved per call. Where the customers
// module is not available there is no customer copy to keep.
type customerPointsMirror struct {
	registry pluginkit.ServiceRegistry
}

func (m customerPointsMirror) MirrorLoyaltyBalance(ctx context.Context, balance plugincaps.CustomerLoyaltyBalance) error {
	customers, ok, err := pluginkit.ResolveOptional(ctx, m.registry, pluginkit.CustomerLoyaltyMirrorCapability)
	if err != nil || !ok {
		return err
	}
	return customers.MirrorLoyaltyBalance(ctx, balance)
}

// BalanceSaved lets memberships move the customer up a tier, where that app is
// on.
func (m customerPointsMirror) BalanceSaved(ctx context.Context, balance plugincaps.CustomerLoyaltyBalance) {
	members, ok, err := pluginkit.ResolveOptional(ctx, m.registry, pluginkit.MembershipTiersCapability)
	if err != nil || !ok {
		return
	}
	members.CustomerPointsChanged(ctx, balance.TenantID, balance.CompanyID, balance.CustomerID)
}
