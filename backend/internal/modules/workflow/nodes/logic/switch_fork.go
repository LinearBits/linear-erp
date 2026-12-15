package logic

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// caseKeyRe matches dynamic case input/output keys of the form "case_<n>".
var caseKeyRe = regexp.MustCompile(`^case_\d+$`)

// SwitchForkNode routes a value to the first 'case_n' output whose case key
// equals the selector, trying the cases in numeric order. When no case
// matches, or the selector is empty, the value flows to 'default'. Only the
// taken output is emitted, so the untaken branches are skipped.
type SwitchForkNode struct{}

var switchForkType = nodes.NodeType{
	ID:       "switch-fork",
	Name:     "Switch Fork",
	Type:     "switch-fork",
	Category: nodes.CategoryLogic,
	Description: "Routes a value to the 'case_n' output whose case key equals the selector, " +
		"or to 'default' when no case matches or the selector is empty.",
	Icon: "git-branch",
	Tags: []string{"Logic", "Branch", "Switch"},
	Inputs: []nodes.Parameter{
		{Name: "value", Type: "any", Description: "The value to forward to the selected case output.", Required: true},
		{Name: "selector", Type: "string", Description: "Text, number or boolean compared against the case keys. Empty or missing takes 'default'.", Required: true},
		{Name: "cases", Type: "any", Description: "Number of case branches (managed by the inspector widget).", Hidden: true},
		{Name: "ignoreCase", Type: "boolean", Description: "Compare the selector and the case keys without regard to letter case.", Value: false, Hidden: true},
		{Name: "case_1", Type: "string", Description: "Case key compared against the selector."},
		{Name: "case_2", Type: "string", Description: "Case key compared against the selector."},
	},
	Outputs: []nodes.Parameter{
		{Name: "default", Type: "any", Description: "Output when no case matches."},
		{Name: "case_1", Type: "any", Description: "Output when selector equals case_1."},
		{Name: "case_2", Type: "any", Description: "Output when selector equals case_2."},
	},
}

func (SwitchForkNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	// A blank selector is the unmatched path. A missing {{entity.status}}
	// resolves to "" and must take Otherwise instead of failing the run.
	selector := ""
	if raw := nc.Inputs["selector"]; raw != nil {
		var ok bool
		if selector, ok = nodes.ToString(raw); !ok {
			return nodes.NodeResult{Error: "Selector must be text, a number or a boolean."}, nil
		}
	}
	value, hasValue := nc.Inputs["value"]
	if !hasValue || value == nil {
		return nodes.NodeResult{Error: "Value input is required."}, nil
	}
	ignoreCase := false
	if raw := nc.Inputs["ignoreCase"]; raw != nil {
		var ok bool
		if ignoreCase, ok = nodes.ToBool(raw); !ok {
			return nodes.NodeResult{Error: "ignoreCase must be true or false."}, nil
		}
	}
	if selector == "" {
		return nodes.NodeResult{Outputs: map[string]any{"default": value}}, nil
	}

	for _, name := range caseKeys(nc.Inputs) {
		caseKey, ok := nodes.ToString(nc.Inputs[name])
		if !ok {
			continue
		}
		if caseKey == selector || (ignoreCase && strings.EqualFold(caseKey, selector)) {
			return nodes.NodeResult{Outputs: map[string]any{name: value}}, nil
		}
	}
	return nodes.NodeResult{Outputs: map[string]any{"default": value}}, nil
}

// caseKeys returns the case_<n> input names in numeric order.
func caseKeys(inputs map[string]any) []string {
	keys := make([]string, 0, len(inputs))
	for key := range inputs {
		if caseKeyRe.MatchString(key) {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return caseNum(keys[i]) < caseNum(keys[j]) })
	return keys
}

// caseNum extracts the integer suffix of a "case_<n>" key.
func caseNum(key string) int {
	n, _ := strconv.Atoi(key[len("case_"):])
	return n
}

func init() {
	registerBranchNode[SwitchForkNode](switchForkType)
}
