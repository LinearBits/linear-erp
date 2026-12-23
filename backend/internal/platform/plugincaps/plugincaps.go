// Package plugincaps defines the neutral capability ports through which plugins
// collaborate without importing one another's packages.
//
// A capability is a named interface (e.g. "inventory.stock") plus the DTOs it
// speaks. A providing plugin registers a concrete adapter for the capability;
// a consuming plugin depends only on the port interface declared here. This is
// what lets the POS plugin trigger stock updates, evaluate sales policies and
// write sales without ever importing the inventory or sales packages — the hard
// cross-module couplings are replaced by these contracts.
//
// This package imports nothing from the feature modules (only the standard
// library), so it can never participate in an import cycle.
package plugincaps

import "errors"

// Capability names. These string constants are the single source of truth shared
// by plugin manifests (Provides/Requires) and the runtime service registry keys.
const (
	CapInventoryStock         = "inventory.stock"
	CapInventoryLookup        = "inventory.lookup"
	CapSalesPolicy            = "sales.policy"
	CapSalesLoyalty           = "sales.loyalty"
	CapSalesPricing           = "sales.pricing"
	CapSalesPromotions        = "sales.promotions"
	CapPromotionsLookup       = "promotions.lookup"
	CapSalesLookup            = "sales.lookup"
	CapSalesCheckout          = "sales.checkout"
	CapFinancePost            = "finance.post"
	CapFinanceLookup          = "finance.lookup"
	CapFinanceReceivables     = "finance.receivables"
	CapCurrencyExchange       = "finance.exchange"
	CapTaxCalculation         = "finance.tax"
	CapCatalogLookup          = "catalog.lookup"
	CapCatalogProductSnapshot = "catalog.product_snapshot"
	CapCustomerLookup         = "customers.lookup"
	CapCustomerCredit         = "customers.credit"
	CapGiftCard               = "giftcards.charge"
	CapLoyaltyPoints          = "loyalty.points"
	CapReportsGeneration      = "reports.generation"
	CapWorkflow               = "workflow.execute"
	CapPOSSessionOps          = "pos.session_ops"
	CapAuthorization          = "auth.authorization"

	// Newly added domain capability lookups
	CapUserLookup   = "users.lookup"
	CapPOSLookup    = "pos.lookup"
	CapSystemLookup = "system.lookup"
	CapHRLookup     = "hr.lookup"
	CapHRCalendar   = "hr.calendar"
	CapHRAttendance = "hr.attendance"
	CapHRLeaving    = "hr.leaving"

	CapCommissionPayroll = "commissions.payroll"

	// Procurement & logistics capabilities
	CapPurchasingLookup = "purchasing.lookup"
	CapVendorLookup     = "vendors.lookup"
	CapUserWrite        = "users.write"
	CapWebhooksDelivery = "webhooks.delivery"
	CapAI               = "ai.generate"
)

// ErrCapabilityUnavailable marks a capability call that could not run because
// the providing plugin is not available to the tenant (disabled for it, or
// not running in this process). Consumers of an optional capability (a
// manifest Uses entry) check it with errors.Is to skip the dependent step.
var ErrCapabilityUnavailable = errors.New("plugin capability unavailable")
