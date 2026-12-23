package giftcards

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the gift cards that belong to a customer. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "gift_cards", Label: "Gift cards"},
}
