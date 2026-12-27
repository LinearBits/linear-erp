package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntitySubscriptionPlan     = "SubscriptionPlan"
	EntityCustomerSubscription = "CustomerSubscription"
)

// A plan is a catalog row. draft, active and inactive are ordinary saves.
// Retiring a plan uses the archive flag, not a status.
var subscriptionPlanStatuses = []string{"draft", "active", "inactive"}
var customerSubscriptionStatuses = []string{"pending", "active", "paused", "overdue", "cancelled"}

// customerSubscriptionServerFields are set only by the lifecycle functions and
// the renewal job; generic creates and updates strip them.
var customerSubscriptionServerFields = []string{
	"status", "started_at", "cancelled_at", "cancel_reason",
	"current_period_start", "current_period_end", "last_invoice_id", "billing_anchor",
}

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which these tables' status checks refuse.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec returns the subscriptions entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "subscriptions",
		Title:            "Subscription Billing",
		Description:      "Subscription plans and the customers subscribed to them",
		CatalogStatus:    "promoted",
		EnabledByDefault: true,
		Permissions:      []entityplugin.PermissionSpec{{Resource: "customersubscription", Actions: []string{"edit"}}},
		// Renewals read the subscriptions' open invoices from finance; a plan
		// that spreads its revenue needs finance's deferred revenue account.
		Uses: []pluginkit.Capability{
			pluginkit.Capability(plugincaps.CapFinanceDocuments),
			pluginkit.Capability(plugincaps.CapFinanceLookup),
			// Sales emails the invoices of the subscriptions that ask for it.
			pluginkit.Capability(plugincaps.CapInvoiceEmails),
			// Customers names who gets a customer's invoices, and with them the
			// mail about an unpaid one.
			pluginkit.Capability(plugincaps.CapInvoiceContacts),
		},
		Entities: []entityplugin.EntitySpec{
			{
				Name:            EntitySubscriptionPlan,
				Table:           "subscription_plans",
				PolicyFlags:     pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable | pluginkit.FlagSoftDeletable,
				AllowedStatuses: subscriptionPlanStatuses,
				DefaultStatus:   "draft",
				RequiredFields:  []string{"name"},
			},
			{
				Name:                EntityCustomerSubscription,
				Table:               "customer_subscriptions",
				PolicyFlags:         archiveOnly,
				AllowedStatuses:     customerSubscriptionStatuses,
				DefaultStatus:       "pending",
				RequiredFields:      []string{"customer_id"},
				RestrictedFields:    customerSubscriptionServerFields,
				AllowedFilterFields: []string{"customer_id", "plan_id", "cancelled_at"},
				Transitions: []pluginkit.StatusTransition{
					{From: "pending", To: "active"},
					{From: "active", To: "paused"},
					{From: "paused", To: "active"},
					{From: "active", To: "overdue"},
					{From: "overdue", To: "active"},
					{From: "active", To: "cancelled"},
					{From: "paused", To: "cancelled"},
					{From: "overdue", To: "cancelled"},
				},
			},
		},
		Functions: []string{
			"activateSubscription",
			"pauseSubscription",
			"resumeSubscription",
			"cancelSubscription",
		},
	}
}
