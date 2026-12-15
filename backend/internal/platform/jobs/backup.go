package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
)

// BackupConfig controls the periodic database backup job.
type BackupConfig struct {
	DatabaseURL   string
	BackupDir     string
	RetentionDays int
	FullInterval  time.Duration

	// Optional offsite upload (S3 / S3-compatible). Production and staging require
	// S3Bucket at config load; local disk is only a cache.
	S3Bucket          string
	S3Region          string
	S3Prefix          string
	S3Endpoint        string
	S3URLStyle        string
	S3AccessKeyID     string
	S3SecretAccessKey string
}

// StartBackupJob launches a background goroutine that performs periodic
// pg_dump backups at the configured interval. Old backups exceeding
// RetentionDays are automatically pruned. The job stops when ctx is cancelled.
// If health is non-nil, it records success or failure each run.
// db may be nil; when provided an advisory lock ensures only one replica runs per tick.
func StartBackupJob(ctx context.Context, cfg BackupConfig, db dbpkg.Pool, health *JobHealthStore) {
	if cfg.BackupDir == "" {
		cfg.BackupDir = "./backups"
	}
	if cfg.RetentionDays <= 0 {
		cfg.RetentionDays = 30
	}
	if cfg.FullInterval <= 0 {
		cfg.FullInterval = 24 * time.Hour
	}

	if _, err := exec.LookPath("pg_dump"); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "job.backup.pg_dump_missing",
			slog.String("job_key", "backup"),
			logging.ErrorAttr(err),
		)
		return
	}

	if strings.TrimSpace(cfg.S3Bucket) == "" {
		logging.InfraEvent(
			ctx, slog.LevelError, "job.backup.offsite_required",
			slog.String("job_key", "backup"),
			slog.String("error", "BACKUP_S3_BUCKET is required; refusing to keep backups only on local disk"),
		)
		return
	}

	if err := os.MkdirAll(cfg.BackupDir, 0o750); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "job.backup.mkdir_failed",
			slog.String("job_key", "backup"),
			slog.String("dir", cfg.BackupDir),
			logging.ErrorAttr(err),
		)
		return
	}

	// Per-run timeout: a pg_dump that hangs (network/disk stall) must not block
	// the backup loop forever. Bound each run to a fraction of the interval,
	// capped at 2h, so a stuck dump is killed and the next tick proceeds.
	runTimeout := cfg.FullInterval / 2
	if runTimeout <= 0 || runTimeout > 2*time.Hour {
		runTimeout = 2 * time.Hour
	}

	logging.InfraEvent(
		ctx, slog.LevelInfo, "job.backup.loop_started",
		slog.String("job_key", "backup"),
		slog.Duration("interval", cfg.FullInterval),
		slog.String("dir", cfg.BackupDir),
		slog.Int("retention_days", cfg.RetentionDays),
		slog.Duration("run_timeout", runTimeout),
	)
	// Every replica fires on the same grid; the one that takes the lock keeps
	// it past the tick, so the backup runs once.
	onAlignedTicks(ctx, cfg.FullInterval, func(fireAt time.Time) {
		holding := func(ctx context.Context, db dbpkg.Pool, jobKey string, lockKey int64, fn func(context.Context)) (bool, error) {
			return withJobLock(ctx, db, jobKey, lockKey, func(lockCtx context.Context) {
				fn(lockCtx)
				holdTickLock(lockCtx, db, fireAt, cfg.FullInterval)
			})
		}
		recoverTick(ctx, "job.backup.tick", func() {
			runBackupTick(ctx, cfg, db, health, runTimeout, holding, runBackup, pruneOldBackups)
		})
	})
	logging.InfraEvent(
		ctx, slog.LevelInfo, "job.backup.stopped",
		slog.String("job_key", "backup"),
	)
}

func runBackupTick(
	ctx context.Context,
	cfg BackupConfig,
	db dbpkg.Pool,
	health *JobHealthStore,
	runTimeout time.Duration,
	lock jobLockRunner,
	backup func(context.Context, BackupConfig, *slog.Logger) error,
	prune func(context.Context, BackupConfig, *slog.Logger),
) {
	var (
		runID   string
		started time.Time
		runErr  error
	)
	ran, lockErr := lock(ctx, db, "backup", advisoryLockKeyBackup, func(lockCtx context.Context) {
		runID = uuid.New().String()
		log := logging.L(lockCtx).With("run_id", runID, "job", "backup")
		started = time.Now()
		logging.InfraEvent(
			lockCtx, slog.LevelInfo, "job.backup.started",
			slog.String("job_key", "backup"),
			slog.String("run_id", runID),
		)
		runCtx, cancel := context.WithTimeout(lockCtx, runTimeout)
		defer cancel()
		runErr = backup(runCtx, cfg, log)
		if runErr == nil {
			prune(runCtx, cfg, log)
		}
	})
	if ran && runErr != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "job.backup.failed",
			slog.String("job_key", "backup"),
			slog.String("run_id", runID),
			logging.ErrorAttr(runErr),
			slog.Duration("duration", time.Since(started)),
		)
		observability.RecordBackgroundJobFailure("backup")
		if health != nil {
			health.RecordFailure("backup")
		}
	}
	if lockErr != nil {
		recordJobLockFailure(ctx, "backup", lockErr, health)
		return
	}
	if !ran || runErr != nil {
		return
	}
	elapsed := time.Since(started)
	logging.InfraEvent(
		ctx, slog.LevelInfo, "job.backup.completed",
		slog.String("job_key", "backup"),
		slog.String("run_id", runID),
		slog.Duration("duration", elapsed),
		slog.Int64("latency_ms", elapsed.Milliseconds()),
	)
	if health != nil {
		health.RecordSuccess("backup")
	}
}

