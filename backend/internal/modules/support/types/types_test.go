package types_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/support/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// support_cases_status_check allows open, pending, resolved and closed, and
// support_articles_status_check draft, published and archived.
// A generic void stores the status 'voided', so a voidable case or article could
// be neither voided (the check refuses it) nor deleted (a voidable record is
// voided instead).
func TestSupportRecordsAreArchivedNotVoided(t *testing.T) {
	flags := map[string]uint32{}
	for _, entity := range entityplugin.BuildPromotedManifest(types.PluginSpec()).Entities {
		flags[entity.Name] = entity.PolicyFlags
	}
	for _, name := range []string{types.EntitySupportCase, types.EntitySupportArticle} {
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
