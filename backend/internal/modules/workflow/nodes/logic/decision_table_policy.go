package logic

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/pkg/maps"
)

type decisionTableNodeRequest struct {
	input   map[string]any
	tableID string
}

func resolveDecisionTableNodeRequest(nc nodes.NodeContext) (decisionTableNodeRequest, string) {
	input, err := nodes.ObjectInput(nc.Inputs["input"], "input")
	if err != nil {
		return decisionTableNodeRequest{}, err.Error()
	}
	if len(input) == 0 {
		if payload := nodes.EventPayload(nc.Env); len(payload) > 0 {
			input = payload
		}
	}
	if input == nil {
		return decisionTableNodeRequest{}, "input must be a JSON object"
	}

	tableID := nodes.CoerceString(nc.Inputs["tableId"])
	if tableID == "" {
		tableID = nc.Metadata["tableId"]
	}
	if tableID == "" {
		return decisionTableNodeRequest{}, "tableId is required"
	}

	return decisionTableNodeRequest{input: input, tableID: tableID}, ""
}

// loadDecisionTableNodeJDM loads the table the node references through the
// environment's loader. The node never picks a table itself: which document a
// reference means (draft, published copy, template) is the loader's decision.
func loadDecisionTableNodeJDM(
	ctx context.Context,
	env any,
	request decisionTableNodeRequest,
) ([]byte, string) {
	loader := resolveDecisionTableLoader(env)
	if loader == nil {
		return nil, "decision table loader not available"
	}
	if ctx == nil {
		return nil, "execution context is required"
	}
	ctx = nodes.ExecutionContext(ctx, decisionTableType.ID)
	jdm, err := loader.DecisionTableJDM(ctx, request.tableID)
	if err != nil {
		return nil, err.Error()
	}
	return jdm, ""
}

func mergeDecisionTableContext(input map[string]any, result map[string]any) map[string]any {
	return maps.MergeAny(input, result)
}
