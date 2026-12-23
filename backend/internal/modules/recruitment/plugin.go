package recruitment

import (
	recruitmenttypes "github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(recruitmenttypes.PluginSpec()).WithPersonalData(personalData...)
