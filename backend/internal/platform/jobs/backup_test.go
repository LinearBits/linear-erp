package jobs

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStartBackupJob_NoPgDump(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// When pg_dump is missing, job logs and returns without blocking.
	StartBackupJob(ctx, BackupConfig{DatabaseURL: "postgres://x"}, nil, nil)
}

func TestStartBackupJob_RequiresOffsiteBucket(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "pg_dump")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	StartBackupJob(ctx, BackupConfig{DatabaseURL: "postgres://x", BackupDir: t.TempDir()}, nil, nil)
}

func TestRunBackupTick_UnlockFailureDoesNotPublishCompletion(t *testing.T) {
	ctx, events := newJobEventTestContext()
	health := NewJobHealthStore()
	runBackupTick(
		ctx,
		BackupConfig{},
		nil,
		health,
		time.Minute,
		unlockFailingJobLock(errors.New("unlock failed")),
		func(context.Context, BackupConfig, *slog.Logger) error { return nil },
		func(context.Context, BackupConfig, *slog.Logger) {},
	)

	if events.has("job.backup.completed") {
		t.Fatal("backup completion was published before advisory unlock succeeded")
	}
	if got := health.Statuses()["backup"]; got != "recent_failure" {
		t.Fatalf("health status = %q, want recent_failure", got)
	}
}
