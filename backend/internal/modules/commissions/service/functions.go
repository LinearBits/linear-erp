package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions registers commissions logic functions.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterTyped(registry, "calculateCommission", svc.CalculateCommission,
		functions.WithPermission("commission_entries", plugincaps.ActionCreate), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getCommissionPayout", svc.GetCommissionPayout,
		functions.WithPermission("commission_entries", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "approveCommissionEntries", svc.ApproveCommissionEntries,
		functions.WithPermission("commission_entries", plugincaps.ActionEdit))
	functions.RegisterTyped(registry, "markCommissionEntriesPaid", svc.MarkCommissionEntriesPaid,
		functions.WithPermission("commission_entries", plugincaps.ActionEdit))
	functions.RegisterTyped(registry, "voidCommissionEntries", svc.VoidCommissionEntries,
		functions.WithPermission("commission_entries", plugincaps.ActionEdit))
}
