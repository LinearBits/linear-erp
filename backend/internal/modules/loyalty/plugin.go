package loyalty

import (
	loyaltysvc "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var pluginManifest = pluginkit.New("loyalty").
	Title("Loyalty Rewards").
	Description("Loyalty programs: customers earn points on purchases and redeem them at the till").
	MountAtRoot().
	EnabledByDefault().
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	// The points copy on the customer row, kept with the account.
	Uses(
		pluginkit.Capability(plugincaps.CapCustomerLoyaltyMirror),
		// Points can move a member up a tier when the Member Management app is on.
		pluginkit.Capability(plugincaps.CapMembershipTiers),
		// Read deposits applied to a layaway or sales-order invoice when awarding points.
		pluginkit.Capability(plugincaps.CapOrderDeposits),
	).
	CatalogStatus("production").
	Perm("loyalty_account", "create", "read", "update", "delete", "list", "redeem").
	Perm("loyalty_ledger", "create", "read", "update", "delete", "list").
	Perm("loyaltyreward", "edit").
	EntityWithListPolicy("loyaltyaccount", "loyalty_accounts", pluginkit.FlagStandardIsolation, nil, []string{"total_points"}).
	WithEntityLifecycle(nil, "", []string{"customer_id"}).
	Perm("loyaltyaccount", "view").
	EntityWithPolicy("loyaltyledger", "loyalty_ledgers", pluginkit.FlagStandardIsolation).
	WithEntityReadOnly().
	Perm("loyaltyledger", "edit").
	EntityWithRestrictedFields("loyaltyreward", "loyalty_rewards", pluginkit.FlagStandardIsolation, []string{"redeemed_at"}).
	WithEntityLifecycle([]string{"available", "redeemed", "expired", "cancelled"}, "available", []string{"name"}).
	// The program sets the earn rate (points_per_unit) and the redemption value.
	// A program is a catalog row. A save may set draft, active, or inactive.
	// A blank create becomes active. Earn and redeem use only an active program.
	EntityWithListPolicy("loyaltyprogram", "loyalty_programs", pluginkit.FlagStandardIsolation, []string{"is_active"}, nil).
	WithEntityLifecycle([]string{"draft", "active", "inactive"}, "active", []string{"name"}).
	Functions("redeemReward", "getLoyaltyPointsOutstanding").
	Routes("/loyalty").
	Subscribes("sale.created", "sale.voided", "return.completed", "customer.created").
	Extends(customerEntity, extensions.Before, extensions.After).
	Provides(pluginkit.Capability(plugincaps.CapLoyaltyPoints), pluginkit.Capability(plugincaps.CapSalesLoyalty), pluginkit.Capability(plugincaps.CapCustomerPoints)).
	PersonalData(personalData...).
	CustomerRecords(customerRecords...).
	MadeAlong(
		pluginkit.MadeAlong{Table: "loyalty_accounts", Where: "total_redeemed = 0"},
		pluginkit.MadeAlong{Table: "loyalty_ledgers", Where: "reference_type = '" + loyaltysvc.WelcomeReference + "'"},
	).
	Build()

func (m *Module) Manifest() pluginkit.Manifest { return pluginManifest }

var (
	_ pluginkit.Plugin         = (*Module)(nil)
	_ pluginkit.RecordExtender = (*Module)(nil)
)
