package memberships

import (
	membershipstypes "github.com/LinearBits/linear-erp/internal/modules/memberships/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(membershipstypes.PluginSpec()).WithPersonalData(personalData...).WithCustomerRecords(customerRecords...)
