package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions maps the customers service methods to the function registry.
func RegisterFunctions(registry *functions.Registry, svc Service) {
	functions.RegisterTyped(registry, "getCustomer", svc.GetCustomerVisible,
		functions.WithPermission("customer", plugincaps.ActionView), functions.WithReadOnly())

	// CRM Interactions
	functions.RegisterTyped(registry, "logInteraction", svc.LogInteraction,
		functions.WithPermission("customer", plugincaps.ActionEdit))
	functions.RegisterTyped(registry, "listInteractions", svc.ListInteractions,
		functions.WithPermission("customer", plugincaps.ActionView), functions.WithReadOnly())
	// Goodwill store credit: the service also requires a manager and a reason.
	functions.RegisterTyped(registry, "issueGoodwillStoreCredit", svc.IssueGoodwillStoreCredit,
		functions.WithPermission("customer", plugincaps.ActionEdit))
}
