package bookings

import (
	bookingstypes "github.com/LinearBits/linear-erp/internal/modules/bookings/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(bookingstypes.PluginSpec()).WithPersonalData(personalData...).WithCustomerRecords(customerRecords...)
