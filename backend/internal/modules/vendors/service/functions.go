package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions wires the vendor lifecycle and the price lookup into the
// platform function registry; a vendor's status changes only through these (entitypolicy). The
// row is locked for the transition, so a concurrent activate and suspend
// cannot both apply.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterMapLifecycleLocked(registry, "activateVendor", "vendor",
		"vendor", plugincaps.ActionEdit, svc.deps, svc.ActivateVendor)
	functions.RegisterMapLifecycleLocked(registry, "suspendVendor", "vendor",
		"vendor", plugincaps.ActionEdit, svc.deps, svc.SuspendVendor)
	functions.RegisterTyped(registry, "getSupplierPrices", svc.GetSupplierPrices,
		functions.WithPermission("purchaseorder", plugincaps.ActionView), functions.WithReadOnly())
}
