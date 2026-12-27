package workflow

import (
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/stretchr/testify/require"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
)

func TestEntityTagsFromTypes(t *testing.T) {
	tags := EntityTagsFromTypes([]string{"StockTransfer", " Employee ", "StockTransfer"})
	require.Equal(t, []string{"entity:StockTransfer", "entity:Employee"}, tags)
}

func TestEntityTypesFromTags(t *testing.T) {
	types := EntityTypesFromTags([]string{"entity:StockTransfer", "custom:tag", "entity:Employee:123"})
	require.Equal(t, []string{"StockTransfer", "Employee"}, types)
}

func TestMergeLogicEntityTags(t *testing.T) {
	merged := MergeLogicEntityTags(
		[]string{"custom:tag", "entity:OldType"},
		[]string{"StockTransfer", "LeaveRequest"},
	)
	require.Equal(t, []string{"custom:tag", "entity:StockTransfer", "entity:LeaveRequest"}, merged)
}

func TestApplyDefaultEntityTags(t *testing.T) {
	graph := wftypes.WorkflowGraph{Tags: []string{"custom:tag"}}
	ApplyDefaultEntityTags(&graph, "commissions.calculate")
	require.Equal(t, []string{"custom:tag", "entity:Employee", "entity:Sale", "entity:Invoice", "entity:CommissionEntry"}, graph.Tags)

	graph2 := wftypes.WorkflowGraph{Tags: []string{"entity:CustomEntity"}}
	ApplyDefaultEntityTags(&graph2, "commissions.calculate")
	require.Equal(t, []string{"entity:CustomEntity"}, graph2.Tags)
}

func TestDefaultEntityTypesForLogicKey(t *testing.T) {
	require.Nil(t, DefaultEntityTypesForLogicKey("unknown.key"))
}

func TestFilterCatalogByEntityType(t *testing.T) {
	entries := []workflowcatalog.Entry{
		{Key: "a", Tags: []string{"entity:Expense"}},
		{Key: "b", Tags: []string{"entity:Invoice"}},
		{Key: "c", Tags: []string{"custom:tag"}},
	}
	filtered := filterCatalogByEntityType(entries, "Expense")
	require.Len(t, filtered, 1)
	require.Equal(t, "a", filtered[0].Key)
}

func TestEnrichLogicBundleTags(t *testing.T) {
	bundle := &workflowbundle.Bundle{Graph: wftypes.WorkflowGraph{}}
	enrichLogicBundleTags(bundle, "finance.payment_terms")
	require.Equal(t, []string{"entity:Invoice", "entity:Customer"}, bundle.Tags)
}

// The catalog lists a rule with the links its bundle shows. A draft graph with
// tags but no entity link used to be listed without the default links, so the
// editor said "linked to Invoice" while the entity hub of Invoice did not find
// the rule.
func TestCatalogEntryTags_AreTheTagsOfTheBundle(t *testing.T) {
	const logicKey = "finance.payment_terms"
	defaults := []string{"entity:Invoice", "entity:Customer"}

	for _, tc := range []struct {
		name   string
		stored *wftypes.Workflow
		want   []string
	}{
		{name: "no draft graph", stored: nil, want: defaults},
		{name: "draft graph without tags", stored: &wftypes.Workflow{}, want: defaults},
		{name: "tags but no entity link", stored: &wftypes.Workflow{Tags: []string{"finance"}}, want: append([]string{"finance"}, defaults...)},
		{name: "own entity links", stored: &wftypes.Workflow{Tags: []string{"finance", "entity:Supplier"}}, want: []string{"finance", "entity:Supplier"}},
		{name: "unlinked on purpose", stored: &wftypes.Workflow{Tags: []string{workflowcatalog.NoEntityLinksTag}}, want: []string{workflowcatalog.NoEntityLinksTag}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, catalogEntryTags(logicKey, tc.stored))

			bundle := &workflowbundle.Bundle{}
			if tc.stored != nil {
				bundle.Graph = tc.stored.Graph()
			}
			enrichLogicBundleTags(bundle, logicKey)
			require.Equal(t, bundle.Tags, catalogEntryTags(logicKey, tc.stored), "catalog and bundle must agree")
		})
	}

	require.Equal(t, []string{}, catalogEntryTags("unknown.key", nil), "a rule without tags or defaults lists none, not null")
}
