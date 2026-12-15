package events

import (
	eventstypes "github.com/LinearBits/linear-erp/internal/modules/events/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(eventstypes.PluginSpec())
