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
		// Joining two customers works out again what they owe.
		pluginkit.Capability(plugincaps.CapFinanceReceivables),
		// Customer insights score the base on what each customer bought.
		pluginkit.Capability(plugincaps.CapSalesReporting),
		// A segment also counts what was invoiced without a sale.
		pluginkit.Capability(plugincaps.CapFinanceDocuments),
		// An enquiry that asks for prices becomes a quotation.
		pluginkit.Capability(plugincaps.CapQuotationDrafts),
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
		// The people at a customer who are sent its invoices.
		pluginkit.Capability(plugincaps.CapInvoiceContacts),
		// Promotions for the members of some segments.
		pluginkit.Capability(plugincaps.CapCustomerSegments),
	).
	// archive also merges two cards of one customer, which archives one of them.
	PermSet("customer", "view", "create", "edit", "delete", "archive", "configure").
	PermSet("customergroup").
	PermSet("customerenquiry").
	PermSet("customersegment").
	// publish mails a campaign to everybody it is for; edit only writes it.
	PermSet("customercampaign", "view", "create", "edit", "delete", "publish").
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
	// count and the averages are worked out from its rules; a save cannot set
	// them.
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
	// An enquiry is someone who asked and is not a customer yet. A save moves it
	// between new, contacted and quoted; settleEnquiry closes it and
	// convertEnquiry makes the customer and the quotation.
	EntityWithRestrictedFieldsAndListPolicy("customerenquiry", "customer_enquiries", pluginkit.FlagStandardIsolation|pluginkit.FlagArchivable,
		[]string{"lost_reason", "closed_at", "quotation_id", "quotation_number"},
		[]string{"owner_id", "source", "customer_id", "next_step_on"}, []string{"next_step_on", "expected_value"}).
	WithEntityLifecycle([]string{"new", "contacted", "quoted", "won", "lost"}, "new", []string{"title"}).
	// A campaign is one mail to the members of a segment who agreed to
	// marketing. startCampaign and the job that sends it move it on; a save
	// changes a draft only.
	EntityWithRestrictedFieldsAndListPolicy("customercampaign", "customer_campaigns", pluginkit.FlagStandardIsolation,
		[]string{"waiting_for", "people_count", "sent_count", "opened_count", "clicked_count", "started_at", "started_by_id", "finished_at"},
		[]string{"segment_id"}, []string{"started_at", "people_count"}).
	WithEntityLifecycle([]string{"draft", "sending", "sent", "stopped"}, "draft", []string{"name"}).
	PublicRoutes(append([]string{"/stop-emails", "/campaign-mail"}, customerpage.PublicRoutes...)...).
	Functions("getCustomer", "listInteractions", "logInteraction", "issueGoodwillStoreCredit", "getCustomerInsights", "listCustomerConsents", "recordCustomerConsent",
		"listCustomerContacts", "saveCustomerContact", "removeCustomerContact",
		"findDoubleCustomers", "previewCustomerMerge", "mergeCustomers",
		"findEnquiryCustomers", "convertEnquiry", "settleEnquiry", "listFollowUps", "finishFollowUp",
		"setSegmentRules", "previewSegmentRules", "refreshSegment", "listSegmentMembers", "listSegmentChoices",
		"previewCampaign", "previewCampaignMail", "getCampaignProgress", "listCampaignPeople", "sendCampaignTest", "startCampaign", "stopCampaign",
		"getCustomerPage", "saveCustomerPage", "replaceCustomerPageLink", "sendCustomerPageLink", "listCustomerPageVisits", "endCustomerPageVisits").
	PersonalData(personalData...).
	CustomerRecords(customerRecords...).
	Build()

func (m *CustomersModule) Manifest() pluginkit.Manifest { return customersManifest }

var _ pluginkit.Plugin = (*CustomersModule)(nil)
