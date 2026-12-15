package http

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

func execute(t *testing.T, node nodes.ExecutableNode, env nodes.Env, in map[string]any) nodes.NodeResult {
	t.Helper()
	res, err := node.Execute(nodes.NodeContext{Ctx: context.Background(), Env: env, Inputs: in})
	if err != nil {
		t.Fatalf("go error: %v", err)
	}
	return res
}

func TestHTTPTriggerNodes(t *testing.T) {
	trigger := &HTTPTriggerData{
		Method: "POST", URL: "https://erp.example/hook?x=1", Path: "/hook",
		Headers: map[string]string{"x-id": "7"}, QueryParams: map[string]string{"x": "1"},
		Body: `{"order":42}`, ContentType: "application/json; charset=utf-8",
	}
	for _, node := range []nodes.ExecutableNode{HTTPWebhookNode{}} {
		res := execute(t, node, nodes.Env{HTTPTrigger: trigger}, nil)
		body, _ := res.Outputs["body"].(map[string]any)
		headers, _ := res.Outputs["headers"].(map[string]any)
		query, _ := res.Outputs["queryParams"].(map[string]any)
		if res.Outputs["method"] != "POST" || res.Outputs["path"] != "/hook" || body["order"] != float64(42) ||
			headers["x-id"] != "7" || query["x"] != "1" {
			t.Fatalf("%T outputs = %v", node, res.Outputs)
		}

		manual := execute(t, node, nodes.Env{}, nil)
		if manual.Error != "" || manual.Outputs["method"] != "" || manual.Outputs["body"] != "" {
			t.Fatalf("%T manual run outputs = %v error=%q", node, manual.Outputs, manual.Error)
		}
	}
}

func TestHTTPMetadata(t *testing.T) {
	for _, nt := range []nodes.NodeType{httpWebhookType} {
		if _, ok := nodes.Default.Create(nt.ID); !ok {
			t.Fatalf("%s not registered", nt.ID)
		}
		if problems := nt.Lint(); len(problems) > 0 {
			t.Fatalf("%s metadata: %v", nt.ID, problems)
		}
	}
}
