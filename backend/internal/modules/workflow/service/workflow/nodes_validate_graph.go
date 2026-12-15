package workflowsvc

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func (v *graphValidator) checkEdges() {
	for _, edge := range v.edges {
		if !v.exists[edge.Source] {
			v.report(wftypes.GraphIssue{
				EdgeID: wftypes.EdgeKey(edge), Code: wftypes.IssueEdgeSourceMissing, Severity: wftypes.IssueSeverityError,
				Message: "edge source " + edge.Source + " does not exist",
				Params:  map[string]any{"nodeId": edge.Source},
			})
		}
		if !v.exists[edge.Target] {
			v.report(wftypes.GraphIssue{
				EdgeID: wftypes.EdgeKey(edge), Code: wftypes.IssueEdgeTargetMissing, Severity: wftypes.IssueSeverityError,
				Message: "edge target " + edge.Target + " does not exist",
				Params:  map[string]any{"nodeId": edge.Target},
			})
		}
	}
	nodeByID := make(map[string]wftypes.Node, len(v.steps))
	for _, step := range v.steps {
		nodeByID[step.ID] = step
	}
	for _, wire := range v.wires {
		v.checkPorts(wire, nodeByID[wire.Source], nodeByID[wire.Target])
	}
}

// caseOutput matches the numbered outputs of a switch (case_1, case_2, ...).
var caseOutput = regexp.MustCompile(`^case_\d+$`)

// checkPorts validates one edge between two steps whose types are known.
func (v *graphValidator) checkPorts(wire wftypes.Edge, source, target wftypes.Node) {
	sourceType, sourceKnown := v.types[source.ID]
	targetType, targetKnown := v.types[target.ID]
	if !sourceKnown || !targetKnown {
		return
	}
	sourcePort, sourceDeclared := namedNodeParameter(sourceType.Outputs, wire.SourceOutput)
	if wire.SourceOutput != "" && !sourceDeclared && hasFixedOutputs(source, sourceType) && !emitsUndeclared(source, sourceType, wire.SourceOutput) {
		// The target of such an edge is skipped on every run: the executor
		// takes an edge only when its source emitted the named output.
		v.report(wftypes.GraphIssue{
			NodeID: source.ID, EdgeID: wftypes.EdgeKey(wire), Field: wire.SourceOutput,
			Code: wftypes.IssueUnknownSourcePort, Severity: wftypes.IssueSeverityError,
			Message: fmt.Sprintf("%s has no output %q, so the step after it would never run; its outputs are %s",
				source.Type, wire.SourceOutput, strings.Join(parameterNames(sourceType.Outputs), ", ")),
			Params: map[string]any{"nodeType": source.Type, "output": wire.SourceOutput, "outputs": parameterNames(sourceType.Outputs)},
		})
		return
	}
	targetPort, targetDeclared := namedNodeParameter(targetType.Inputs, wire.TargetInput)
	if sourceDeclared && targetDeclared && !areBackendPortTypesCompatible(sourcePort.Type, targetPort.Type) {
		v.report(wftypes.GraphIssue{
			EdgeID: wftypes.EdgeKey(wire), Code: wftypes.IssueIncompatiblePorts, Severity: wftypes.IssueSeverityError,
			Message: "incompatible port connection: cannot connect " + source.Type + "." + wire.SourceOutput + " (" + sourcePort.Type + ") to " +
				target.Type + "." + wire.TargetInput + " (" + targetPort.Type + ")",
			Params: map[string]any{"sourceType": sourcePort.Type, "targetType": targetPort.Type},
		})
	}
}

// hasFixedOutputs reports whether the catalog entry lists every output the
// node can emit. Nodes whose outputs repeat or are not declared at all can
// emit names the catalog does not know.
func hasFixedOutputs(node wftypes.Node, nodeType nodes.NodeType) bool {
	if len(nodeType.Outputs) == 0 {
		return false
	}
	for _, output := range nodeType.Outputs {
		if output.Repeated {
			return false
		}
	}
	return true
}

// emitsUndeclared accepts the legitimate kinds of output a catalog entry does
// not list by name: the error exit of a step set to continue on it, a further
// case of a switch, and an output the node instance declares for itself.
func emitsUndeclared(node wftypes.Node, nodeType nodes.NodeType, port string) bool {
	if port == wfexec.ErrorPort {
		// A step set to continue on its error exit has one, whatever its type.
		settings, err := wfexec.ParseNodeSettings(node.Metadata, wftypes.DefaultRunPolicy())
		return err == nil && settings.ErrorPath
	}
	if caseOutput.MatchString(port) {
		for _, output := range nodeType.Outputs {
			if caseOutput.MatchString(output.Name) {
				return true
			}
		}
	}
	for _, output := range node.Outputs {
		if output.Name == port {
			return true
		}
	}
	return false
}

