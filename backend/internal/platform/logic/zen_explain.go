package logic

import (
	"encoding/json"
	"errors"
	"sort"

	zen "github.com/gorules/zen-go"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// explainMaxDepth bounds how deep the engine follows nested decisions while
// tracing; a document here holds no decisionNode, so one level is the graph.
const explainMaxDepth = 5

// TraceStep is one node the engine ran for a decision, in the order it ran.
// A node the decision never reached (a switch branch not taken) has no step.
type TraceStep struct {
	NodeID string `json:"nodeId"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Order  int    `json:"order"`
	Input  any    `json:"input,omitempty"`
	Output any    `json:"output,omitempty"`
	// Changed is what the step changed in what it was given; see Changes.
	Changed  []FieldChange `json:"changed,omitempty"`
	Duration string        `json:"duration,omitempty"`
	// MatchedRules are the ids of the decision table rows that fired: one
	// under the first hit policy, every matching row under collect.
	MatchedRules []string `json:"matchedRules,omitempty"`
	// Branches are the ids of the switch statements whose branch was taken.
	Branches []string `json:"branches,omitempty"`

	given, answered json.RawMessage
}

// Changes works out what the step changed in what it was given. A step that
// was read back from a stored run does not know it any more.
func (s TraceStep) Changes() []FieldChange {
	if s.Type == "inputNode" || s.Type == "outputNode" {
		return nil
	}
	given, _ := decoded(s.given).(map[string]any)
	answered, _ := decoded(s.answered).(map[string]any)
	return Changes(given, answered)
}

// Explanation is a decision's answer with the path the engine took to it.
type Explanation struct {
	Result   map[string]any `json:"result"`
	Trace    []TraceStep    `json:"trace"`
	Duration string         `json:"duration,omitempty"`
}

// Explain evaluates an author's JDM document (a draft or an unsaved edit)
// and returns, node by node, what each step received and returned, which
// table rows matched and which switch branches were taken. Its failures are
// the document's, reported to the author and not logged as the platform's,
// and only one author document is evaluated at a time (ErrDecisionBusy).
func (z *Zen) Explain(jdmJSON []byte, input map[string]any) (*Explanation, error) {
	return explain(jdmJSON, input, true)
}

// ExplainPath evaluates a JDM document like Evaluate and returns its answer
// with the path it took: the steps in order with the rows matched and the
// branches taken, without what each step received and returned.
func (z *Zen) ExplainPath(jdmJSON []byte, input map[string]any) (*Explanation, error) {
	return explain(jdmJSON, input, false)
}

func explain(jdmJSON []byte, input map[string]any, author bool) (*Explanation, error) {
	safeInput, err := engineInput(input)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if author {
		// Author drafts are ephemeral and must not pollute the production LRU cache.
		types, err := parseAndCheckJDMDocument(jdmJSON)
		if err != nil {
			return nil, err
		}
		dec, err := sharedZenEngine().CreateDecision(jdmJSON)
		if err != nil {
			return nil, err
		}
		out, err = withAuthorDeadlineCleanup(dec.Dispose, func() (map[string]any, error) {
			return explainDecision(dec, types, safeInput, true)
		})
		if err != nil {
			return nil, err
		}
	} else {
		entry, err := defaultDecisionCache.acquire(jdmJSON)
		if err != nil {
			var createErr *createDecisionError
			if errors.As(err, &createErr) {
				ctx := logging.RootContext("logic", "zen")
				return nil, logging.LogInfraErrorAndReturn(ctx, "logic.zen.create_decision_failed", "logic.Zen.ExplainPath", "create_decision", createErr.err)
			}
			return nil, err
		}
		out, err = withZenDeadlineCleanup(entry.release, func() (map[string]any, error) {
			return explainDecision(entry.decision, entry.nodeTypes, safeInput, false)
		})
		if err != nil {
			return nil, err
		}
	}
	explained, _ := out[explanationKey].(*Explanation)
	if explained == nil {
		return &Explanation{Result: map[string]any{}, Trace: []TraceStep{}}, nil
	}
	return explained, nil
}

const explanationKey = "explanation"

// explainDecision runs a compiled decision with its trace. full keeps each
// step's input and output; a failure of a full (author) run is returned as it
// is, one of a production run is logged as the platform's.
func explainDecision(decision zen.Decision, types map[string]string, safeInput json.RawMessage, full bool) (map[string]any, error) {
	ctx := logging.RootContext("logic", "zen")
	fail := func(event, step string, err error) error {
		if full {
			return err
		}
		return logging.LogInfraErrorAndReturn(ctx, event, "logic.Zen.ExplainPath", step, err)
	}

	response, err := decision.EvaluateWithOpts([]byte(safeInput), zen.EvaluationOptions{Trace: true, MaxDepth: explainMaxDepth})
	if err != nil {
		return nil, fail("logic.zen.evaluate_failed", "evaluate", err)
	}
	result, err := decisionResult(response.Result)
	if err != nil {
		return nil, fail("logic.zen.result_parse_failed", "parse", err)
	}
	var raw json.RawMessage
	if response.Trace != nil {
		raw = *response.Trace
	}
	return map[string]any{explanationKey: &Explanation{
		Result:   result,
		Trace:    traceSteps(raw, types, full),
		Duration: response.Performance,
	}}, nil
}

func decisionResult(raw json.RawMessage) (map[string]any, error) {
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err == nil {
		if out == nil {
			out = map[string]any{}
		}
		return out, nil
	}
	var scalar any
	if err := json.Unmarshal(raw, &scalar); err != nil {
		return nil, err
	}
	return map[string]any{"result": scalar}, nil
}

type rawTraceNode struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Order       int             `json:"order"`
	Input       json.RawMessage `json:"input"`
	Output      json.RawMessage `json:"output"`
	Performance string          `json:"performance"`
	TraceData   json.RawMessage `json:"traceData"`
}

type rawRuleHit struct {
	Rule map[string]any `json:"rule"`
}

type rawSwitchHit struct {
	Statements []struct {
		ID string `json:"id"`
	} `json:"statements"`
}

// traceSteps reads the engine's trace (an object keyed by node id) into
// steps in execution order, with each step's input and output when full. A
// trace it cannot read gives no steps rather than failing a decision that did
// evaluate.
func traceSteps(raw json.RawMessage, types map[string]string, full bool) []TraceStep {
	steps := []TraceStep{}
	if len(raw) == 0 {
		return steps
	}
	var nodes map[string]rawTraceNode
	if json.Unmarshal(raw, &nodes) != nil {
		return steps
	}
	for key, n := range nodes {
		id := n.ID
		if id == "" {
			id = key
		}
		step := TraceStep{
			NodeID:   id,
			Name:     n.Name,
			Type:     types[id],
			Order:    n.Order,
			Duration: n.Performance,
			given:    n.Input,
			answered: n.Output,
		}
		if full {
			step.Input, step.Output = decoded(n.Input), decoded(n.Output)
			step.Changed = step.Changes()
		}
		switch step.Type {
		case "decisionTableNode":
			step.MatchedRules = matchedRules(n.TraceData)
		case "switchNode":
			step.Branches = takenBranches(n.TraceData)
		}
		steps = append(steps, step)
	}
	sort.SliceStable(steps, func(i, j int) bool {
		if steps[i].Order != steps[j].Order {
			return steps[i].Order < steps[j].Order
		}
		return steps[i].NodeID < steps[j].NodeID
	})
	return steps
}

func decoded(raw json.RawMessage) any {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		return nil
	}
	return v
}

// matchedRules reads a table's trace: one hit under the first hit policy,
// a list of hits under collect.
func matchedRules(data json.RawMessage) []string {
	if len(data) == 0 {
		return nil
	}
	var hits []rawRuleHit
	if json.Unmarshal(data, &hits) != nil {
		var one rawRuleHit
		if json.Unmarshal(data, &one) != nil {
			return nil
		}
		hits = []rawRuleHit{one}
	}
	var ids []string
	for _, hit := range hits {
		if id, ok := hit.Rule["_id"].(string); ok && id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func takenBranches(data json.RawMessage) []string {
	if len(data) == 0 {
		return nil
	}
	var hit rawSwitchHit
	if json.Unmarshal(data, &hit) != nil {
		return nil
	}
	var ids []string
	for _, s := range hit.Statements {
		if s.ID != "" {
			ids = append(ids, s.ID)
		}
	}
	return ids
}
