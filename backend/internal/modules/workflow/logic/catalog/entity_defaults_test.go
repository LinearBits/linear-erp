package catalog

import (
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
)

// ledgerOnlyEntityTypes are ERP entity types a rule may be linked to although
// the entity nodes refuse them on purpose.
var ledgerOnlyEntityTypes = []string{"JournalEntry"}

// A default link has to name an entity type the ERP has, or the hub shows the
// rule under an entity nobody can open: pos.session.close was linked to
// "PosSession", which is a page of the POS module; its records are
// CashierSession.
func TestDefaultEntityTypesNameERPEntityTypes(t *testing.T) {
	if got := DefaultEntityTypesForKey("pos.session.close"); !slices.Equal(got, []string{"CashierSession"}) {
		t.Fatalf("pos.session.close is linked to %v, want the CashierSession it closes", got)
	}

	known := append([]string(nil), ledgerOnlyEntityTypes...)
	for _, entityType := range erp.EntityTypes() {
		known = append(known, entityType.Type)
	}
	for logicKey, entityTypes := range defaultEntityTypes {
		if EntryByKey(logicKey) == nil {
			t.Errorf("%s has default entity links but is not a catalog key", logicKey)
		}
		for _, entityType := range entityTypes {
			if !slices.Contains(known, entityType) {
				t.Errorf("%s is linked to %q, which is not an ERP entity type", logicKey, entityType)
			}
		}
	}
}

// Every business rule shows on the records it decides: a rule with no default
// link is missing from every record's automations sheet.
func TestEveryCatalogRuleHasDefaultEntityLinks(t *testing.T) {
	for _, entry := range LogicCatalog() {
		if len(DefaultEntityTypesForKey(entry.Key)) == 0 {
			t.Errorf("%s is linked to no entity type", entry.Key)
		}
	}
}
