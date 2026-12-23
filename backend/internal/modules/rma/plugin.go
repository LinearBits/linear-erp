package rma

import (
	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(rmatypes.PluginSpec()).WithPersonalData(personalData...).WithCustomerRecords(customerRecords...)
