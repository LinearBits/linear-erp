package workflow

import (
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func catalogEntry(t *testing.T, entries []workflowcatalog.Entry, logicKey string) workflowcatalog.Entry {
	t.Helper()
	for _, entry := range entries {
		if entry.Key == logicKey {
			return entry
		}
	}
	t.Fatalf("logic key %q is not in the catalog", logicKey)
	return workflowcatalog.Entry{}
}

// A company that published a rule and then deleted its draft rows has nothing
// in workflows or decision_tables, but production still runs its revision.
// The catalog must list the rule as the company's, not as an untouched
// platform rule.
func TestListLogicCatalog_ListsARuleWhoseOnlyTraceIsItsLiveRevision(t *testing.T) {
	const published, untouched = "sales.credit_check", "pos.return.policy"
	s := newUnitServiceWithRevisions(publishedLogicRevision(t, "rev-1", published, workflowbundle.RevisionContent{
		Tables: []workflowbundle.RevisionTable{{ID: "t1", Name: "Credit", Content: constantTableJDM(1, "live")}},
	}))

	entries, err := s.ListLogicCatalog(unitCompanyCtx())
	if err != nil {
		t.Fatal(err)
	}

	live := catalogEntry(t, entries, published)
	if live.Source != wftypes.LogicSourceCompany || !live.Published || live.Status != "draft" || !live.HasUnpublishedChanges {
		t.Fatalf("a live company revision must be listed as a company rule with unpublished changes, got source=%q published=%v status=%q changes=%v",
			live.Source, live.Published, live.Status, live.HasUnpublishedChanges)
	}
	other := catalogEntry(t, entries, untouched)
	if other.Source == wftypes.LogicSourceCompany || other.HasUnpublishedChanges {
		t.Fatalf("a rule the company never touched stays inherited, got source=%q changes=%v", other.Source, other.HasUnpublishedChanges)
	}
}

func TestListLogicCatalog_WithoutACompanyNothingIsOverridden(t *testing.T) {
	s := newUnitServiceWithRevisions(publishedLogicRevision(t, "rev-1", "sales.credit_check", workflowbundle.RevisionContent{}))

	entries, err := s.ListLogicCatalog(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Source == wftypes.LogicSourceCompany {
			t.Fatalf("%s is listed as a company rule without a company in scope", entry.Key)
		}
	}
}
