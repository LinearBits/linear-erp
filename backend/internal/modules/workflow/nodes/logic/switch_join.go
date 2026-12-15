package logic

import (
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// SwitchJoinNode joins N mutually exclusive branches ('case_n' or 'default')
// into a single flow, emitting the value from whichever branch was active. It
// errors if more than one or none are provided.
type SwitchJoinNode struct{}

var switchJoinType = nodes.NodeType{
	ID:       "switch-join",
	Name:     "Switch Join",
	Type:     "switch-join",
	Category: nodes.CategoryLogic,
	Description: "Joins N mutually exclusive branches into a single flow. Emits the value from the active branch. " +
		"Errors if more than one or none are provided.",
	Icon: "git-merge",
	Tags: []string{"Logic", "Branch", "Switch"},
	Inputs: []nodes.Parameter{
		{Name: "default", Type: "any", Description: "Value from the unmatched ('default') branch."},
		{Name: "cases", Type: "any", Description: "Number of case branches (managed by the inspector widget).", Hidden: true},
		{Name: "case_1", Type: "any", Description: "Value from branch 'case_1'."},
		{Name: "case_2", Type: "any", Description: "Value from branch 'case_2'."},
	},
	Outputs: []nodes.Parameter{
		{Name: "result", Type: "any", Description: "The value from whichever branch was active."},
	},
}

func (SwitchJoinNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	var active []string
	for key, value := range nc.Inputs {
		if value != nil && (key == "default" || caseKeyRe.MatchString(key)) {
			active = append(active, key)
		}
	}
	switch len(active) {
	case 0:
		return nodes.NodeResult{Error: "SwitchJoin node requires exactly one input, but none was provided. This suggests an error in the workflow design."}, nil
	case 1:
		return nodes.NodeResult{Outputs: map[string]any{"result": nc.Inputs[active[0]]}}, nil
	default:
		sort.Strings(active)
		return nodes.NodeResult{Error: "SwitchJoin node requires exactly one input, but multiple were provided (" + strings.Join(active, ", ") + "). This violates the exclusive join condition."}, nil
	}
}

func init() {
	registerBranchNode[SwitchJoinNode](switchJoinType)
}
