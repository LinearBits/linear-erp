package types_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/tickets/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// tickets_status_check allows open, pending, resolved and closed.
// A generic void stores the status 'voided', so a voidable ticket could
// be neither voided (the check refuses it) nor deleted (a voidable record is
// voided instead).
func TestTicketsAreArchivedNotVoided(t *testing.T) {
	flags := map[string]uint32{}
	for _, entity := range entityplugin.BuildPromotedManifest(types.PluginSpec()).Entities {
		flags[entity.Name] = entity.PolicyFlags
	}
	for _, name := range []string{types.EntityTicket} {
		got, declared := flags[name]
		if !declared {
			t.Fatalf("%s is not in the manifest", name)
		}
		if got&pluginkit.FlagVoidable != 0 {
			t.Errorf("%s is voidable, but its status check refuses 'voided'", name)
		}
		if got&pluginkit.FlagArchivable == 0 {
			t.Errorf("%s is not archivable: nothing could remove one", name)
		}
	}
}
