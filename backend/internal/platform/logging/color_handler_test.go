package logging

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestColorHandlerFormatsRecordsAndAttrs(t *testing.T) {
	var buf bytes.Buffer
	level := &slog.LevelVar{}
	level.Set(slog.LevelDebug)
	h := NewColorHandler(&buf, &ColorHandlerOptions{LevelVar: level, AddSource: true})
	if !h.Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("debug should be enabled")
	}
	if h.Enabled(context.Background(), slog.Level(-8)) {
		t.Fatal("trace should be disabled")
	}

	pc, _, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	rec := slog.NewRecord(time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC), slog.LevelWarn, "hello", pc)
	rec.AddAttrs(
		slog.String("plain", "value"),
		slog.String("multiline", "a\nb"),
		slog.Int64("int", 7),
		slog.Uint64("uint", 8),
		slog.Float64("float", 1.5),
		slog.Bool("truth", true),
		slog.Bool("lie", false),
		slog.Duration("dur", time.Second),
		slog.Time("at", time.Date(2026, 6, 28, 13, 14, 15, 0, time.UTC)),
		slog.Any("err", errors.New("boom")),
		slog.Attr{},
	)
	if err := h.Handle(context.Background(), rec); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"hello", "plain", "multi-line string", "boom", "color_handler_test.go"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q: %q", want, out)
		}
	}
}

func TestColorHandlerWithAttrsAndGroup(t *testing.T) {
	var buf bytes.Buffer
	base := NewColorHandler(&buf, nil)
	grouped := base.WithGroup("grp").WithAttrs([]slog.Attr{slog.String("tenant_id", "tenant-1")})
	rec := slog.NewRecord(time.Now(), slog.LevelInfo, "with attrs", 0)
	if err := grouped.Handle(context.Background(), rec); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if !strings.Contains(buf.String(), "tenant_id") || !strings.Contains(buf.String(), "with attrs") {
		t.Fatalf("attrs not rendered: %q", buf.String())
	}
}

func TestColorHandlerHelpers(t *testing.T) {
	h := NewColorHandler(&bytes.Buffer{}, nil)
	for _, tc := range []struct {
		level slog.Level
		want  string
	}{
		{slog.LevelError, colorRed},
		{slog.LevelWarn, colorYellow},
		{slog.LevelInfo, colorGreen},
		{slog.LevelDebug, colorBlue},
	} {
		if got := h.levelColor(tc.level); got != tc.want {
			t.Fatalf("levelColor(%v)=%q want %q", tc.level, got, tc.want)
		}
	}
	if got := h.formatValue(slog.StringValue("password")); !strings.Contains(got, "[redacted]") {
		t.Fatalf("sensitive value not redacted: %q", got)
	}
	if got := shortFile("/a/b/c.go"); got != "b/c.go" {
		t.Fatalf("shortFile unix=%q", got)
	}
	if got := shortFile("plain.go"); got != "plain.go" {
		t.Fatalf("shortFile plain=%q", got)
	}
}

func TestShouldUseColorForDevelopmentDisabledByEnv(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	if ShouldUseColorForDevelopment() {
		t.Fatal("NO_COLOR should disable color")
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("CI", "true")
	if ShouldUseColorForDevelopment() {
		t.Fatal("CI should disable color")
	}
}
