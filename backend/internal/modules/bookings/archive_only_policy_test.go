package bookings_test

import (
	"testing"

	bookingstypes "github.com/LinearBits/linear-erp/internal/modules/bookings/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// These records have no voided status: they are archived, not voided.
func TestRecordsWithoutAVoidedStatusAreArchiveOnly(t *testing.T) {
	flags := map[string]uint32{}
	for _, entity := range entityplugin.BuildPromotedManifest(bookingstypes.PluginSpec()).Entities {
		flags[entity.Name] = entity.PolicyFlags
	}
	for _, name := range []string{"BookingService"} {
		got, declared := flags[name]
		if !declared {
			t.Fatalf("%s is not in the manifest", name)
		}
		if got&pluginkit.FlagVoidable != 0 {
			t.Errorf("%s is voidable, but it has no voided status", name)
		}
		if got&pluginkit.FlagArchivable == 0 {
			t.Errorf("%s is not archivable", name)
		}
	}
}
