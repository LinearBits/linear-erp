package b2b

import (
	b2btypes "github.com/LinearBits/linear-erp/internal/modules/b2b/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(b2btypes.PluginSpec()).WithPersonalData(personalData...).WithCustomerRecords(customerRecords...)
