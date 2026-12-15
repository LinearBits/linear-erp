package logging

import (
	"strings"
	"testing"
)

func TestInspect2xxJSONSemanticError_standardEnvelope(t *testing.T) {
	body := []byte(`{"error":{"code":"bad_request","message":"oops","error_code":400}}`)
	got := Inspect2xxJSONSemanticError(body)
	if got == nil || got.Standard == nil {
		t.Fatalf("expected envelope, got %+v", got)
	}
	if got.Standard.Code != "bad_request" || got.Standard.Message != "oops" {
		t.Fatalf("unexpected standard: %+v", got.Standard)
	}
	if got.Summary == "" {
		t.Fatalf("expected summary")
	}
}

func TestInspect2xxJSONSemanticError_successFalseInData(t *testing.T) {
	body := []byte(`{"data":{"success":false,"error":"nope","context":{"message":"ctx-hint"}}}`)
	got := Inspect2xxJSONSemanticError(body)
	if got == nil {
		t.Fatal("expected semantic error")
	}
	if got.Standard != nil {
		t.Fatalf("did not expect standard envelope, got %+v", got.Standard)
	}
	if got.Summary == "" {
		t.Fatalf("expected summary, got empty")
	}
	for _, needle := range []string{"success=false", "nope", "context.message=ctx-hint"} {
		if !strings.Contains(got.Summary, needle) {
			t.Fatalf("summary %q should contain %q", got.Summary, needle)
		}
	}
}

func TestInspect2xxJSONSemanticError_plainOK(t *testing.T) {
	if got := Inspect2xxJSONSemanticError([]byte(`{"data":{"ok":true}}`)); got != nil {
		t.Fatalf("expected nil, got %+v", got)
	}
}
