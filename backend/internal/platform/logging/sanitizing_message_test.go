package logging

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

// A record's message reaches the OTLP exporter through the sanitizing
// handler; an email or a secret inside it is masked like an attribute value.
func TestSanitizingHandler_MasksMessageText(t *testing.T) {
	var buf bytes.Buffer
	h := NewUntruncatedSanitizingHandler(slog.NewTextHandler(&buf, nil))
	logger := slog.New(h)
	logger.InfoContext(context.Background(), "login failed for ada.lovelace@example.com password=hunter2")
	out := buf.String()
	if strings.Contains(out, "ada.lovelace@example.com") || strings.Contains(out, "hunter2") {
		t.Fatalf("message not masked: %s", out)
	}
}

func TestMaskSensitiveValues_QuotedKeysAndAuthSchemes(t *testing.T) {
	for _, tc := range []struct{ in, leak string }{
		{`decode failed near {"email_x":1,"password":"hunter2","n":`, "hunter2"},
		{`Authorization: Basic dXNlcjpwYXNzd29yZA==`, "dXNlcjpwYXNzd29yZA=="},
		{`cookie=session-abc123`, "session-abc123"},
		{`card_number: 4111111111111111`, "4111111111111111"},
	} {
		if out := maskSensitiveValues(tc.in); strings.Contains(out, tc.leak) {
			t.Fatalf("%q leaked in %q", tc.leak, out)
		}
	}
	if out := maskSensitiveValues("stock moved: 4 units"); out != "stock moved: 4 units" {
		t.Fatalf("plain text changed: %q", out)
	}
}
