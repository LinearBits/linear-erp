package repository

import (
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestMarshalNodeExecutionsScrubbed(t *testing.T) {
	raw, err := marshalNodeExecutionsScrubbed([]wftypes.NodeExecution{{
		NodeID: "n1",
		Inputs: map[string]any{
			"apiKey": "tvly-secret", "password": "hunter2", "botToken": "123:abc",
			"headers":   map[string]any{"Authorization": "Bearer sk_live"},
			"maxTokens": 256, "url": "https://example.com",
		},
		Outputs: map[string]any{"body": "ok"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	for _, leaked := range []string{"tvly-secret", "hunter2", "123:abc", "sk_live"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("persisted %q: %s", leaked, out)
		}
	}
	for _, kept := range []string{`"maxTokens":256`, "https://example.com", `"body":"ok"`} {
		if !strings.Contains(out, kept) {
			t.Fatalf("lost %q: %s", kept, out)
		}
	}
}

func TestMarshalNodeExecutionsScrubbed_OutputsAndErrors(t *testing.T) {
	raw, err := marshalNodeExecutionsScrubbed([]wftypes.NodeExecution{{
		NodeID:  "fetch",
		Inputs:  map[string]any{"headers": `{"X-Api-Key":"in-secret"}`, "id": 9007199254740993},
		Outputs: map[string]any{"body": map[string]any{"access_token": "out-secret"}, "error": `Get "https://x.io/?api_key=err-secret": timeout`},
		Error:   `Post "https://x.io/hook?token=err2-secret": EOF`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	for _, leaked := range []string{"in-secret", "out-secret", "err-secret", "err2-secret"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("persisted %q: %s", leaked, out)
		}
	}
	if !strings.Contains(out, "9007199254740993") {
		t.Fatalf("large integer lost precision: %s", out)
	}
}
