package core

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMergeExecuteParams_EntityContext(t *testing.T) {
	params := mergeExecuteParams(executeRequest{
		Parameters: map[string]any{"qty": 2},
		EntityType: " Invoice ",
		EntityID:   " inv-1 ",
	})
	if params["entity_type"] != "Invoice" || params["entityId"] != "inv-1" {
		t.Fatalf("unexpected params: %#v", params)
	}
	if params["qty"] != 2 {
		t.Fatalf("expected original parameters preserved")
	}
}

func TestMergeExecuteParams_EmptyReturnsNil(t *testing.T) {
	if got := mergeExecuteParams(executeRequest{}); got != nil {
		t.Fatalf("expected nil, got %#v", got)
	}
}

func TestDecodeExecuteParams(t *testing.T) {
	t.Run("valid body", func(t *testing.T) {
		r := httptest.NewRequest("POST", "/", strings.NewReader(`{"parameters":{"x":1},"entityType":"Order","entityId":"o-1"}`))
		params, err := decodeExecuteParams(r)
		if err != nil || params["entity_type"] != "Order" || params["entityId"] != "o-1" {
			t.Fatalf("err=%v params=%#v", err, params)
		}
	})

	t.Run("empty body", func(t *testing.T) {
		r := httptest.NewRequest("POST", "/", nil)
		r.Body = io.NopCloser(strings.NewReader(""))
		params, err := decodeExecuteParams(r)
		if err != nil || params != nil {
			t.Fatalf("err=%v params=%#v", err, params)
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		r := httptest.NewRequest("POST", "/", strings.NewReader(`{`))
		if _, err := decodeExecuteParams(r); err == nil {
			t.Fatal("expected decode error")
		}
	})
}

func TestIsSafeWorkflowHeader(t *testing.T) {
	tests := []struct {
		name   string
		header string
		safe   bool
	}{
		{"custom header", "X-Workflow-Run-Id", true},
		{"blocked set-cookie", "Set-Cookie", false},
		{"case insensitive block", "set-cookie", false},
		{"crlf injection", "X-Evil\r\nInject", false},
		{"empty", "", false},
	}
	for _, tc := range tests {
		if got := isSafeWorkflowHeader(tc.header); got != tc.safe {
			t.Errorf("%s: isSafeWorkflowHeader(%q) = %v, want %v", tc.name, tc.header, got, tc.safe)
		}
	}
}

// cov-workflow-handlers: invalid execute payloads fail closed at decode time.
func TestDecodeExecuteParams_InvalidPayloads(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "invalid json", body: `{`},
		{name: "wrong type parameters", body: `{"parameters":"not-an-object"}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
			if _, err := decodeExecuteParams(r); err == nil {
				t.Fatal("expected decode error")
			}
		})
	}
}
