package reservations

import (
	reservationstypes "github.com/LinearBits/linear-erp/internal/modules/reservations/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(reservationstypes.PluginSpec()).WithPersonalData(personalData...).WithCustomerRecords(customerRecords...)
