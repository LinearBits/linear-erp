package logic

import (
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// StepChanges lists what a step of a rule's graph changed in what it was
// handed, short and without secrets. The first step only takes the facts in
// and the last one only hands the answer out.
func StepChanges(stepType string, given, made map[string]any) []plogic.FieldChange {
	if stepType == "logic-input" || stepType == "logic-output" {
		return nil
	}
	return withoutSecrets(plogic.Changes(nodes.ContextFromInputs(nodes.NodeContext{Inputs: given}), handedOn(made)))
}

// handedOn is what a step made for the next one: its answer, else what it was
// given with its own results in it.
func handedOn(made map[string]any) map[string]any {
	for _, name := range []string{"result", "context", "output"} {
		if record, ok := made[name].(map[string]any); ok {
			return record
		}
	}
	return made
}

func withoutSecrets(changes []plogic.FieldChange) []plogic.FieldChange {
	for i := range changes {
		change := &changes[i]
		if slices.ContainsFunc(strings.Split(change.Field, "."), redact.IsSecretKey) {
			change.Before, change.After = nil, redact.Placeholder
			continue
		}
		change.Before, change.After = redact.Value(change.Before), redact.Value(change.After)
	}
	return changes
}

// handedTo is what the steps before a step of a run hand it.
func handedTo(nodeID string, edges []wftypes.Edge, outputs map[string]map[string]any) map[string]any {
	given := map[string]any{}
	for _, edge := range edges {
		if value, ok := outputs[edge.Source][edge.SourceOutput]; ok && edge.Target == nodeID {
			given[edge.TargetInput] = value
		}
	}
	return given
}
