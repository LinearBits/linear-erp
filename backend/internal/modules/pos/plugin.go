package pos

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// posManifest is the reference plugin manifest — POS is the first fully-converted
// plugin and serves as the pattern for all other modules.
var posManifest = pluginkit.New("pos").
	Title("Point of Sale").
	Description("Cashier sessions, registers, cash management, and terminal config.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	// Drawer movements other suites deferred while POS was unreachable.
	Subscribes("pos.register_cash_requested").
	DependsOn("sales").
	Provides(
		pluginkit.Capability(plugincaps.CapPOSSessionOps),
		pluginkit.Capability(plugincaps.CapPOSLookup),
		pluginkit.Capability(plugincaps.CapPOSRegisters),
		// A new company's first register (system provisioning).
		pluginkit.Capability(plugincaps.CapPOSProvisioning),
		// The till sale that pays for a guest's online order finishes it.
		pluginkit.Capability(plugincaps.CapOnlineOrders),
	).
	Requires(
		pluginkit.Capability(plugincaps.CapSalesPolicy),
		pluginkit.Capability(plugincaps.CapCatalogLookup),
		pluginkit.Capability(plugincaps.CapSalesPromotions),
		// What a guest's online order costs is what the till would charge.
		pluginkit.Capability(plugincaps.CapOrderQuotes),
		pluginkit.Capability(plugincaps.CapAuthorization),
		pluginkit.Capability(plugincaps.CapSystemLookup),
		pluginkit.Capability(plugincaps.CapUserLookup),
	).
	// Cross-suite capabilities and session workflow triggers activate when their suite is enabled.
	Uses(
		pluginkit.Capability(plugincaps.CapInventoryStock),
		pluginkit.Capability(plugincaps.CapInventoryLookup),
		pluginkit.Capability(plugincaps.CapCustomerLookup),
		pluginkit.Capability(plugincaps.CapHRLookup),
		pluginkit.Capability(plugincaps.CapHRTillStaff),
		pluginkit.Capability(plugincaps.CapPOSPinLocks),
		pluginkit.Capability(plugincaps.CapFinanceLookup),
		pluginkit.Capability(plugincaps.CapFinancePost),
		// Drawer and tender totals read the sale payments finance recorded.
		pluginkit.Capability(plugincaps.CapFinanceDocuments),
		// What a guest paid online for an order is held in the books until a
		// till's sale takes it.
		pluginkit.Capability(plugincaps.CapDepositHolding),
		pluginkit.Capability(plugincaps.CapWorkflow),
	).
	// configure is Settings > POS (setPosFeatureSwitches, module settings).
	Perm("pos", "view", "configure").
	Perm("cashiersession", "view", "create", "edit").
	Perm("cashmovement", "view", "create").
	Perm("register", "view", "create", "edit").
	// A register is created closed. Open and close set its status and drawer
	// balance. A save may change the name, warehouse, and default opening amount.
	// A closed register is retired by archiving it; its history stays.
	EntityWithListPolicy("register", "registers", pluginkit.FlagStandardIsolation|pluginkit.FlagArchivable, []string{"is_active"}, nil).
	// openPosSession opens a session. Close and force-close write the totals
	// and the status. A generic write cannot create, edit, or delete one.
	EntityWithListPolicy("cashiersession", "cashier_sessions", pluginkit.FlagStandardIsolation|pluginkit.FlagDefaultActive, []string{
		"register_id", "opened_at", "closed_at",
	}, []string{"opened_at", "closed_at", "timestamp"}).
	WithEntityReadOnly().
	// Drawer cash, document cash, and the close variance insert a movement.
	// A generic write cannot create, edit, delete, or archive one, so a save
	// cannot change the amount.
	EntityWithListPolicy("cashmovement", "cash_movements", pluginkit.FlagStandardIsolation, []string{
		"session_id",
	}, []string{"timestamp", "transaction_date"}).
	WithEntityReadOnly().
	// Session totals and cash movements are the posted drawer. A ledger line
	// is only listed; a generic write cannot create, edit, delete, or archive it.
	EntityWithListPolicy("cashierledger", "cashier_ledgers", pluginkit.FlagStandardIsolation, []string{
		"cashier_id", "session_id", "transaction_date",
	}, []string{"transaction_date"}).
	WithEntityReadOnly().
	// A cash reason is a catalog label. A save may set active or inactive.
	// A blank create becomes active. It has no status and cannot carry an amount.
	EntityWithListPolicy("cashtransactionreason", "cash_transaction_reasons", pluginkit.FlagStandardIsolation|pluginkit.FlagGlobal, []string{
		"is_active",
	}, []string{"display_order"}).
	// Terminal settings belong to one register. A save may set the layout,
	// payment, and receipt options, and active or inactive. A blank create
	// becomes active. One active config per register. The save cannot change
	// the register's status or drawer balance.
	EntityWithListPolicy("posterminalconfig", "pos_terminal_configs", pluginkit.FlagStandardIsolation, []string{
		"is_active", "employee_id", "register_id",
	}, nil).
	WithEntityLifecycle(nil, "", []string{"register_id"}).
	// Session close writes one completed snapshot. A generic write cannot
	// create, edit, delete, or archive it.
	EntityWithListPolicy("endofdaysnapshot", "end_of_day_snapshots", pluginkit.FlagStandardIsolation, []string{
		"session_id", "snapshot_date",
	}, []string{"snapshot_date"}).
	WithEntityReadOnly().
	EntityWithListPolicy("posmodifiergroup", "pos_modifier_groups", pluginkit.FlagStandardIsolation, []string{
		"is_active",
	}, []string{"display_order", "name"}).
	WithEntityLifecycle(nil, "", []string{"name"}).
	EntityWithListPolicy("posmodifieroption", "pos_modifier_options", pluginkit.FlagStandardIsolation, []string{
		"group_id", "is_active",
	}, []string{"display_order", "name"}).
	WithEntityLifecycle(nil, "", []string{"group_id", "name"}).
	EntityWithListPolicy("poskitchenticket", "pos_kitchen_tickets", pluginkit.FlagStandardIsolation, []string{
		"register_id", "session_id", "table_layout_id", "status", "station", "course",
	}, []string{"fired_at", "created_at"}).
	WithEntityLifecycle([]string{"new", "in_prep", "ready", "served", "cancelled"}, "new", []string{"ticket_number"},
		pluginkit.StatusTransition{From: "new", To: "in_prep"},
		pluginkit.StatusTransition{From: "in_prep", To: "ready"},
		pluginkit.StatusTransition{From: "ready", To: "served"},
		pluginkit.StatusTransition{From: "ready", To: "in_prep"},
		pluginkit.StatusTransition{From: "served", To: "in_prep"},
		pluginkit.StatusTransition{From: "new", To: "cancelled"},
		pluginkit.StatusTransition{From: "in_prep", To: "cancelled"},
	).
	WithEntityReadOnly().
	EntityWithListPolicy("poskitchenticketitem", "pos_kitchen_ticket_items", pluginkit.FlagStandardIsolation, []string{
		"ticket_id", "status", "seat_number", "course",
	}, []string{"created_at"}).
	WithEntityLifecycle([]string{"new", "in_prep", "ready", "served", "cancelled"}, "new", []string{"ticket_id", "product_id", "product_name"}).
	WithEntityReadOnly().
	PermSet("pos", "access").
	Functions(
		"getPosInitData", "getPosTerminalConfig", "savePosTerminalConfig", "getProductVariants",
		"resolvePosRegisterContext", "getPosUsers", "adjustRegisterCash",
		"getSessions", "recordPosProductClick", "openPosSession", "sessionOperations",
		"evaluateOverringPolicy", "evaluateDiscountApproval",
		"evaluatePosReturnPolicy", "evaluatePosCheckoutValidate",
		"evaluatePosSessionOpenPolicy", "evaluatePosSessionClosePolicy",
		"requestPosRemoteApproval", "decidePosRemoteApproval", "claimPosRemoteApproval",
		"getPosFeatureSwitches", "setPosFeatureSwitches",
		"fireKitchenTicket", "updateKitchenTicketStatus", "bumpKitchenTicket",
		"recallKitchenTicket", "getActiveKitchenTickets", "listTableChecks",
		"splitCheckBySeat", "settleKitchenTickets", "printToShopPrinter",
		"getOnlineOrderPage", "saveOnlineOrderPage", "replaceOnlineOrderLink",
		"listOnlineOrders", "acceptOnlineOrder", "declineOnlineOrder", "markOnlineOrderReady", "refundOnlineOrder",
		"listOnlineOrderMessages",
		"getOnlineOrderPushConfig", "subscribeOnlineOrderPush", "unsubscribeOnlineOrderPush",
	).
	Publishes("pos.session.opened", "pos.session.closed", "pos.session.force_closed",
		"pos.session.variance_exceeded", "pos.cash.adjusted").
	PersonalData(personalData...).
	CustomerRecords(customerRecords...).
	Build()

func (m *POSModule) Manifest() pluginkit.Manifest { return posManifest }

var _ pluginkit.Plugin = (*POSModule)(nil)
