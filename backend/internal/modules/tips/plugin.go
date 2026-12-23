package tips

import (
	tipstypes "github.com/LinearBits/linear-erp/internal/modules/tips/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var pluginManifest = tipsManifest()

func tipsManifest() pluginkit.Manifest {
	m := entityplugin.BuildPromotedManifest(tipstypes.PluginSpec()).WithPersonalData(personalData...)
	// A payout whose journal waited for finance learns it from finance.
	m.Events.Subscribes = append(m.Events.Subscribes, string(journalpost.EventRequestPosted))
	return m
}
