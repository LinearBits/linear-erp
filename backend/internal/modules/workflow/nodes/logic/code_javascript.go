package logic

import "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"

// CodeJSNode runs sandboxed JavaScript with $input / $json and $output bindings.
type CodeJSNode struct{}

var codeJSType = nodes.NodeType{
	ID:          "logic:core.code_js",
	Name:        "Code (JavaScript)",
	Type:        "logic:core.code_js",
	Category:    nodes.CategoryLogic,
	Description: "Execute JavaScript with $input and assign results via $output. A script that throws or times out fails the step.",
	Icon:        "code-2",
	Tags:        []string{"Logic", "Code", "JavaScript"},
	Inputs: []nodes.Parameter{
		{Name: "code", Type: "string", Description: "JavaScript source", Required: true},
		{Name: "input", Type: "json", Description: "Upstream data as $input"},
		{Name: "timeout", Type: "number", Description: "Execution timeout in milliseconds, from 1 to 60000", Value: float64(nodes.DefaultScriptTimeoutMs)},
	},
	Outputs: []nodes.Parameter{
		{Name: "result", Type: "json", Description: "Value assigned to $output"},
		{Name: "error", Type: "string", Description: "Error message when the script failed; the step fails as well"},
	},
}

// Execute runs the script. A script that throws or times out fails the node:
// reporting it only in an output would let the run finish as completed with
// every downstream step silently skipped.
func (CodeJSNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	code, _ := nc.Inputs["code"].(string)
	if code == "" {
		return nodes.NodeResult{Error: "code is required"}, nil
	}
	input := nc.Inputs["input"]
	if input == nil {
		input = map[string]any{}
	}
	// Studio saves input as {}. Use the event payload the same way condition
	// and expression nodes do, so $input.id sees the triggering record.
	// A non-object input is left alone.
	if record := nodes.CoerceMap(input); record != nil && len(record) == 0 {
		if payload := nodes.EventPayload(nc.Env); len(payload) > 0 {
			input = payload
		}
	}

	result, failed := nodes.RunScript(nc, codeJSType.ID, wrapCodeJSScript(code), input)
	if failed != nil {
		return *failed, nil
	}
	if result == nil {
		result = nodes.NormalizeValue(input)
	}
	return nodes.NodeResult{Outputs: map[string]any{"result": result}}, nil
}

// wrapCodeJSScript binds the node's input/$input/$json (the executor's "json"
// input) and returns what the script assigns to $output. A script that
// returns a value exits before that, which is what the studio placeholder does.
// The executor runs the script as a function body.
func wrapCodeJSScript(code string) string {
	return "var input = json; var $input = json; var $json = json; var $output = {};\n" + code + "\n;return $output;"
}

func init() {
	nodes.Register[CodeJSNode](codeJSType)
}
