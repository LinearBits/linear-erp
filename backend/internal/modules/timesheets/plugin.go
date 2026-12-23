package timesheets

import (
	timesheetstypes "github.com/LinearBits/linear-erp/internal/modules/timesheets/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(timesheetstypes.PluginSpec()).WithPersonalData(personalData...)
