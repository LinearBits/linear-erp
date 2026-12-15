package redislog

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// NewLoggingHook returns a redis.Hook that logs Redis operations.
func NewLoggingHook() *LoggingHook {
	return &LoggingHook{}
}

// LoggingHook implements redis.Hook to log Redis commands with cmd, duration, status, and keyspace only.
// Keys are hashed/truncated to avoid logging PII. Use AddHook on the redis.Client to enable.
type LoggingHook struct {
	// LogLevel, if non-nil, sets the level for successful Redis operation logs.
	// When nil, successful operations log at Debug (errors still log at Warn).
	LogLevel *slog.Level
}

// DialHook returns the next dial hook unchanged.
func (h *LoggingHook) DialHook(next redis.DialHook) redis.DialHook {
	return next
}

// ProcessHook wraps the next ProcessHook to log cmd, duration, and status.
func (h *LoggingHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		start := time.Now()
		err := next(ctx, cmd)
		duration := time.Since(start)

		if errors.Is(err, redis.Nil) {
			// Expected on GET/HGET/etc. when the key is absent (cache miss). Not a server failure.
			return err
		}

		// Suppress harmless errors from unsupported Redis commands (e.g., CLIENT maint_notifications
		// on older Redis versions). These are non-fatal and don't need to be logged.
		if err != nil {
			errStr := err.Error()
			if strings.Contains(errStr, "unknown subcommand") && strings.Contains(errStr, "maint_notifications") {
				logging.InfraEvent(
					ctx, slog.LevelDebug, "redis.command.unsupported",
					slog.String("cmd", cmd.Name()),
					slog.String("detail", "server does not support CLIENT maint_notifications"),
				)
				return err
			}
		}

		cmdName := cmd.Name()
		keyspace := keyspaceFromCmd(cmd)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "redis.command.failed",
				slog.String("command", cmdName),
				slog.String("keyspace", keyspace),
				slog.Int64("duration_ms", duration.Milliseconds()),
				logging.ErrorAttr(err),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
				slog.Bool(logging.FieldRetryable, true),
			)
			return err
		}

		status := "ok"
		if !logging.ShouldSampleError("redis:"+cmdName+":"+keyspace, 20) {
			return err
		}
		logging.InfraEvent(
			ctx, h.logLevel(), "redis.command.completed",
			slog.String("command", cmdName),
			slog.String("keyspace", keyspace),
			slog.Duration("duration", duration),
			slog.String("status", status),
		)
		return err
	}
}

// ProcessPipelineHook wraps the next ProcessPipelineHook to log pipeline operations.
func (h *LoggingHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		start := time.Now()
		err := next(ctx, cmds)
		duration := time.Since(start)

		if errors.Is(err, redis.Nil) {
			return err
		}

		// Suppress harmless errors from unsupported Redis commands (e.g., CLIENT maint_notifications
		// on older Redis versions). These are non-fatal and don't need to be logged.
		if err != nil {
			errStr := err.Error()
			if strings.Contains(errStr, "unknown subcommand") && strings.Contains(errStr, "maint_notifications") {
				logging.InfraEvent(
					ctx, slog.LevelDebug, "redis.command.unsupported",
					slog.String("command", "pipeline"),
					slog.String("detail", "server does not support CLIENT maint_notifications"),
				)
				return err
			}
		}

		cmdNames := make([]string, 0, len(cmds))
		for _, c := range cmds {
			cmdNames = append(cmdNames, c.Name())
		}
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "redis.pipeline.failed",
				slog.Int("cmd_count", len(cmds)),
				slog.String("cmds", strings.Join(cmdNames, ",")),
				slog.Int64("duration_ms", duration.Milliseconds()),
				logging.ErrorAttr(err),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
				slog.Bool(logging.FieldRetryable, true),
			)
			return err
		}

		status := "ok"
		if !logging.ShouldSampleError("redis:pipeline:"+strings.Join(cmdNames, ","), 20) {
			return err
		}
		logging.InfraEvent(
			ctx, h.logLevel(), "redis.pipeline.completed",
			slog.Int("cmd_count", len(cmds)),
			slog.String("cmds", strings.Join(cmdNames, ",")),
			slog.Duration("duration", duration),
			slog.String("status", status),
		)
		return err
	}
}

func (h *LoggingHook) logLevel() slog.Level {
	if h.LogLevel != nil {
		return *h.LogLevel
	}
	return slog.LevelDebug
}

// keyspaceFromCmd returns a low-cardinality keyspace hint (e.g. "entity", "list", "rl") without full key values.
func keyspaceFromCmd(cmd redis.Cmder) string {
	args := cmd.Args()
	if len(args) < 2 {
		return "unknown"
	}
	// First arg is typically the key; use coarse prefix only.
	key, ok := args[1].(string)
	if !ok {
		return "unknown"
	}
	if idx := strings.Index(key, ":"); idx > 0 {
		return key[:idx]
	}
	return "unknown"
}
