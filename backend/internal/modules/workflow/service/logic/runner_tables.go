package logic

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// BoundTables returns the decision-table loader of one evaluation of src: it
// serves the tables src bound its decision-table nodes to (bindTableRefs) and
// no other. A node asks for the reference that was bound for it. Anything else
// that asks for a table while the graph runs (an agent step calling the
// decision-table tool, for one) names a reference the source did not resolve,
// and serving it would let a published rule evaluate a draft row, a template
// or the table of another rule.
func (s *Service) BoundTables(src *Source) nodes.DecisionTableLoader {
	bound := make(map[string]bool)
	for _, node := range src.Graph.Nodes {
		if node.Type == decisionTableNodeType {
			bound[strings.TrimSpace(node.Metadata["tableId"])] = true
		}
	}
	return boundTableLoader{logic: s, bound: bound}
}

// boundTableLoader is the loader of logic-graph runs (GraphTableJDM) narrowed
// to the references one source bound.
type boundTableLoader struct {
	logic *Service
	bound map[string]bool
}

func (l boundTableLoader) DecisionTableJDM(ctx context.Context, ref string) ([]byte, error) {
	ref = strings.TrimSpace(ref)
	if !l.bound[ref] {
		return nil, apperr.Validation(fmt.Sprintf("decision table %q is not a table this rule evaluates", ref))
	}
	return l.logic.GraphTableJDM(ctx, ref)
}
