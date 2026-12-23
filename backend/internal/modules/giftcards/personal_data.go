package giftcards

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what a gift card keeps about the customer it belongs to.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "gift_cards", Of: pluginkit.PersonCustomer, Label: "Gift cards",
		Names: []string{"customer_name"},
		Clear: []string{"notes"},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.deleted_at IS NULL AND t.status = 'ACTIVE' AND t.balance > 0", Reason: "Gift cards with money on them: %d. Use or cancel them first."},
		},
	},
}
