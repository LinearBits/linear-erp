package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions registers commissions logic functions. Approving and
// voiding are steps on an entry that a workflow can take; paying one also needs
// to know where the money comes from.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterTyped(registry, "calculateCommission", svc.CalculateCommission,
		functions.WithPermission("commission_entries", plugincaps.ActionCreate), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getCommissionPayout", svc.GetCommissionPayout,
		functions.WithPermission("commission_entries", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "approveCommissionEntries", svc.ApproveCommissionEntries,
		functions.WithPermission("commission_entries", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "commissionEntry", Verb: "approve", ReasonKey: "reason"}))
	functions.RegisterTyped(registry, "markCommissionEntriesPaid", svc.MarkCommissionEntriesPaid,
		functions.WithPermission("commission_entries", plugincaps.ActionEdit),
		functions.WithRecord(entityCommissionEntry, "id"))
	functions.RegisterTyped(registry, "voidCommissionEntries", svc.VoidCommissionEntries,
		functions.WithPermission("commission_entries", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "commissionEntry", Verb: "void", ReasonKey: "reason", ReasonRequired: true}))
}
