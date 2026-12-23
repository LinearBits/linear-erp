// Package ticketing is admission and event ticketing.
// The helpdesk product lives in package tickets. Do not merge them without a product decision.
package ticketing

import (
	ticketingtypes "github.com/LinearBits/linear-erp/internal/modules/ticketing/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(ticketingtypes.PluginSpec()).WithPersonalData(personalData...).WithCustomerRecords(customerRecords...)
