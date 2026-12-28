package logic

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// EdgeFunctionNode invokes a published serverless edge function by name and
// records the executed function ID and script SHA-256 hash in its trace output.
type EdgeFunctionNode struct{}

var edgeFunctionType = nodes.NodeType{
	ID:          "edge-function",
	Name:        "Edge Function",
	Type:        "edge-function",
	Category:    nodes.CategoryLogic,
	Description: "Invokes a published Edge Function by name with JSON input and records its script hash for auditability.",
	Icon:        "code",
	Tags:        []string{"Logic", "Function", "Serverless", "Custom"},
	Inputs: []nodes.Parameter{
		{Name: "functionName", Type: "string", Description: "Name of the published Edge Function", Required: true},
		{Name: "payload", Type: "json", Description: "JSON payload passed to handle(input); the record that started the run when empty"},
	},
	Outputs: []nodes.Parameter{
		{Name: "result", Type: "json", Description: "Value returned by the Edge Function"},
		{Name: "functionId", Type: "string", Description: "ID of the Edge Function that executed"},
		{Name: "scriptSha256", Type: "string", Description: "SHA-256 digest of the script body that executed"},
		{Name: "source", Type: "string", Description: "Whether the executed script was published or a test-run draft"},
		{Name: "trace", Type: "json", Description: "Execution provenance metadata", Hidden: true},
	},
}

func (EdgeFunctionNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	name := strings.TrimSpace(nodes.CoerceString(nc.Inputs["functionName"]))
	if name == "" {
		return nodes.NodeResult{Error: "functionName is required"}, nil
	}
	payload, err := nodes.ObjectInput(nc.Inputs["payload"], "payload")
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	if len(payload) == 0 {
		payload = nodes.EventPayload(nc.Env)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	env, _ := nc.Env.(nodes.Env)
	if env.EdgeFunctions == nil {
		return nodes.NodeResult{Error: "edge functions are not available here"}, nil
	}
	if nc.Ctx == nil {
		return nodes.NodeResult{Error: "execution context is required"}, nil
	}
	execCtx := nodes.ExecutionContext(nc.Ctx, edgeFunctionType.ID)
	var out nodes.EdgeFunctionResult
	if env.TestRun {
		if testRunner, ok := env.EdgeFunctions.(nodes.TestEdgeFunctionRunner); ok {
			out, err = testRunner.InvokeEdgeFunctionForTest(execCtx, name, payload)
		} else {
			out, err = env.EdgeFunctions.InvokeEdgeFunction(execCtx, name, payload)
		}
	} else {
		out, err = env.EdgeFunctions.InvokeEdgeFunction(execCtx, name, payload)
	}
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	if out.Error != "" {
		return nodes.NodeResult{Error: out.Error}, nil
	}
	fnName := out.FunctionName
	if fnName == "" {
		fnName = name
	}
	source := out.Source
	if source == "" {
		source = "published"
	}
	trace := map[string]any{
		"functionId":   out.FunctionID,
		"functionName": fnName,
		"scriptSha256": out.ScriptSHA256,
		"source":       source,
	}
	return nodes.NodeResult{Outputs: map[string]any{
		"result":       out.Result,
		"functionId":   out.FunctionID,
		"scriptSha256": out.ScriptSHA256,
		"source":       source,
		"trace":        trace,
	}}, nil
}

func init() {
	nodes.Register[EdgeFunctionNode](edgeFunctionType)
}
