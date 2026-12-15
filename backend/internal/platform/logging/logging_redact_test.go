package logging

import (
	"strings"
	"sync"
	"testing"
)

func TestRedactString_PreservesDiagnosticEmailColumnMessage(t *testing.T) {
	msg := "failed to insert user record because email column is null"
	if got := RedactString(msg); got != msg {
		t.Fatalf("expected message preserved, got %q", got)
	}
}

func TestRedactString_MasksTokenAssignment(t *testing.T) {
	msg := "upstream rejected token=abc123-secret"
	got := RedactString(msg)
	if got == msg {
		t.Fatal("expected token value masked")
	}
	if got != "upstream rejected token=[redacted]" {
		t.Fatalf("unexpected mask result: %q", got)
	}
}

func TestRedactString_MasksEmailInText(t *testing.T) {
	got := RedactString("contact user@example.com for help")
	if got == "contact user@example.com for help" {
		t.Fatal("expected email masked")
	}
	if got != "contact u**r@example.com for help" {
		t.Fatalf("unexpected email mask: %q", got)
	}
}

func TestRedactString_MasksBearerAndJWT(t *testing.T) {
	got := RedactString("auth failed Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.sig")
	if strings.Contains(got, "eyJ") {
		t.Fatalf("expected JWT redacted, got %q", got)
	}
	if !strings.Contains(got, "Bearer [redacted]") {
		t.Fatalf("expected bearer redacted, got %q", got)
	}
}

func TestRedactString_MasksPhoneNumber(t *testing.T) {
	got := RedactString("SMS delivery failed for +1-555-123-4567")
	if got == "+1-555-123-4567" {
		t.Fatal("expected phone masked")
	}
	if !strings.Contains(got, "[redacted]") {
		t.Fatalf("expected phone redacted, got %q", got)
	}
}

func TestRedactString_SkipsJSONUnmarshalForNonJSON(t *testing.T) {
	msg := "{not valid json at all"
	got := RedactString(msg)
	if got != msg {
		t.Fatalf("expected plain brace-prefixed string preserved, got %q", got)
	}
}

func TestRedactString_TruncatesLongValues(t *testing.T) {
	t.Setenv("LOG_MAX_ATTR_LENGTH", "32")
	t.Cleanup(func() {
		t.Setenv("LOG_MAX_ATTR_LENGTH", "")
		logMaxAttrLengthOnce = sync.Once{}
		logMaxAttrLength = defaultLogMaxAttrLength
	})
	logMaxAttrLengthOnce = sync.Once{}

	long := strings.Repeat("x", 64)
	got := RedactString(long)
	if len(got) <= 32 {
		t.Fatalf("expected truncation marker, got len=%d %q", len(got), got)
	}
	if !strings.HasSuffix(got, "...[truncated]") {
		t.Fatalf("expected truncation suffix, got %q", got)
	}
}

func TestIsSensitiveKey_NewTokens(t *testing.T) {
	for _, key := range []string{"phone_number", "client_secret", "mfa_token", "user_phone_number"} {
		if !IsSensitiveKey(key) {
			t.Fatalf("expected %q to be sensitive", key)
		}
	}
}

func TestLooksLikeJSONObject(t *testing.T) {
	if !looksLikeJSONObject(`{"a":1}`) {
		t.Fatal("expected JSON object probe true")
	}
	if looksLikeJSONObject("{bareword}") {
		t.Fatal("expected bareword object probe false")
	}
}

func TestInferStdlibLogLevel(t *testing.T) {
	cases := []struct {
		msg  string
		want string
	}{
		{"WARN: connection pool saturated", "WARN"},
		{"ERROR: dial failed", "ERROR"},
		{"FATAL: cannot bind port", "ERROR"},
		{"plain status message", "INFO"},
	}
	for _, tc := range cases {
		level := inferStdlibLogLevel(tc.msg)
		if level.String() != tc.want {
			t.Fatalf("inferStdlibLogLevel(%q) = %s, want %s", tc.msg, level, tc.want)
		}
	}
}
