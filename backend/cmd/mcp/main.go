package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/config"

	"github.com/jackc/pgx/v5/pgxpool"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func configureMCPLogging() {
	level := strings.TrimSpace(os.Getenv("APP_LOG_LEVEL"))
	if level == "" {
		level = "info"
	}
	env := config.ProcessEnv()
	service := strings.TrimSpace(os.Getenv("APP_NAME"))
	if service == "" {
		service = "linearbits-postgres-mcp"
	}
	consoleMode := strings.TrimSpace(os.Getenv("LOG_CONSOLE_MODE"))
	if consoleMode == "" || consoleMode != "silent" {
		// Keep stdout reserved for JSON-RPC protocol traffic.
		consoleMode = "silent"
	}

	filePath := strings.TrimSpace(os.Getenv("LOG_FILE_PATH"))
	if filePath == "" {
		if runtime.GOOS == "windows" {
			filePath = "NUL"
		} else {
			filePath = "/dev/stderr"
		}
	}

	isDev := env.IsDevelopment()
	shrinkConsole := strings.EqualFold(strings.TrimSpace(os.Getenv("LOG_DEV_CONSOLE_SHRINK")), "1") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("LOG_DEV_CONSOLE_SHRINK")), "true")

	logging.Configure(logging.Config{
		Level:         level,
		Service:       service,
		Env:           string(env),
		BuildSHA:      os.Getenv("BUILD_SHA"),
		InstanceID:    os.Getenv("INSTANCE_ID"),
		LocalDev:      isDev && logging.ShouldUseColorForDevelopment(),
		ShrinkConsole: isDev && shrinkConsole,
		AddSource:     isDev || strings.EqualFold(level, "debug"),
		ConsoleMode:   consoleMode,
		FilePath:      filePath,
		FileLevel:     strings.TrimSpace(os.Getenv("LOG_FILE_LEVEL")),
	})
}

func main() {
	configureMCPLogging()
	baseCtx := logging.WithOperation(context.Background(), "cmd", "mcp")
	logging.InfraEvent(baseCtx, slog.LevelInfo, "cmd.mcp.starting")

	cfg, err := config.Load()
	if err != nil {
		logging.InfraEvent(baseCtx, slog.LevelError, "cmd.mcp.config_load_failed", logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "cmd.mcp.main.config"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindFatal)),
		)
		os.Exit(1)
	}
	logging.InfraEvent(baseCtx, slog.LevelInfo, "cmd.mcp.database_url_ready", slog.String("database_url", sanitizeURL(cfg.DatabaseURL)))

	ctx, cancel := context.WithCancel(baseCtx)
	defer cancel()
	defer logging.InfraEvent(ctx, slog.LevelInfo, "cmd.mcp.shutdown_completed")

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	safe.GoFunc("cmd.mcp.signal_listener", func() {
		sig := <-sigChan
		logging.InfraEvent(ctx, slog.LevelInfo, "cmd.mcp.signal_received",
			slog.String(logging.FieldFailureLocation, "cmd.mcp.main.signal"),
			slog.String("signal", sig.String()),
		)
		cancel()
	})

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "cmd.mcp.dbpool_parse_failed", logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "cmd.mcp.main.config"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindFatal)),
		)
		os.Exit(1)
	}

	// Make pool size light for local IDE tooling
	poolCfg.MaxConns = 3
	poolCfg.MinConns = 1
	if poolCfg.ConnConfig.RuntimeParams == nil {
		poolCfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	dbpkg.ApplyDefaultRuntimeParams(poolCfg.ConnConfig.RuntimeParams, 0) // 0 = use default (30 s)

	dbPool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "cmd.mcp.db_connection_failed", logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "cmd.mcp.main.connect"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindFatal)),
		)
		os.Exit(1)
	}
	defer dbPool.Close()

	// Verify connection
	if err := dbPool.Ping(ctx); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "cmd.mcp.db_ping_failed", logging.ErrorAttr(err),
			slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
			slog.String(logging.FieldFailureLocation, "cmd.mcp.main.connect"),
		)
	} else {
		logging.InfraEvent(ctx, slog.LevelInfo, "cmd.mcp.db_connected")
	}

	// Stdin is read on its own goroutine: a read cannot be interrupted, and a
	// signal must end the process even while the client is idle.
	requests := make(chan JSONRPCRequest)
	safe.GoFunc("cmd.mcp.stdin_reader", func() {
		defer close(requests)
		decoder := json.NewDecoder(bufio.NewReader(os.Stdin))
		for {
			var req JSONRPCRequest
			if err := decoder.Decode(&req); err != nil {
				if err == io.EOF {
					logging.InfraEvent(ctx, slog.LevelInfo, "cmd.mcp.stdin_eof",
						slog.String(logging.FieldFailureLocation, "cmd.mcp.main.loop"),
					)
					return
				}
				// The decoder returns the same error on every later call, so a
				// malformed or cut-off message ends the session.
				logging.InfraEvent(ctx, slog.LevelWarn, "cmd.mcp.request_decode_failed", logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "cmd.mcp.main.loop"),
				)
				return
			}
			select {
			case requests <- req:
			case <-ctx.Done():
				return
			}
		}
	})

	for {
		select {
		case <-ctx.Done():
			logging.InfraEvent(ctx, slog.LevelWarn, "cmd.mcp.context_cancelled",
				slog.String(logging.FieldFailureLocation, "cmd.mcp.main.loop"),
			)
			return
		case req, ok := <-requests:
			if !ok {
				return
			}
			handleRequest(ctx, dbPool, req)
		}
	}
}
