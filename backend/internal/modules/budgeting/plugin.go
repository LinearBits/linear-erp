package budgeting

import (
	budgetingtypes "github.com/LinearBits/linear-erp/internal/modules/budgeting/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(budgetingtypes.PluginSpec())