func parameterNames(params []nodes.Parameter) []string {
	names := make([]string, len(params))
	for i, param := range params {
		names[i] = param.Name
	}
	return names
}

func namedNodeParameter(params []nodes.Parameter, name string) (nodes.Parameter, bool) {
	for _, param := range params {
		if param.Name == name {
			return param, true
		}
	}
	return nodes.Parameter{}, false
}

func (v *graphValidator) checkStructure() {
	if _, err := wftypes.TopoSort(v.steps, v.wires); err != nil {
		v.report(wftypes.GraphIssue{
			Code: wftypes.IssueCycle, Severity: wftypes.IssueSeverityError,
			Message: "workflow contains a cycle: a step cannot lead back to itself",
		})
		// The remaining checks reason about what runs before what.
		return
	}
	v.checkFanIn()
	v.checkTriggerReach()
}

// conditionalOutput reports an output a node emits on one path only, so an
// edge leaving from it is not taken on every run.
func conditionalOutput(port string) bool {
	return port == "true" || port == "false" || port == "default" || port == wfexec.ErrorPort ||
		caseOutput.MatchString(port)
}

// checkFanIn warns about an input two edges are certain to deliver to in the
// same run, which fails the step: an input takes one value. Edges on
// alternative branches are fine, since only one of them is ever active, so
// only edges that are taken on every run are counted.
func (v *graphValidator) checkFanIn() {
	inbound := make(map[string][]wftypes.Edge)
	for _, wire := range v.wires {
		inbound[wire.Target] = append(inbound[wire.Target], wire)
	}
	always := make(map[string]bool, len(v.steps))
	var alwaysRuns func(id string) bool
	alwaysRuns = func(id string) bool {
		if known, done := always[id]; done {
			return known
		}
		runs := len(inbound[id]) == 0
		for _, wire := range inbound[id] {
			if !conditionalOutput(wire.SourceOutput) && alwaysRuns(wire.Source) {
				runs = true
			}
		}
		always[id] = runs
		return runs
	}

	for _, step := range v.steps {
		firstSource := make(map[string]string)
		reported := make(map[string]bool)
		for _, wire := range inbound[step.ID] {
			if wire.TargetInput == "" || wire.SourceOutput == "" || conditionalOutput(wire.SourceOutput) || !alwaysRuns(wire.Source) {
				continue
			}
			previous, taken := firstSource[wire.TargetInput]
			if !taken {
				firstSource[wire.TargetInput] = wire.Source
				continue
			}
			if reported[wire.TargetInput] {
				continue
			}
			reported[wire.TargetInput] = true
			v.report(wftypes.GraphIssue{
				NodeID: step.ID, EdgeID: wftypes.EdgeKey(wire), Field: wire.TargetInput,
				Code: wftypes.IssueFanInConflict, Severity: wftypes.IssueSeverityWarning,
				Message: fmt.Sprintf(
					"input %q receives a value from both %q and %q on every run, which fails the step; connect only one of them or merge them in a join step first",
					wire.TargetInput, previous, wire.Source,
				),
				Params: map[string]any{"input": wire.TargetInput, "sources": []string{previous, wire.Source}},
			})
		}
	}
}

// checkTriggerReach warns when nothing starts the workflow, and about steps
// that are not connected to a trigger: such a step still runs on every
// execution, with none of the trigger's data.
func (v *graphValidator) checkTriggerReach() {
	if len(v.steps) == 0 {
		return
	}
	linked := make(map[string][]string)
	for _, wire := range v.wires {
		linked[wire.Source] = append(linked[wire.Source], wire.Target)
		linked[wire.Target] = append(linked[wire.Target], wire.Source)
	}
	connected := make(map[string]bool, len(v.steps))
	var queue []string
	for _, step := range v.steps {
		if wfexec.StartsRun(v.types[step.ID]) {
			connected[step.ID] = true
			queue = append(queue, step.ID)
		}
	}
	if len(queue) == 0 {
		v.report(wftypes.GraphIssue{
			Code: wftypes.IssueMissingTrigger, Severity: wftypes.IssueSeverityWarning,
			Message: "the workflow has no trigger, so it only runs when started by hand",
		})
		return
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, next := range linked[id] {
			if !connected[next] {
				connected[next] = true
				queue = append(queue, next)
			}
		}
	}
	for _, step := range v.steps {
		if connected[step.ID] {
			continue
		}
		v.report(wftypes.GraphIssue{
			NodeID: step.ID, Code: wftypes.IssueNodeNotConnected, Severity: wftypes.IssueSeverityWarning,
			Message: "this step is not connected to a trigger; it still runs on every execution, without the trigger's data",
		})
	}
}
