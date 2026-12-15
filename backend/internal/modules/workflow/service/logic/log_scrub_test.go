package logic

import "testing"

func TestScrubExecutionTrace_RedactsSecrets(t *testing.T) {
	out := ScrubExecutionTrace(map[string]any{
		"step": "fetch",
		"headers": map[string]any{
			"authorization": "Bearer secret-token",
		},
	})
	headers, _ := out["headers"].(map[string]any)
	if headers["authorization"] != "[REDACTED]" {
		t.Fatalf("expected redacted header, got %v", headers["authorization"])
	}
}
