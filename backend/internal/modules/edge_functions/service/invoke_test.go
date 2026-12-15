package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/edge_functions/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/scripting"
)

// publishedFunctions lists one published function whatever the filters.
type publishedFunctions struct {
	crud.Service
	script string
}

func (p publishedFunctions) List(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return []map[string]any{{"id": "fn-1", "name": "calc", "active": true, "script_body": p.script}}, 1, nil
}

func invoke(t *testing.T, script string, payload any) *types.InvokeFunctionResponse {
	t.Helper()
	s := &defaultService{Service: publishedFunctions{script: script}, exec: scripting.NewJSExecutor()}
	out, err := s.InvokeFunction(context.Background(), types.InvokeFunctionRequest{Name: "calc", Payload: payload})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if out.Error != "" {
		t.Fatalf("script error: %s", out.Error)
	}
	return out
}

// The studio's starters define handle(input) and return nothing at the top
// level: the payload goes to handle and its result is the function's result.
func TestInvokeFunction_CallsTheHandleEntryPoint(t *testing.T) {
	out := invoke(t, "function handle(input) {\n  return { doubled: input.amount * 2 };\n} // trailing comment", map[string]any{"amount": 21})
	result, _ := out.Result.(map[string]any)
	if result == nil || fmt.Sprint(result["doubled"]) != "42" {
		t.Fatalf("result = %#v, want doubled=42", out.Result)
	}
}

// A script that returns its result itself keeps doing so, even when it also
// declares a function named handle.
func TestInvokeFunction_ATopLevelReturnWins(t *testing.T) {
	out := invoke(t, "function handle() { return 'handle'; }\nreturn json.who;", map[string]any{"who": "script"})
	if out.Result != "script" {
		t.Fatalf("result = %#v, want the script's own return", out.Result)
	}
}
