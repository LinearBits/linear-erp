package forecasting

// Symmetry tier: promoted-entity — CRUD via entityplugin with domain validation hooks in service/validation.go.

import (
	forecastingtypes "github.com/LinearBits/linear-erp/internal/modules/forecasting/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(forecastingtypes.PluginSpec())
