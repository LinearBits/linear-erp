package execution

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func lastNodeExecutionError(nodes []wftypes.NodeExecution) string {
	for i := len(nodes) - 1; i >= 0; i-- {
		if nodes[i].Status == wftypes.StatusError && nodes[i].Error != "" {
			return nodes[i].Error
		}
	}
	return ""
}

func missingRequiredNodeInput(inputs inputBindings, perItem bool, defs []nodes.Parameter) (string, bool) {
	for _, inputDef := range defs {
		if !inputDef.Required || inputs.has(inputDef.Name) {
			continue
		}
		// A per-item node receives each element as its "item" input.
		if perItem && inputDef.Name == "item" {
			continue
		}
		return inputDef.Name, true
	}
	return "", false
}

// partialNodeOutputs returns the outputs of a failed per-item node when at
// least one item succeeded, so a downstream continueOnError node can still
// read the items that worked.
func partialNodeOutputs(outputs map[string]any) (map[string]any, bool) {
	items, ok := outputs["items"].([]any)
	if !ok || len(items) == 0 {
		return nil, false
	}
	return outputs, true
}

// invalidOutput finds a value in a node's outputs that cannot be stored with
// the run: a NaN or infinite number, or a Go value JSON has no form for. One
// such value would make the whole execution record unpersistable, so the node
// that produced it fails instead, with the output named.
func invalidOutput(outputs map[string]any) *nodeFailure {
	for name, value := range outputs {
		if path, problem := unstorable(value, name); problem != "" {
			return &nodeFailure{
				code:    wftypes.NodeErrInvalidOutput,
				message: fmt.Sprintf("output %q %s, so the step's result cannot be stored", path, problem),
				params:  map[string]any{"output": path},
			}
		}
	}
	return nil
}

// StorableOutputs returns the outputs of a node that ran outside
// Executor.Execute (the durable process runner) as a run carries them: every
// value in plain JSON shape. It fails, naming the output, when one of them
// cannot be stored with the run.
func StorableOutputs(outputs map[string]any) (map[string]any, error) {
	normalized := nodes.NormalizeOutputs(outputs)
	if invalid := invalidOutput(normalized); invalid != nil {
		return nil, invalid
	}
	return normalized, nil
}

// unstorable walks v and returns the path and the problem of the first value
// that cannot be encoded as JSON ("" when everything can).
func unstorable(v any, path string) (string, string) {
	switch x := v.(type) {
	case nil, string, bool, int, int32, int64, uint, uint32, uint64, json.Number, time.Time:
		return "", ""
	case float64:
		return path, nonFiniteProblem(x)
	case float32:
		return path, nonFiniteProblem(float64(x))
	case map[string]any:
		for key, item := range x {
			if at, problem := unstorable(item, path+"."+key); problem != "" {
				return at, problem
			}
		}
		return "", ""
	case []any:
		for i, item := range x {
			if at, problem := unstorable(item, path+"["+strconv.Itoa(i)+"]"); problem != "" {
				return at, problem
			}
		}
		return "", ""
	case []map[string]any:
		for i, item := range x {
			if at, problem := unstorable(item, path+"["+strconv.Itoa(i)+"]"); problem != "" {
				return at, problem
			}
		}
		return "", ""
	case []string, map[string]string:
		return "", ""
	default:
		if _, err := json.Marshal(v); err != nil {
			return path, fmt.Sprintf("has a value JSON cannot represent (%T)", v)
		}
		return "", ""
	}
}

func nonFiniteProblem(f float64) string {
	switch {
	case math.IsNaN(f):
		return "is not a number (NaN)"
	case math.IsInf(f, 0):
		return "is infinite"
	default:
		return ""
	}
}
