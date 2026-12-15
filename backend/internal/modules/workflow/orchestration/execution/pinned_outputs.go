package execution

import (
	"encoding/json"
	"fmt"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// mergePinnedUpstreamOutputs returns the outputs of the nodes that feed
// targetNodeID: what the client supplied and, for every other upstream node,
// its pinned data. An upstream node with neither fails the request.
func mergePinnedUpstreamOutputs(
	wf *wftypes.Workflow,
	targetNodeID string,
	client map[string]map[string]any,
) (map[string]map[string]any, error) {
	outputs := client
	if outputs == nil {
		outputs = map[string]map[string]any{}
	}
	byID := make(map[string]wftypes.Node, len(wf.Nodes))
	for _, n := range wf.Nodes {
		byID[n.ID] = n
	}

	var missing []string
	for _, edge := range wf.Edges {
		if edge.Target != targetNodeID {
			continue
		}
		if _, supplied := outputs[edge.Source]; supplied {
			continue
		}
		payload, err := readPinnedNodeOutput(byID[edge.Source])
		if err != nil {
			return nil, err
		}
		if payload == nil {
			missing = append(missing, edge.Source)
			continue
		}
		outputs[edge.Source] = payload
	}
	if len(missing) > 0 {
		return nil, apperr.BadRequest(fmt.Sprintf("pinned data missing for upstream node(s): %v", missing))
	}
	return outputs, nil
}

func readPinnedNodeOutput(node wftypes.Node) (map[string]any, error) {
	if node.Metadata == nil {
		return nil, nil
	}
	raw, ok := node.Metadata["pinnedData"]
	if !ok || raw == "" {
		return nil, nil
	}
	var parsed any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, apperr.BadRequest(fmt.Sprintf("node %q: invalid pinnedData JSON: %v", node.ID, err))
	}
	switch v := parsed.(type) {
	case []any:
		if len(v) == 0 {
			return nil, nil
		}
		if len(v) == 1 {
			if item, ok := v[0].(map[string]any); ok {
				return hoistItemJSON(item), nil
			}
		}
		return map[string]any{"items": v}, nil
	case map[string]any:
		return hoistItemJSON(v), nil
	default:
		return map[string]any{"value": v}, nil
	}
}

// hoistItemJSON turns a pinned execution item ({"json": {...}, "binary": ...},
// the shape a run records its items in) into the plain output map it stands
// for. A record that is not an item is returned as is.
func hoistItemJSON(item map[string]any) map[string]any {
	inner, isItem := item["json"].(map[string]any)
	if !isItem {
		return item
	}
	out := make(map[string]any, len(inner)+1)
	for k, v := range inner {
		out[k] = v
	}
	if binary, hasBinary := item["binary"]; hasBinary {
		out["binary"] = binary
	}
	return out
}
