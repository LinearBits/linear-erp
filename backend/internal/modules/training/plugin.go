package training

import (
	trainingtypes "github.com/LinearBits/linear-erp/internal/modules/training/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(trainingtypes.PluginSpec()).WithPersonalData(personalData...)
