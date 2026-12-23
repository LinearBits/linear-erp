package benefits

import (
	benefitstypes "github.com/LinearBits/linear-erp/internal/modules/benefits/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(benefitstypes.PluginSpec()).WithPersonalData(personalData...)
