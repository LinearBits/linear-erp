package lifecycle

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	workflowtypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// DescribeSteps fills in what the steps of a rule do and how they differ from
// the ERP's own. A rule without steps around its table stays as it is.
func DescribeSteps(b *workflowbundle.Bundle) {
	standard, ok := workflowbundle.PlatformDefaultGraph(b.Key)
	if !ok || ruleSteps[b.Key] == nil {
		return
	}
	b.Steps = stepsOf(b.Key, b.Graph, b.Tables)
	same := sameSteps(b.Graph, *standard)
	b.StandardSteps = &same
	b.MissingSteps = missingFrom(b.Graph, stepsOf(b.Key, *standard, nil))
}

// stepsOf lists the steps of a graph in the order they run; in the order they
// are stored when they run in a circle, which publishing refuses.
func stepsOf(logicKey string, graph workflowtypes.WorkflowGraph, tables []decisiontable.DecisionTable) []workflowbundle.Step {
	nodes, _ := workflowtypes.ExecutableGraph(graph.Nodes, graph.Edges)
	if order, err := workflowtypes.TopoSort(graph.Nodes, graph.Edges); err == nil {
		slices.SortStableFunc(nodes, func(a, b workflowtypes.Node) int {
			return slices.Index(order, a.ID) - slices.Index(order, b.ID)
		})
	}
	steps := make([]workflowbundle.Step, 0, len(nodes))
	seen := map[string]bool{}
	for _, node := range nodes {
		words, standard := wordsFor(logicKey, node.Type, node.Name)
		step := workflowbundle.Step{
			ID: node.ID, Type: node.Type, Title: words.title, What: words.what, Without: words.without,
			// A second one of a kind is the company's own.
			Optional: !standard || words.needed == "" || seen[node.Type],
		}
		seen[node.Type] = true
		if node.Type == stepTable {
			step.Table = tableOf(node, tables)
		}
		steps = append(steps, step)
	}
	return steps
}

// tableOf is the table a step asks: the one it names, else the rule's own.
func tableOf(node workflowtypes.Node, tables []decisiontable.DecisionTable) string {
	named := strings.TrimSpace(node.Metadata["tableId"])
	for _, table := range tables {
		if table.ID == named {
			return named
		}
	}
	if decisiontable.IsSyntheticTableID(named) && len(tables) > 0 {
		return tables[0].ID
	}
	return ""
}

func missingFrom(graph workflowtypes.WorkflowGraph, standard []workflowbundle.Step) []workflowbundle.Step {
	var missing []workflowbundle.Step
	for _, step := range standard {
		if !hasStep(graph, step.Type) {
			missing = append(missing, step)
		}
	}
	return missing
}

func hasStep(graph workflowtypes.WorkflowGraph, stepType string) bool {
	return slices.ContainsFunc(graph.Nodes, func(node workflowtypes.Node) bool { return node.Type == stepType })
}

// sameSteps reports that two graphs do the same: steps of the same types with
// the same settings, handing on the same things to one another. Ids, names,
// places on a canvas and the table a step asks may differ.
func sameSteps(a, b workflowtypes.WorkflowGraph) bool {
	return slices.Equal(outlineOf(a), outlineOf(b))
}

func outlineOf(graph workflowtypes.WorkflowGraph) []string {
	nodes, edges := workflowtypes.ExecutableGraph(graph.Nodes, graph.Edges)
	types := make(map[string]string, len(nodes))
	lines := make([]string, 0, len(nodes)+len(edges))
	for _, node := range nodes {
		types[node.ID] = node.Type
		lines = append(lines, node.Type+" "+settingsOf(node))
	}
	for _, edge := range edges {
		lines = append(lines, types[edge.Source]+"."+edge.SourceOutput+" to "+types[edge.Target]+"."+edge.TargetInput)
	}
	slices.Sort(lines)
	return lines
}

// tableSettings say which table a step asks and of which rule it is, which a
// company's copy of the steps has its own of.
var tableSettings = []string{"tableId", "tableKey", "logicKey"}

func settingsOf(node workflowtypes.Node) string {
	settings := map[string]any{}
	for name, value := range node.Metadata {
		if value != "" {
			settings[name] = value
		}
	}
	for _, input := range node.Inputs {
		if input.Value != nil && input.Value != "" {
			settings[input.Name] = input.Value
		}
	}
	maps.DeleteFunc(settings, func(name string, _ any) bool { return slices.Contains(tableSettings, name) })
	raw, _ := json.Marshal(settings)
	return string(raw)
}

