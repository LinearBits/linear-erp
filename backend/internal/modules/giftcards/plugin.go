package giftcards

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var pluginManifest = pluginkit.New("giftcards").
	Title("Gift Cards").
	Description("Sell, top up and redeem gift cards, with a ledger of every balance change").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
		pluginkit.Capability(plugincaps.CapPOSSessionOps),
	).
	Uses(
		pluginkit.Capability(plugincaps.CapFinancePost),
	).
	Perm("giftcard", "create", "read", "update", "delete", "list", "charge").
	Perm("giftcard_ledger", "create", "read", "list").
	EntityWithListPolicy("GiftCard", "gift_cards", pluginkit.FlagStandardIsolation|pluginkit.FlagSoftDeletable, []string{"card_number"}, []string{"issued_date"}).
	WithEntityLifecycle(nil, "active", []string{"card_number", "initial_balance"}).
	EntityWithListPolicy("giftcardtransaction", "gift_card_transactions", pluginkit.FlagStandardIsolation, []string{"gift_card_id"}, nil).
	WithEntityReadOnly().
	Routes("/giftcards").
	Provides(pluginkit.Capability(plugincaps.CapGiftCard)).
	PersonalData(personalData...).
	CustomerRecords(customerRecords...).
	Build()

func (m *Module) Manifest() pluginkit.Manifest { return pluginManifest }

var _ pluginkit.Plugin = (*Module)(nil)
