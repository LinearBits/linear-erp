package catalog

import (
	"testing"

	"github.com/stretchr/testify/require"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// A rule with catalog defaults used to get them back on every read after the
// last link was removed, so "unlink all" could not be saved.
func TestUnlinkingEveryEntityTypeIsRemembered(t *testing.T) {
	const logicKey = "approval.route"
	require.NotEmpty(t, DefaultEntityTypesForKey(logicKey), "the test needs a rule with default links")

	tests := []struct {
		name     string
		stored   []string
		unlinked []string
	}{
		{
			name:     "default links removed",
			stored:   []string{"entity:PurchaseOrder", "entity:Expense"},
			unlinked: []string{NoEntityLinksTag},
		},
		{
			name:     "other tags are kept",
			stored:   []string{"custom:tag", "entity:Invoice:42"},
			unlinked: []string{"custom:tag", NoEntityLinksTag},
		},
		{
			name:     "unlinking twice keeps one marker",
			stored:   []string{NoEntityLinksTag},
			unlinked: []string{NoEntityLinksTag},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			graph := wftypes.WorkflowGraph{Tags: MergeEntityTags(tc.stored, nil)}
			require.Equal(t, tc.unlinked, graph.Tags)

			ApplyDefaultEntityTags(&graph, logicKey)
			require.Equal(t, tc.unlinked, graph.Tags, "defaults must not come back")
			require.Empty(t, EntityTypesFromTags(ResolveBundleTags(graph, logicKey)))

			entries := []Entry{{Key: logicKey, Tags: graph.Tags}}
			for _, entityType := range DefaultEntityTypesForKey(logicKey) {
				require.Empty(t, FilterByEntityType(entries, entityType))
			}
		})
	}
}

func TestLinkingAgainClearsTheUnlinkedMarker(t *testing.T) {
	tags := MergeEntityTags([]string{"custom:tag", NoEntityLinksTag}, []string{"Customer"})
	require.Equal(t, []string{"custom:tag", "entity:Customer"}, tags)
}

func TestDefaultsStillApplyToARuleThatWasNeverLinked(t *testing.T) {
	graph := wftypes.WorkflowGraph{Tags: []string{"custom:tag"}}
	ApplyDefaultEntityTags(&graph, "finance.payment_terms")
	require.Equal(t, []string{"custom:tag", "entity:Invoice", "entity:Customer"}, graph.Tags)
}

func TestMergeEntityTagsReplacesTheLinksAndKeepsOtherTags(t *testing.T) {
	merged := MergeEntityTags(
		[]string{"custom:tag", "entity:OldType"},
		[]string{"StockTransfer", " LeaveRequest ", "StockTransfer"},
	)
	require.Equal(t, []string{"custom:tag", "entity:StockTransfer", "entity:LeaveRequest"}, merged)
}
