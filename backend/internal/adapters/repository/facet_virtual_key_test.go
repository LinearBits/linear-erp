package repository

import (
	"context"
	"sort"
	"strings"
	"testing"
)

type columnSet map[string]bool

func (c columnSet) tableHasColumn(_ context.Context, _, column string) bool { return c[column] }

// A list grouped by a key kept in metadata offers its groups as facets. Picking
// one used to be dropped (the key is not a column) and returned the whole list.
func TestFacetOnAVirtualGroupKeySelectsThatGroup(t *testing.T) {
	keys := make([]string, 0, len(allowedGroupByFields))
	for field := range allowedGroupByFields {
		keys = append(keys, field)
	}
	if len(keys) == 0 {
		t.Skip("no virtual group keys are allowlisted")
	}
	sort.Strings(keys)
	virtual := keys[0]
	// The table keeps the key in metadata, not in a column of its own.
	table := columnSet{"metadata": true}
	args, parts, err := appendFacetsSQL(context.Background(), table, "customers", map[string]any{virtual: []any{"Gold", emptyGroupBucket}}, 1, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 1 || len(args) != 2 {
		t.Fatalf("the facet was dropped: parts=%v args=%v", parts, args)
	}
	if !strings.Contains(parts[0], "metadata->>'"+virtual+"'") || !strings.Contains(parts[0], " IN ($1, $2)") {
		t.Fatalf("facet SQL = %s", parts[0])
	}
	// A name that is neither a column nor an allowlisted key is still left out.
	_, parts, err = appendFacetsSQL(context.Background(), table, "customers", map[string]any{"computed_by_the_page": []any{"x"}}, 1, nil, nil)
	if err != nil || len(parts) != 0 {
		t.Fatalf("unknown facet: parts=%v err=%v", parts, err)
	}
}
