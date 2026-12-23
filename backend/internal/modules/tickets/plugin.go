// Package tickets is the helpdesk. Admission and event ticketing lives in package ticketing.
// Do not merge them without a product decision.
package tickets

import (
	ticketstypes "github.com/LinearBits/linear-erp/internal/modules/tickets/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(ticketstypes.PluginSpec()).WithPersonalData(personalData...).WithCustomerRecords(customerRecords...)
