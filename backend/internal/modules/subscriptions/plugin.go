package subscriptions

import (
	subscriptionstypes "github.com/LinearBits/linear-erp/internal/modules/subscriptions/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(subscriptionstypes.PluginSpec()).WithPersonalData(personalData...).WithCustomerRecords(customerRecords...)
