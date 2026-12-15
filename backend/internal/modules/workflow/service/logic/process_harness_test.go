package logic

import (
	"context"
	"math"
	"sync"
	"time"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// Node types registered for process-runner tests.
const (
	testEmitNode   = "proctest-emit"   // emits the map configured on its "emit" input
	testRecordNode = "proctest-record" // emits {"done": true} plus the context it received
	testBlockNode  = "proctest-block"  // blocks until its context ends
	testPanicNode  = "proctest-panic"  // panics
	testTypedNode  = "proctest-typed"  // emits typed Go values: ids []string, count int
	testNaNNode    = "proctest-nan"    // emits a number JSON has no form for
	testFailNode   = "proctest-fail"   // fails with the text on its "error" input
	testPlanNode   = "proctest-plan"   // panics while planning its wait, before it executes
)

// The test nodes take ids of their own. MustRegister panics when the registry
// refuses one, so a test can never run against a missing or foreign node type.
func init() {
	register := func(id string, node nodes.ExecutableNode) {
		nodes.MustRegister(nodes.NodeType{ID: id, Type: id}, func() nodes.ExecutableNode { return node })
	}
	register(testEmitNode, emitTestNode{})
	register(testRecordNode, recordTestNode{})
	register(testBlockNode, blockTestNode{})
	register(testPanicNode, panicTestNode{})
	register(testTypedNode, typedTestNode{})
	register(testNaNNode, nanTestNode{})
	register(testFailNode, failTestNode{})
	register(testPlanNode, planPanicTestNode{})
}

type emitTestNode struct{}

func (emitTestNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	logNodeRun(nc)
	out, _ := nc.Inputs["emit"].(map[string]any)
	return nodes.NodeResult{Outputs: out}, nil
}

type recordTestNode struct{}

func (recordTestNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	logNodeRun(nc)
	return nodes.NodeResult{Outputs: map[string]any{"done": true, "context": nc.Inputs["context"]}}, nil
}

type blockTestNode struct{}

func (blockTestNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	logNodeRun(nc)
	<-nc.Ctx.Done()
	return nodes.NodeResult{}, nc.Ctx.Err()
}

type panicTestNode struct{}

func (panicTestNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	logNodeRun(nc)
	panic("boom in " + nc.Metadata[testNodeLabel])
}

type typedTestNode struct{}

func (typedTestNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	logNodeRun(nc)
	return nodes.NodeResult{Outputs: map[string]any{"ids": []string{"a", "b"}, "count": 3}}, nil
}

type nanTestNode struct{}

func (nanTestNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	logNodeRun(nc)
	return nodes.NodeResult{Outputs: map[string]any{"ratio": math.NaN()}}, nil
}

type failTestNode struct{}

func (failTestNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	logNodeRun(nc)
	message, _ := nc.Inputs["error"].(string)
	return nodes.NodeResult{Error: message}, nil
}

// planPanicTestNode is a step that waits on purpose (wfexec.PlannedWaiter)
// and panics when the runner asks how long.
type planPanicTestNode struct{ recordTestNode }

func (planPanicTestNode) PlannedWait(map[string]any) (time.Duration, error) {
	panic("bad plan")
}

// testNodeLabel is the metadata key under which a test node carries its id.
const testNodeLabel = "label"

// nodeRunLog collects, in order, the test nodes a run executed and the
// inputs each one received.
type nodeRunLog struct {
	mu     sync.Mutex
	ran    []string
	inputs map[string]map[string]any
}

type nodeRunLogKey struct{}

func withNodeRunLog(ctx context.Context) (context.Context, *nodeRunLog) {
	log := &nodeRunLog{inputs: map[string]map[string]any{}}
	return context.WithValue(ctx, nodeRunLogKey{}, log), log
}

func logNodeRun(nc nodes.NodeContext) {
	log, ok := nc.Ctx.Value(nodeRunLogKey{}).(*nodeRunLog)
	if !ok {
		return
	}
	log.mu.Lock()
	defer log.mu.Unlock()
	label := nc.Metadata[testNodeLabel]
	log.ran = append(log.ran, label)
	log.inputs[label] = nc.Inputs
}

func (l *nodeRunLog) executed() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.ran...)
}

func (l *nodeRunLog) inputsOf(label string) map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inputs[label]
}

// testNode builds a labelled graph node with static input values.
func testNode(id, nodeType string, inputs map[string]any) wftypes.Node {
	node := wftypes.Node{ID: id, Type: nodeType, Metadata: map[string]string{testNodeLabel: id}}
	for name, value := range inputs {
		node.Inputs = append(node.Inputs, wftypes.Parameter{Name: name, Value: value})
	}
	return node
}

// waitNode is a wait step that pauses on signalName. The context it receives
// through its "context" edge asks for the pause the way the shipped process
// graphs do.
func waitNode(id, signalName string) wftypes.Node {
	return wftypes.Node{ID: id, Type: waitSignalNodeType, Metadata: map[string]string{"signalName": signalName}}
}

// pausingContext is a wait-step context that requests a pause.
func pausingContext(extra map[string]any) map[string]any {
	ctx := map[string]any{"require_recount": true}
	for k, v := range extra {
		ctx[k] = v
	}
	return ctx
}

func edge(source, sourceOutput, target, targetInput string) wftypes.Edge {
	return wftypes.Edge{Source: source, SourceOutput: sourceOutput, Target: target, TargetInput: targetInput}
}

// graphProcessService is a process service whose logic key resolves to
// published; a test "republishes" the rule by replacing what it points at.
func graphProcessService(repo *processRepoFake, published *wftypes.WorkflowGraph) *Service {
	svc := processService(repo, wftypes.WorkflowGraph{}, false)
	svc.hooks.InheritedBundle = func(context.Context, string) (*workflowbundle.Bundle, error) {
		return &workflowbundle.Bundle{Graph: *published}, nil
	}
	return svc
}
