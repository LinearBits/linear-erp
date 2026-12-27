package execution

import (
	"fmt"
	"sort"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// logicEntryType is the node a logic graph starts at. It plays the trigger's
// part there: its payload is the record the graph is evaluated for.
const logicEntryType = "logic-input"

// StartsRun reports whether a node of this catalog type starts a run: a
// trigger, or the entry of a logic graph. The catalog's category decides, so
// a trigger type is recognised whatever its id looks like. Save validation
// and the executor both ask here.
func StartsRun(nodeType nodes.NodeType) bool {
	return nodeType.Category == nodes.CategoryTrigger || nodeType.ID == logicEntryType
}

// graphIndex answers the questions a run asks about the executable part of a
// workflow graph.
type graphIndex struct {
	nodes   map[string]wftypes.Node
	inbound map[string][]wftypes.Edge
	// startsRun has the nodes that start a run (see StartsRun).
	startsRun map[string]bool
	// position is each node's place in the execution order; nil when the
	// order is not known (a single node resolved outside a run).
	position map[string]int
}

func newGraphIndex(graphNodes []wftypes.Node, edges []wftypes.Edge, registry *nodes.Registry) graphIndex {
	steps, wires := wftypes.ExecutableGraph(graphNodes, edges)
	index := graphIndex{
		nodes:     make(map[string]wftypes.Node, len(steps)),
		inbound:   inboundEdges(wires),
		startsRun: make(map[string]bool),
	}
	for _, n := range steps {
		index.nodes[n.ID] = n
		if nodeType, known := registry.Lookup(n.Type); known && StartsRun(nodeType) {
			index.startsRun[n.ID] = true
		}
	}
	return index
}

func inboundEdges(edges []wftypes.Edge) map[string][]wftypes.Edge {
	inbound := make(map[string][]wftypes.Edge)
	for _, edge := range edges {
		inbound[edge.Target] = append(inbound[edge.Target], edge)
	}
	return inbound
}

func (g *graphIndex) setOrder(order []string) {
	g.position = make(map[string]int, len(order))
	for i, id := range order {
		g.position[id] = i
	}
}

// ancestors returns every node from which nodeID can be reached, each one
// after the nodes it depends on.
func (g graphIndex) ancestors(nodeID string) []string {
	var order []string
	seen := map[string]bool{nodeID: true}
	var visit func(id string)
	visit = func(id string) {
		for _, edge := range g.inbound[id] {
			if seen[edge.Source] {
				continue
			}
			seen[edge.Source] = true
			visit(edge.Source)
			order = append(order, edge.Source)
		}
	}
	visit(nodeID)
	return order
}

// upstream returns the nodes whose outputs a template on nodeID may read.
// Inside a run these are the node's ancestors in execution order, least
// significant first: on a bare-key clash (json.result) the last one wins, so
// the answer never depends on map iteration or on unrelated branches. When a
// caller supplies outputs for a single node (ancestorsOnly false), outputs of
// nodes that are not ancestors are readable too; they are listed before the
// ancestors, in node id order.
func (g graphIndex) upstream(nodeID string, outputs map[string]map[string]any, ancestorsOnly bool) []string {
	var visible []string
	isAncestor := make(map[string]bool)
	for _, id := range g.ancestors(nodeID) {
		isAncestor[id] = true
		if _, executed := outputs[id]; executed {
			visible = append(visible, id)
		}
	}
	if g.position != nil {
		sort.SliceStable(visible, func(i, j int) bool { return g.position[visible[i]] < g.position[visible[j]] })
	}
	if ancestorsOnly {
		return visible
	}
	var others []string
	for id := range outputs {
		if !isAncestor[id] && id != nodeID {
			others = append(others, id)
		}
	}
	sort.Strings(others)
	return append(others, visible...)
}

// templateMeta is the run-level data templates can read besides node outputs.
type templateMeta struct {
	workflow  map[string]any
	execution map[string]any
}

// runMeta builds the workflow and execution bindings of a run. It is the one
// place that decides which keys exist, so every way of running a node offers
// the same ones.
func runMeta(run wftypes.RunIdentity) templateMeta {
	return templateMeta{
		workflow:  map[string]any{"id": run.WorkflowID, "name": run.WorkflowName, "active": run.WorkflowActive},
		execution: map[string]any{"id": run.ExecutionID, "mode": run.Mode},
	}
}

// evalContext builds what the templates of nodeID are resolved against.
//
// Bare output names follow execution order when multiple nodes emit one:
// inside a run (ancestorsOnly) the ancestor executed last wins. Outputs a
// caller supplies for a single node come without an execution order, so there
// the lowest node id wins, as expressions.FlattenOutputs decides it.
func (g graphIndex) evalContext(nodeID string, outputs map[string]map[string]any, ancestorsOnly bool, env any, meta templateMeta) expressions.EvalContext {
	order := g.upstream(nodeID, outputs, ancestorsOnly)
	visible := make(map[string]map[string]any, len(order))
	for _, id := range order {
		visible[id] = outputs[id]
	}
	flat := expressions.FlattenOutputs(visible)
	if ancestorsOnly {
		flat = expressions.FlattenOutputsOrdered(visible, order)
	}
	ctx := expressions.BuildEvalContext(flat, visible, envMapFromRuntime(env))
	for _, id := range order {
		if g.startsRun[id] {
			ctx = ctx.WithTrigger(visible[id])
			break
		}
	}
	ctx.Workflow, ctx.Execution = meta.workflow, meta.execution
	return withRunRecord(withRunTenant(ctx, env), env).InZone(envTimezone(env))
}

// skipReason says why a node must not run ("" when it runs), given the edges
// that end at it and what happened to their sources.
//
// A plain connection (no source output) only sequences the target after its
// source. A named source output selects the target when the source emitted
// that key. The target is skipped when none of its inbound edges is
// available. A failed source skips the target outright unless the target is
// marked continueOnError.
func skipReason(node wftypes.Node, inbound []wftypes.Edge, outputs map[string]map[string]any, failed, skipped map[string]bool) string {
	unavailable := 0
	sourceFailed, branchNotTaken := false, false
	for _, edge := range inbound {
		switch {
		case failed[edge.Source]:
			unavailable++
			sourceFailed = true
		case skipped[edge.Source]:
			unavailable++
		case edge.SourceOutput == "" && tookErrorPath(outputs[edge.Source]):
			// A step that failed onto its error exit takes none of its others.
			unavailable++
			branchNotTaken = true
		case edge.SourceOutput == "":
		default:
			if _, emitted := outputs[edge.Source][edge.SourceOutput]; !emitted {
				unavailable++
				branchNotTaken = true
			}
		}
	}
	switch {
	case sourceFailed && node.Metadata[metaContinueOnError] == "true":
		return ""
	case sourceFailed:
		return wftypes.SkipUpstreamFailed
	case len(inbound) == 0 || unavailable < len(inbound):
		return ""
	case branchNotTaken:
		return wftypes.SkipBranchNotTaken
	default:
		return wftypes.SkipUpstreamSkipped
	}
}

// tookErrorPath reports whether a step's outputs are those of a failure sent
// down its error exit.
func tookErrorPath(outputs map[string]any) bool {
	_, ok := outputs[ErrorPort]
	return ok && len(outputs) == 1
}

// ShouldSkip reports whether node should be skipped given the current edge set, outputs, failed, and skipped maps.
func ShouldSkip(node wftypes.Node, edges []wftypes.Edge, outputs map[string]map[string]any, failed, skipped map[string]bool) bool {
	var inbound []wftypes.Edge
	for _, edge := range edges {
		if edge.Target == node.ID {
			inbound = append(inbound, edge)
		}
	}
	return skipReason(node, inbound, outputs, failed, skipped) != ""
}

// ToNodeParams converts wftypes.Parameter slice to the nodes.Parameter form expected by node Execute calls.
func ToNodeParams(ps []wftypes.Parameter) []nodes.Parameter {
	if len(ps) == 0 {
		return nil
	}
	out := make([]nodes.Parameter, len(ps))
	for i, p := range ps {
		out[i] = nodes.Parameter{
			Name: p.Name, Type: p.Type, Value: p.Value,
			Description: p.Description, Required: p.Required,
			Hidden: p.Hidden, Repeated: p.Repeated,
		}
	}
	return out
}

// ResolveInputs returns the inputs a node executes with when it is run
// outside Executor.Execute (the durable process runner): the node's authored
// parameters with their templates resolved against outputs, overlaid with the
// values its active inbound edges deliver. When several nodes emit the same
// bare key, the one latest in outputOrder wins (the runner passes the nodes
// that come before this one, in graph order); without an order the lowest
// node id does. run is what {{ workflow.* }} and {{ execution.* }} read. The
// node's type is looked up in the default registry, which is where that
// runner creates its nodes.
//
// A field a template reads that is not there resolves to blank here too; the
// warnings name each one, as a run record does.
func ResolveInputs(node wftypes.Node, edges []wftypes.Edge, outputs map[string]map[string]any, outputOrder []string, env any, run wftypes.RunIdentity) (map[string]any, []wftypes.NodeWarning, error) {
	bindings, failure := collectInputBindings(node, edges, outputs)
	if failure != nil {
		return nil, nil, failure
	}
	if nodeType, described := nodes.Default.Lookup(node.Type); described {
		bindings.text = textInputs(nodeType)
	}
	scope := newLazyScope(func() expressions.EvalContext {
		flat := expressions.FlattenOutputs(outputs)
		if len(outputOrder) > 0 {
			flat = expressions.FlattenOutputsOrdered(outputs, outputOrder)
		}
		evalCtx := expressions.BuildEvalContext(flat, outputs, envMapFromRuntime(env))
		meta := runMeta(run)
		evalCtx.Workflow, evalCtx.Execution = meta.workflow, meta.execution
		return withRunTenant(evalCtx, env)
	})
	var warnings nodeWarnings
	resolved, failure := bindings.resolve(scope, &warnings)
	if failure != nil {
		return nil, warnings.sorted(), failure
	}
	return resolved, warnings.sorted(), nil
}

// inputBindings keeps what the workflow author configured on a node apart
// from what arrives as data. Only authored parameters are searched for {{ }}
// templates. Bound values (a value delivered by an edge, or a payload injected
// with wftypes.Opaque) reach the node exactly as they were produced: text
// inside them is never evaluated, whatever it contains.
type inputBindings struct {
	parameters map[string]any
	bound      map[string]any
	// text names the inputs the node's catalog entry declares as strings. An
	// authored value that is exactly one template has the type of its result
	// (a number, an object); for these inputs it is rendered as text, the way
	// it would be inside a longer string, because the node reads a string.
	// Bound values are never converted.
	text map[string]bool
}

// collectInputBindings collects a node's authored parameters and the values
// its active inbound edges deliver. An edge is active when its source emitted
// the edge's source output; only edges with a target input carry data. A value
// on an edge replaces the authored parameter of the same input.
func collectInputBindings(node wftypes.Node, edges []wftypes.Edge, outputs map[string]map[string]any) (inputBindings, *nodeFailure) {
	bindings := inputBindings{parameters: make(map[string]any), bound: make(map[string]any)}
	for _, p := range node.Inputs {
		switch value := p.Value.(type) {
		case nil:
		case wftypes.Opaque:
			bindings.bound[p.Name] = value.Value
		default:
			bindings.parameters[p.Name] = value
		}
	}
	boundBy := make(map[string]string)
	for _, edge := range edges {
		if edge.Target != node.ID || edge.TargetInput == "" {
			continue
		}
		value, active := outputs[edge.Source][edge.SourceOutput]
		if !active {
			continue
		}
		if previous, exists := boundBy[edge.TargetInput]; exists {
			return inputBindings{}, &nodeFailure{
				code: wftypes.NodeErrInputConflict,
				message: fmt.Sprintf(
					"input %q received a value from two steps in the same run (%q and %q); an input takes one value, so connect only one of them or merge them in a join step first",
					edge.TargetInput, previous, edge.Source,
				),
				params: map[string]any{"input": edge.TargetInput, "sources": []string{previous, edge.Source}},
			}
		}
		boundBy[edge.TargetInput] = edge.Source
		delete(bindings.parameters, edge.TargetInput)
		bindings.bound[edge.TargetInput] = value
	}
	return bindings, nil
}

// resolve returns the inputs the node executes with: every authored parameter
// with its templates resolved against scope, overlaid with the bound values.
// Inputs named in except are left out. Fields the templates read that were
// not there are added to warnings.
func (b inputBindings) resolve(scope *lazyScope, warnings *nodeWarnings, except ...string) (map[string]any, *nodeFailure) {
	// Edge values are runtime data, so only authored parameters are templates.
	return b.resolveWith(scope.get, warnings, except...)
}