// CompleteSteps returns graph as it is saved over the steps the rule has now:
// where it leaves out a step it still has ways to and from, those are joined.
// It is refused when it takes out a step the rule needs, or when one hangs
// loose. The graph of a rule without steps around its table is returned as it is.
func CompleteSteps(logicKey string, graph, now workflowtypes.WorkflowGraph) (workflowtypes.WorkflowGraph, error) {
	if ruleSteps[logicKey] == nil {
		return graph, nil
	}
	for _, step := range neededMissing(logicKey, graph) {
		// A rule that already runs without it, as some of the ERP's own
		// templates do, can go on being edited.
		if len(now.Nodes) == 0 || hasStep(now, step.stepType) {
			return graph, apperr.Validation(fmt.Sprintf("The step “%s” cannot be left out: %s", step.title, step.needed))
		}
	}
	graph.Edges = joinWays(graph.Nodes, graph.Edges)
	if loose := looseStep(logicKey, graph); loose != "" {
		return graph, apperr.Validation(loose)
	}
	return graph, nil
}

// StepProblem says which step the rule needs is missing from its graph, or
// hangs loose in it; "" when there is none.
func StepProblem(logicKey string, graph workflowtypes.WorkflowGraph) string {
	if missing := neededMissing(logicKey, graph); len(missing) > 0 {
		return fmt.Sprintf("The step “%s” is missing: %s", missing[0].title, missing[0].needed)
	}
	return looseStep(logicKey, graph)
}

type missingStep struct {
	stepType string
	stepWords
}

// neededMissing are the standard steps a rule needs and graph does not have.
func neededMissing(logicKey string, graph workflowtypes.WorkflowGraph) []missingStep {
	standard, ok := workflowbundle.PlatformDefaultGraph(logicKey)
	if !ok {
		return nil
	}
	var missing []missingStep
	for _, step := range standard.Nodes {
		if about := ruleSteps[logicKey][step.Type]; about.needed != "" && !hasStep(graph, step.Type) {
			missing = append(missing, missingStep{step.Type, about})
		}
	}
	return missing
}

func looseStep(logicKey string, graph workflowtypes.WorkflowGraph) string {
	_, edges := workflowtypes.ExecutableGraph(graph.Nodes, graph.Edges)
	for _, node := range graph.Nodes {
		about, isStandard := ruleSteps[logicKey][node.Type]
		if !isStandard {
			continue
		}
		led := node.Type == stepInput || slices.ContainsFunc(edges, func(e workflowtypes.Edge) bool { return e.Target == node.ID })
		leads := node.Type == stepOutput || slices.ContainsFunc(edges, func(e workflowtypes.Edge) bool { return e.Source == node.ID })
		if !led || !leads {
			return fmt.Sprintf("The step “%s” is not joined to the steps before and after it. Join it, or go back to the standard steps", about.title)
		}
	}
	return ""
}

// joinWays closes the gap a step left behind: what came to it goes on to where
// it led.
func joinWays(nodes []workflowtypes.Node, edges []workflowtypes.Edge) []workflowtypes.Edge {
	known := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		known[node.ID] = true
	}
	for {
		gone := ""
		for _, edge := range edges {
			if !known[edge.Source] {
				gone = edge.Source
			} else if !known[edge.Target] {
				gone = edge.Target
			}
		}
		if gone == "" {
			return edges
		}
		var into, from, kept []workflowtypes.Edge
		for _, edge := range edges {
			switch {
			case edge.Source == gone && edge.Target == gone:
			case edge.Target == gone:
				into = append(into, edge)
			case edge.Source == gone:
				from = append(from, edge)
			default:
				kept = append(kept, edge)
			}
		}
		for _, before := range into {
			for _, after := range from {
				kept = append(kept, workflowtypes.Edge{
					Source: before.Source, SourceOutput: before.SourceOutput,
					Target: after.Target, TargetInput: after.TargetInput,
				})
			}
		}
		edges = kept
	}
}

// StandardSteps are the ERP's own steps of a rule around the table tableID,
// without the optional ones named by leaveOut.
func StandardSteps(logicKey, tableID string, leaveOut []string) (workflowtypes.WorkflowGraph, error) {
	words := ruleSteps[logicKey]
	graph, ok := workflowbundle.PlatformDefaultGraph(logicKey)
	if !ok || words == nil {
		return workflowtypes.WorkflowGraph{}, apperr.Validation("This rule has no steps around its table")
	}
	for _, stepType := range leaveOut {
		if !hasStep(*graph, stepType) {
			return workflowtypes.WorkflowGraph{}, apperr.Validation(fmt.Sprintf("This rule has no standard step %q to leave out", stepType))
		}
	}
	graph.Nodes = slices.DeleteFunc(graph.Nodes, func(node workflowtypes.Node) bool { return slices.Contains(leaveOut, node.Type) })
	for i, node := range graph.Nodes {
		if node.Type == stepTable {
			metadata := maps.Clone(node.Metadata)
			metadata["tableId"] = tableID
			graph.Nodes[i].Metadata = metadata
		}
	}
	return CompleteSteps(logicKey, *graph, workflowtypes.WorkflowGraph{})
}

// TableAsked is the stored table the first table step of a graph asks, "" when
// it names none.
func TableAsked(graph workflowtypes.WorkflowGraph) string {
	for _, node := range graph.Nodes {
		if named := strings.TrimSpace(node.Metadata["tableId"]); node.Type == stepTable && !decisiontable.IsSyntheticTableID(named) {
			return named
		}
	}
	return ""
}
