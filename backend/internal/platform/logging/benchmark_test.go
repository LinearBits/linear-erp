package logging

import (
	"context"
	"log/slog"
	"os"
	"testing"
)

func BenchmarkFromContext(b *testing.B) {
	Configure(Config{Level: "info", Service: "bench", Env: "test", BuildSHA: "sha", InstanceID: "instance"})
	ctx := context.Background()
	ctx = WithRequestID(ctx, "req-bench")
	ctx = WithTenantID(ctx, "tenant-bench")
	ctx = WithUserID(ctx, "user-bench")
	ctx = WithOperation(ctx, "repo", "list")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = L(ctx)
	}
}

func BenchmarkInfraEventWithFileSink(b *testing.B) {
	Configure(Config{
		Level:         "warn",
		Service:       "bench",
		Env:           "test",
		BuildSHA:      "sha",
		InstanceID:    "instance",
		ConsoleMode:   "silent",
		FilePath:      os.DevNull,
		FileLevel:     "warn",
		LocalDev:      false,
		ShrinkConsole: false,
		AddSource:     false,
	})

	ctx := context.Background()
	ctx = WithRequestID(ctx, "req-bench")
	ctx = WithTenantID(ctx, "tenant-bench")
	ctx = WithUserID(ctx, "user-bench")
	ctx = WithOperation(ctx, "repo", "list")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		InfraEvent(
			ctx,
			slog.LevelWarn,
			"logging.benchmark.event_with_file_sink",
			slog.String("bench_cycle", "A"),
		)
	}
}
