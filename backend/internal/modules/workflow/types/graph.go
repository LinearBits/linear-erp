package types

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// IsVisualNode reports whether nodeType is a canvas annotation (a note, a
// group frame, a shape). Annotations are saved with the graph and are never
// validated as steps or executed.
func IsVisualNode(nodeType string) bool {
	switch nodeType {
	case "sticky-note", "group", "shape", "note":
		return true
	default:
		return false
	}
}

// ExecutableGraph returns the part of a graph a run walks: every node that is
// not an annotation, and the edges that connect two such nodes.
func ExecutableGraph(graphNodes []Node, edges []Edge) ([]Node, []Edge) {
	steps := make([]Node, 0, len(graphNodes))
	isStep := make(map[string]bool, len(graphNodes))
	for _, n := range graphNodes {
		if IsVisualNode(n.Type) {
			continue
		}
		steps = append(steps, n)
		isStep[n.ID] = true
	}
	wires := make([]Edge, 0, len(edges))
	for _, edge := range edges {
		if isStep[edge.Source] && isStep[edge.Target] {
			wires = append(wires, edge)
		}
	}
	return steps, wires
}

// TopoSort returns the IDs of the executable nodes in dependency order.
// Annotations are left out, edges that mention an unknown node or an
// annotation are ignored, and a cycle returns an error.
func TopoSort(graphNodes []Node, edges []Edge) ([]string, error) {
	steps, wires := ExecutableGraph(graphNodes, edges)
	indegree := make(map[string]int, len(steps))
	for _, n := range steps {
		indegree[n.ID] = 0
	}

	adj := make(map[string][]string)
	for _, edge := range wires {
		adj[edge.Source] = append(adj[edge.Source], edge.Target)
		indegree[edge.Target]++
	}

	queue := make([]string, 0, len(steps))
	for _, n := range steps {
		if indegree[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}

	order := make([]string, 0, len(steps))
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		order = append(order, id)
		for _, t := range adj[id] {
			indegree[t]--
			if indegree[t] == 0 {
				queue = append(queue, t)
			}
		}
	}

	if len(order) != len(steps) {
		return nil, fmt.Errorf("workflow graph contains a cycle")
	}
	return order, nil
}

// Opaque marks a node input value as data rather than configuration. The
// executor hands the wrapped value to the node unchanged and never looks for
// {{ }} templates inside it. Code that injects run-time payloads into a node's
// inputs (a logic graph's input record, for example) wraps them so text that
// arrived from outside can never be evaluated as an expression.
type Opaque struct {
	Value any
}

// MarshalJSON writes the wrapped value, so a stored definition snapshot shows
// the payload itself.
func (o Opaque) MarshalJSON() ([]byte, error) {
	return json.Marshal(o.Value)
}

// FirstInputString returns the first non-empty string input of inputName on a
// node whose type is nodeType. Unknown nodes and blank values are skipped.
func FirstInputString(nodes []Node, nodeType, inputName string) string {
	for _, n := range nodes {
		if n.Type != nodeType {
			continue
		}
		for _, in := range n.Inputs {
			if in.Name == inputName {
				if v, ok := in.Value.(string); ok && v != "" {
					return v
				}
			}
		}
	}
	return ""
}

// ScheduleExpression returns the cron expression on the first scheduled trigger.
func ScheduleExpression(nodes []Node) string {
	return FirstInputString(nodes, "receive-scheduled-trigger", "scheduleExpression")
}

// ManualScheduleExpression is the scheduleExpression of a scheduled-trigger
// node that is only started by hand (the designer's "Manual" trigger).
const ManualScheduleExpression = "manual-execution"

// triggerByNodeType is the workflow-level trigger each trigger node implies.
// ERP-event and scheduled triggers are read from the node's settings.
var triggerByNodeType = map[string]string{
	"http-webhook": TriggerHTTPHook,
}

// GraphTrigger is the workflow-level trigger the graph's trigger node implies,
// the value of the trigger column: the event name of an ERP-event trigger
// (`customer.created`, what seeded workflows store and what record pages read
// to show a workflow on its record type), `scheduled` for a schedule, the
// kind of an HTTP trigger, and `manual` for a trigger that is only started by
// hand or has no event yet. ok is false when the graph has no trigger node
// that sets the column: the stored trigger then stays as it is.
func GraphTrigger(nodes []Node) (trigger string, ok bool) {
	for _, n := range nodes {
		switch n.Type {
		case "receive-erp-event":
			event := strings.TrimSpace(FirstInputString([]Node{n}, n.Type, "eventName"))
			if event == "" || event == TriggerManual {
				return TriggerManual, true
			}
			return event, true
		case "receive-scheduled-trigger":
			expression := strings.TrimSpace(FirstInputString([]Node{n}, n.Type, "scheduleExpression"))
			if expression == "" || expression == ManualScheduleExpression {
				return TriggerManual, true
			}
			return TriggerScheduled, true
		default:
			if trigger, known := triggerByNodeType[n.Type]; known {
				return trigger, true
			}
		}
	}
	return "", false
}

// StepsVersion identifies what a workflow does: a hash of its steps and the
// links between them, as JSON (encoding/json is canonical here: struct fields
// in declaration order, map keys sorted). Where a step sits on the canvas and
// its presentation data are left out, and so is everything about the workflow
// itself (name, tags, on or off): a run and the workflow it ran have the same
// StepsVersion exactly when the run executed the steps the workflow has now.
func StepsVersion(nodes []Node, edges []Edge) string {
	steps := make([]Node, len(nodes))
	for i, n := range nodes {
		n.Position = Position{}
		n.Data = nil
		steps[i] = n
	}
	if edges == nil {
		edges = []Edge{}
	}
	b, err := json.Marshal(struct {
		Nodes []Node `json:"nodes"`
		Edges []Edge `json:"edges"`
	}{steps, edges})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
