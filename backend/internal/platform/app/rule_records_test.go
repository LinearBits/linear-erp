//go:build !erp_custom

package app

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// A decision is found in the history of its record by the name of the record's
// type, so what the rules and the approvals name has to be a type the ERP has.
func TestRulesNameRecordsTheERPHas(t *testing.T) {
	registry := entityregistry.NewRegistry()
	entitywire.ManifestEntitiesInto(pluginkit.All(), registry)
	named := map[string]string{}
	for _, entry := range catalog.LogicCatalog() {
		for _, record := range entry.Records {
			if record.Kind == "" {
				named[record.Entity] = "the rule " + entry.Key
			}
		}
	}
	decided := erp.ApprovalDecisionRecordTypes()
	for _, recordType := range approvalchain.RecordTypes {
		entity := approvalchain.EntityOf(recordType)
		if entity == "" || entity != decided[recordType] {
			t.Errorf("the approval of %s is about %q, and a workflow decides it on %q", recordType, entity, decided[recordType])
		}
		named[entity] = "the approval of " + recordType
	}
	for name, by := range named {
		if _, ok := registry.Get(name); !ok {
			t.Errorf("%s names the record type %q, which no module declares", by, name)
		}
	}
}
