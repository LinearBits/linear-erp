package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterFunctions registers the POS functions. deps.Registry backs the
// authorization checks that go beyond the declarative
// functions.WithPermission gate.
func RegisterFunctions(registry *functions.Registry, svc Service, deps pluginkit.ServiceDeps) {
	authz := pluginkit.AuthorizationFromRegistry(deps.Registry)
	if def, ok := svc.(*DefaultService); ok {
		functions.RegisterTyped(registry, "getPosTerminalConfig", def.GetPosTerminalConfig,
			functions.WithPermission("pos", plugincaps.ActionView), functions.WithReadOnly())
		functions.RegisterTyped(registry, "savePosTerminalConfig", def.SavePosTerminalConfig,
			functions.WithPermission("pos", plugincaps.ActionView))
		// Remote approvals: the decide step additionally requires pos:admin.
		functions.RegisterTyped(registry, "requestPosRemoteApproval", def.RequestRemoteApproval,
			functions.WithPermission("pos", plugincaps.ActionView))
		functions.RegisterTyped(registry, "decidePosRemoteApproval", def.DecideRemoteApproval,
			functions.WithPermission("pos", plugincaps.ActionView))
		functions.RegisterTyped(registry, "claimPosRemoteApproval", def.ClaimRemoteApproval,
			functions.WithPermission("pos", plugincaps.ActionView))
		functions.RegisterTyped(registry, "fireKitchenTicket", def.FireKitchenTicket,
			functions.WithPermission("pos", plugincaps.ActionView))
		functions.RegisterTyped(registry, "updateKitchenTicketStatus", def.UpdateKitchenTicketStatus,
			functions.WithPermission("pos", plugincaps.ActionView),
			functions.WithLifecycle(functions.Lifecycle{
				Entity: "POSKitchenTicket", IDKey: "ticket_id",
				ActionKey: "status", Actions: []string{"in_prep", "ready", "served", "cancelled"},
			}))
		functions.RegisterTyped(registry, "bumpKitchenTicket", def.BumpKitchenTicket,
			functions.WithPermission("pos", plugincaps.ActionView),
			functions.WithLifecycle(functions.Lifecycle{Entity: "POSKitchenTicket", Verb: "bump", IDKey: "ticket_id"}))
		functions.RegisterTyped(registry, "recallKitchenTicket", def.RecallKitchenTicket,
			functions.WithPermission("pos", plugincaps.ActionView),
			functions.WithLifecycle(functions.Lifecycle{Entity: "POSKitchenTicket", Verb: "recall", IDKey: "ticket_id"}))
		functions.RegisterTyped(registry, "getActiveKitchenTickets", def.GetActiveKitchenTickets,
			functions.WithPermission("pos", plugincaps.ActionView), functions.WithReadOnly())
		functions.RegisterTyped(registry, "listTableChecks", def.ListTableChecks,
			functions.WithPermission("pos", plugincaps.ActionView), functions.WithReadOnly())
		functions.RegisterTyped(registry, "splitCheckBySeat", def.SplitCheckBySeat,
			functions.WithPermission("pos", plugincaps.ActionView), functions.WithReadOnly())
		functions.RegisterTyped(registry, "settleKitchenTickets", def.SettleKitchenTickets,
			functions.WithPermission("pos", plugincaps.ActionView))
	}
	// adjustRegisterCash is the terminal's float from / drop to the safe.
	functions.RegisterTyped(
		registry,
		"adjustRegisterCash",
		svc.RecordDrawerCash,
		functions.WithPermission("cashmovement", plugincaps.ActionCreate),
		functions.WithRecord("CashierSession", "session_id"),
	)
	functions.RegisterTyped(
		registry,
		"getPosInitData",
		svc.GetPosInitData,
		functions.WithPermission("pos", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getProductVariants",
		svc.GetProductVariants,
		functions.WithPermission("pos", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"resolvePosRegisterContext",
		svc.ResolvePosRegisterContext,
		functions.WithPermission("pos", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getPosUsers",
		svc.GetPosUsers,
		functions.WithPermission("pos", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"openPosSession",
		svc.OpenSession,
		functions.WithPermission("cashiersession", plugincaps.ActionCreate),
		functions.WithRecord("Register", "register_id"),
	)
	functions.RegisterTyped(
		registry,
		"getSessions",
		svc.GetSessions,
		functions.WithPermission("cashiersession", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"recordPosProductClick",
		svc.RecordPosProductClick,
		functions.WithPermission("pos", plugincaps.ActionView),
	)
	registerPosPolicyFunctions(registry, svc)
	registerPosSessionFunctions(registry, svc, authz)
}
