package customers

import (
	"github.com/LinearBits/linear-erp/internal/modules/customers/customerpage"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var customersManifest = pluginkit.New("customers").
	Title("Customers").
	Description("Customer profiles, groups, segments and contact management.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	Uses(
		pluginkit.Capability(plugincaps.CapFinancePost),
		// Customer insights score the base on what each customer bought.
		pluginkit.Capability(plugincaps.CapSalesReporting),
		// An interaction is signed with the signed-in user's name.
		pluginkit.Capability(plugincaps.CapUserLookup),
		// What a customer sees of themselves on the customer page.
		pluginkit.Capability(plugincaps.CapCustomerPapers),
		pluginkit.Capability(plugincaps.CapCustomerPoints),
		pluginkit.Capability(plugincaps.CapCustomerTickets),
	).
	Provides(
		pluginkit.Capability(plugincaps.CapCustomerLookup),
		pluginkit.Capability(plugincaps.CapCustomerCredit),
		// The store signup's email check and loyalty's points copy.
		pluginkit.Capability(plugincaps.CapCustomerSignup),
		pluginkit.Capability(plugincaps.CapCustomerLoyaltyMirror),
		// Calls and promises about late payment, logged from Collections.
		pluginkit.Capability(plugincaps.CapCollectionContacts),
	).
	PermSet("customer", "view", "create", "edit", "delete", "configure").
	PermSet("customergroup").
	EntityWithListPolicy("customer", "customers", pluginkit.FlagStandardIsolation|pluginkit.FlagArchivable|pluginkit.FlagDefaultActive, []string{
		"email", "phone", "barcode", "is_active",
		// Settings → Tax counts the tax-exempt customers.
		"tax_exempt",
	}, []string{"full_name", "account_balance"}).
	// Status is a catalog field. A save may set any of these; archive uses the
	// archived flag, not a status.
	WithEntityLifecycle([]string{"active", "inactive", "vip", "blocked"}, "active", []string{"full_name"}).
	// A group is active through is_active. status stays active or inactive
	// with that flag. The list filters on is_active.
	EntityWithListPolicy("customergroup", "customer_groups", pluginkit.FlagStandardIsolation, []string{"is_active"}, nil).
	WithEntityLifecycle([]string{"active", "inactive"}, "active", []string{"name"}).
	// A segment is active or inactive. It has no is_active flag. The customer
	// count and the averages are display metrics; a save cannot set them.
	EntityWithListPolicy("customersegment", "customer_segments", pluginkit.FlagStandardIsolation, []string{"status"}, []string{"customer_count"}).
	WithEntityLifecycle([]string{"active", "inactive"}, "active", []string{"name", "code"}).
	// Customer transactions are the account activity log. Store credit and
	// the sales ledger insert them through the repository. The entity is
	// read-only, so a generic or workflow write cannot create or edit one.
	EntityWithListPolicy("customertransaction", "customer_transactions", pluginkit.FlagStandardIsolation, []string{"customer_id"}, []string{"transaction_date"}).
	WithEntityReadOnly().
	// An interaction is a log line. logInteraction records it. A generic
	// write cannot create, edit, or delete one. The list filters by the
	// subject of the log.
	EntityWithListPolicy("customerinteraction", "customer_interactions", pluginkit.FlagStandardIsolation, []string{
		"entity_type", "entity_id",
	}, nil).
	Functions("getCustomer", "listInteractions", "logInteraction", "issueGoodwillStoreCredit", "getCustomerInsights", "listCustomerConsents", "recordCustomerConsent",
		"getCustomerPage", "saveCustomerPage", "replaceCustomerPageLink", "sendCustomerPageLink", "listCustomerPageVisits", "endCustomerPageVisits").
	PublicRoutes(customerpage.PublicRoutes...).
	PersonalData(personalData...).
	Build()

func (m *CustomersModule) Manifest() pluginkit.Manifest { return customersManifest }

var _ pluginkit.Plugin = (*CustomersModule)(nil)
