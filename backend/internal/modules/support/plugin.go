package support

import (
	supporttypes "github.com/LinearBits/linear-erp/internal/modules/support/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(supporttypes.PluginSpec()).WithPersonalData(personalData...).WithCustomerRecords(customerRecords...)
