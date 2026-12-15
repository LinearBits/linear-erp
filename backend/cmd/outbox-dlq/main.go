package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func main() {
	if err := run(); err != nil {
		ctx := logging.RootContext("cmd", "outbox_dlq")
		logging.LogErrorEvent(ctx, "cmd.outbox_dlq.exit_error", err)
		os.Exit(1)
	}
}

func run() error {
	list := flag.Bool("list", false, "list unacknowledged dead-letter rows")
	replayID := flag.String("replay", "", "replay a single dead-letter row by id")
	replayAll := flag.Bool("replay-all", false, "replay all unacknowledged dead-letter rows")
	limit := flag.Int("limit", 50, "max rows for --list or --replay-all")
	flag.Parse()

	if !*list && *replayID == "" && !*replayAll {
		return fmt.Errorf("one of --list, --replay <id>, or --replay-all is required")
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logging.Configure(logging.Config{
		Level:         cfg.LogLevel,
		Service:       cfg.AppName,
		Env:           string(cfg.AppEnv),
		LocalDev:      cfg.AppEnv.IsDevelopment() && logging.ShouldUseColorForDevelopment(),
		ShrinkConsole: cfg.AppEnv.IsDevelopment() && cfg.LogDevConsoleShrink,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Dead-letter rows span tenants on tables under FORCE ROW LEVEL SECURITY,
	// and no session setting lifts it: the CLI connects as the RLS bypass role
	// (RLS_BYPASS_DATABASE_URL), or as DATABASE_URL when that role bypasses
	// RLS itself (a local superuser). Any other role would list nothing and
	// replay "not found".
	dsn := cfg.DatabaseURL
	if bypassDSN := strings.TrimSpace(cfg.RLSBypassDatabaseURL); bypassDSN != "" {
		dsn = bypassDSN
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()
	var role string
	var bypasses bool
	if err := pool.QueryRow(ctx,
		`SELECT rolname::text, rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user`,
	).Scan(&role, &bypasses); err != nil {
		return fmt.Errorf("inspect database role: %w", err)
	}
	if !bypasses {
		return fmt.Errorf("database role %q is subject to row-level security; set RLS_BYPASS_DATABASE_URL", role)
	}

	ob := outbox.NewPostgresOutbox(dbpkg.NewRLSPool(pool, dbpkg.WithBypassPool(pool)))

	if *list {
		rows, err := ob.ListDeadLetters(ctx, *limit, true)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			fmt.Println("no unacknowledged dead-letter rows")
			return nil
		}
		for _, row := range rows {
			fmt.Printf("%s\t%s\t%s\t%s\t%s\n",
				row.ID, row.EventType, row.TenantID, row.FailedAt.UTC().Format(time.RFC3339), row.FailureReason)
		}
		return nil
	}

	if *replayID != "" {
		if err := ob.ReplayDeadLetter(ctx, strings.TrimSpace(*replayID)); err != nil {
			return err
		}
		fmt.Printf("replayed dead-letter %s\n", strings.TrimSpace(*replayID))
		return nil
	}

	rows, err := ob.ListDeadLetters(ctx, *limit, true)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		fmt.Println("no unacknowledged dead-letter rows to replay")
		return nil
	}
	var replayed int
	for _, row := range rows {
		if err := ob.ReplayDeadLetter(ctx, row.ID); err != nil {
			return fmt.Errorf("replay %s: %w", row.ID, err)
		}
		replayed++
	}
	summary, _ := json.Marshal(map[string]any{"replayed": replayed})
	fmt.Println(string(summary))
	return nil
}
