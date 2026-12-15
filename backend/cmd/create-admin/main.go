// Command create-admin creates or updates the platform operator login from
// PLATFORM_USERNAME and PLATFORM_PASSWORD (the same upsert the seed runs).
// Workspaces and their owners are created through signup, not here.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/seed"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func main() {
	if err := run(); err != nil {
		ctx := logging.RootContext("cmd", "create_admin")
		logging.InfraEvent(
			ctx, slog.LevelError, "cmd.create_admin.exit_error",
			logging.ErrorAttr(err),
		)
		os.Exit(1)
	}
}

func run() error {
	creds, err := seed.ResolvePlatformOperatorCredentials()
	if err != nil {
		return err
	}
	if creds.Email == "" {
		return fmt.Errorf("PLATFORM_USERNAME and PLATFORM_PASSWORD are required")
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logging.Configure(logging.Config{
		Level:      cfg.LogLevel,
		Service:    cfg.AppName,
		Env:        string(cfg.AppEnv),
		BuildSHA:   os.Getenv("BUILD_SHA"),
		InstanceID: os.Getenv("INSTANCE_ID"),
		LocalDev:   cfg.AppEnv.IsDevelopment() && logging.ShouldUseColorForDevelopment(),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := pgxpool.New(ctx, cfg.OwnerDSN())
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer db.Close()

	return seed.EnsurePlatformOperator(ctx, db)
}
