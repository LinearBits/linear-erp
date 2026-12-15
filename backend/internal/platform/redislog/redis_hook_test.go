package redislog

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestLoggingHook_ProcessHook(t *testing.T) {
	h := NewLoggingHook()
	ctx := logging.RootContext("test", "redis")
	next := func(context.Context, redis.Cmder) error { return nil }
	cmd := redis.NewStringCmd(ctx, "get", "entity:foo:bar")
	ph := h.ProcessHook(next)
	if err := ph(ctx, cmd); err != nil {
		t.Fatal(err)
	}

	errNext := func(context.Context, redis.Cmder) error {
		return errors.New("unknown subcommand maint_notifications for CLIENT")
	}
	ph2 := h.ProcessHook(errNext)
	_ = ph2(ctx, cmd)

	nilNext := func(context.Context, redis.Cmder) error { return redis.Nil }
	ph3 := h.ProcessHook(nilNext)
	if err := ph3(ctx, cmd); !errors.Is(err, redis.Nil) {
		t.Fatalf("ProcessHook redis.Nil: got %v", err)
	}
}

func TestLoggingHook_ProcessPipelineHook(t *testing.T) {
	h := NewLoggingHook()
	ctx := logging.RootContext("test", "redis")
	next := func(context.Context, []redis.Cmder) error { return nil }
	cmds := []redis.Cmder{redis.NewStringCmd(ctx, "set", "k", "v")}
	ph := h.ProcessPipelineHook(next)
	if err := ph(ctx, cmds); err != nil {
		t.Fatal(err)
	}
}

func TestLoggingHook_logLevel(t *testing.T) {
	h := &LoggingHook{}
	if h.logLevel() != slog.LevelDebug {
		t.Fatalf("default log level: got %v want debug", h.logLevel())
	}
	lvl := slog.LevelInfo
	h.LogLevel = &lvl
	if h.logLevel() != slog.LevelInfo {
		t.Fatalf("explicit info: got %v", h.logLevel())
	}
}