func runBackup(ctx context.Context, cfg BackupConfig, log *slog.Logger) error {
	timestamp := time.Now().Format("20060102_150405")
	filename := filepath.Join(cfg.BackupDir, fmt.Sprintf("backup_%s.dump", timestamp))

	// The password goes to pg_dump in its environment, never on the command
	// line, where every process on the host could read it during the dump.
	connArg, connEnv, err := dbpkg.LibpqTarget(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("pg_dump target: %w", err)
	}
	args := []string{"--format=custom", fmt.Sprintf("--file=%s", filename)}
	if connArg != "" {
		args = append([]string{connArg}, args...)
	}
	// DatabaseURL is from config, not user input; pg_dump args are fixed.
	// #nosec G204 -- subprocess with config-derived URL
	cmd := exec.CommandContext(ctx, "pg_dump", args...)
	// Every tenant table is under FORCE ROW LEVEL SECURITY and no session
	// setting lifts it: the owner DSN must bypass RLS (superuser or
	// BYPASSRLS). Row security stays off, so a role that does not fails the
	// dump on the first such table instead of writing a silently empty one.
	cmd.Env = append(os.Environ(), connEnv...)
	if output, err := cmd.CombinedOutput(); err != nil {
		err = fmt.Errorf("pg_dump failed: %s: %w", strings.TrimSpace(string(output)), err)
		logging.InfraEvent(
			ctx, slog.LevelError, "job.backup.pg_dump_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "jobs.runBackup"),
			slog.String(logging.FieldFailureStep, "pg_dump"),
			slog.String("job_key", "backup"),
		)
		return err
	}

	info, err := os.Stat(filename)
	if err != nil {
		err = fmt.Errorf("stat backup file: %w", err)
		logging.InfraEvent(
			ctx, slog.LevelError, "job.backup.stat_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "jobs.runBackup"),
			slog.String(logging.FieldFailureStep, "stat"),
			slog.String("job_key", "backup"),
		)
		return err
	}

	logging.InfraEvent(
		ctx, slog.LevelInfo, "job.backup.file_written",
		slog.String("job_key", "backup"),
		slog.String("file", filename),
		slog.Int64("size_bytes", info.Size()),
	)

	if strings.TrimSpace(cfg.S3Bucket) == "" {
		return fmt.Errorf("BACKUP_S3_BUCKET is required; refusing to keep backups only on local disk")
	}
	if err := uploadBackupToS3(ctx, cfg, filename); err != nil {
		return err
	}
	return nil
}

func uploadBackupToS3(ctx context.Context, cfg BackupConfig, filename string) error {
	store, err := storage.NewS3Storage(map[string]string{
		"bucket":            cfg.S3Bucket,
		"region":            cfg.S3Region,
		"prefix":            cfg.S3Prefix,
		"endpoint":          cfg.S3Endpoint,
		"url_style":         cfg.S3URLStyle,
		"access_key_id":     cfg.S3AccessKeyID,
		"secret_access_key": cfg.S3SecretAccessKey,
	})
	if err != nil {
		err = fmt.Errorf("s3 storage init: %w", err)
		logging.InfraEvent(
			ctx, slog.LevelError, "job.backup.s3_init_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "jobs.uploadBackupToS3"),
			slog.String("job_key", "backup"),
		)
		return err
	}
	f, err := os.Open(filename)
	if err != nil {
		return fmt.Errorf("open backup for s3 upload: %w", err)
	}
	defer f.Close()

	key := filepath.Base(filename)
	if err := store.Upload(ctx, key, f, "application/octet-stream"); err != nil {
		err = fmt.Errorf("s3 upload backup: %w", err)
		logging.InfraEvent(
			ctx, slog.LevelError, "job.backup.s3_upload_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "jobs.uploadBackupToS3"),
			slog.String("job_key", "backup"),
			slog.String("file", filename),
			slog.String("bucket", cfg.S3Bucket),
		)
		return err
	}
	logging.InfraEvent(
		ctx, slog.LevelInfo, "job.backup.s3_upload_completed",
		slog.String("job_key", "backup"),
		slog.String("file", filename),
		slog.String("bucket", cfg.S3Bucket),
		slog.String("key", key),
	)
	return nil
}

func pruneOldBackups(ctx context.Context, cfg BackupConfig, log *slog.Logger) {
	cutoff := time.Now().AddDate(0, 0, -cfg.RetentionDays)

	entries, err := os.ReadDir(cfg.BackupDir)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "job.backup.prune_read_failed",
			slog.String("job_key", "backup"),
			logging.ErrorAttr(err),
		)
		return
	}

	var candidates []os.DirEntry
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "backup_") {
			candidates = append(candidates, e)
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Name() < candidates[j].Name()
	})

	pruned := 0
	for _, e := range candidates {
		info, err := e.Info()
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.backup.prune_stat_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "jobs.pruneOldBackups"),
				slog.String(logging.FieldFailureStep, "dir_entry_info"),
				slog.String("job_key", "backup"),
			)
			continue
		}
		if info.ModTime().Before(cutoff) {
			path := filepath.Join(cfg.BackupDir, e.Name())
			if err := os.Remove(path); err != nil {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "job.backup.prune_remove_failed",
					slog.String("job_key", "backup"),
					slog.String("file", path),
					logging.ErrorAttr(err),
				)
			} else {
				pruned++
			}
		}
	}

	if pruned > 0 {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.backup.prune_complete",
			slog.String("job_key", "backup"),
			slog.Int("count", pruned),
			slog.Int("retention_days", cfg.RetentionDays),
		)
	}
}
