package logging

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
)

func TestPushStdlibLogContext_PropagatesRequestID(t *testing.T) {
	var buf bytes.Buffer
	h := NewContextAttrsHandler(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	bridge := newStdlibLogBridge(h)

	ctx := WithRequestID(context.Background(), "req-stdlib-1")
	restore := PushStdlibLogContext(ctx)
	defer restore()

	_, _ = bridge.Write([]byte("stdlib diagnostic line\n"))

	out := buf.String()
	if !bytes.Contains(buf.Bytes(), []byte(`req-stdlib-1`)) {
		t.Fatalf("expected request_id in stdlib bridge output, got %q", out)
	}
}
