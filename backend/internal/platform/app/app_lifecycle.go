package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// resourceCloseTimeout bounds everything after the HTTP drain: job stop,
// module shutdown, the infra closers and the DB pools.
func (a *Application) resourceCloseBudget() time.Duration {
	if a != nil && a.cfg.ShutdownTimeout > 0 {
		return a.cfg.ShutdownTimeout
	}
	return 30 * time.Second
}

// runBounded runs fn and returns its error, or ctx.Err() when ctx ends first.
// A step that ignores its context (or blocks in a call that takes none, like
// pgxpool.Close) can then never hold shutdown past its budget; the goroutine
// is abandoned to process exit.
func runBounded(ctx context.Context, fn func(context.Context) error) error {
	done := make(chan error, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- fmt.Errorf("panic: %v", p)
			}
		}()
		done <- fn(ctx)
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		select {
		case err := <-done:
			return err
		default:
			return ctx.Err()
		}
	}
}

func (a *Application) closeStep(ctx context.Context, name string, fn func(context.Context) error) {
	shutdownCtx := logging.WithOperation(ctx, "server", "shutdown")
	start := time.Now()
	logging.InfraEvent(shutdownCtx, slog.LevelInfo, "server.resource.closing", slog.String("resource", name))
	if err := runBounded(ctx, fn); err != nil {
		logging.InfraEvent(
			shutdownCtx, slog.LevelWarn, "server.resource.close_failed",
			slog.String("resource", name),
			logging.ErrorAttr(err),
			slog.String("elapsed", time.Since(start).String()),
		)
		return
	}
	logging.InfraEvent(
		shutdownCtx, slog.LevelInfo, "server.resource.closed",
		slog.String("resource", name),
		slog.String("elapsed", time.Since(start).String()),
	)
}

// closeResources stops the background jobs, shuts down the domain modules,
// runs the infra closers in order and closes the database pools last. Every
// step is bounded by ctx.
func (a *Application) closeResources(ctx context.Context) {
	// Stop background jobs before module shutdown so supervised workers do not
	// mistake an intentional module stop for a crash and restart during teardown.
	if a.jobRunner != nil {
		a.closeStep(ctx, "background-jobs", a.jobRunner.Stop)
	}

	// Modules implementing pluginkit.Shutdowner flush queues while the DB pool,
	// Redis and infra closers are still live.
	a.moduleRegistry.shutdownModules(ctx)

	for _, c := range a.closers {
		a.closeStep(ctx, c.name, c.fn)
	}

	a.closeStep(ctx, "database-pools", func(context.Context) error {
		if a.bypassDB != nil && a.ownsBypassDB {
			a.bypassDB.Close()
		}
		if a.db == nil || !a.ownsDBPools {
			return nil
		}
		a.db.Close()
		if a.readDB != nil && a.readDB != a.db {
			a.readDB.Close()
		}
		if a.jobsDB != nil && a.jobsDB != a.db {
			a.jobsDB.Close()
		}
		return nil
	})
}

// Start begins serving HTTP traffic and blocks until ctx is cancelled (e.g.
// SIGINT/SIGTERM), then shuts down gracefully (see [Application.shutdown]).
func (a *Application) Start(ctx context.Context) error {
	errCh := make(chan error, 1)
	safe.Go(ctx, "erp.http_server.listen", func(context.Context) {
		listenCtx := logging.RootContext("server", "http")
		logging.InfraEvent(
			listenCtx, slog.LevelInfo, "server.http.listening",
			slog.String("addr", a.httpServer.Addr),
			slog.String("env", string(a.cfg.AppEnv)),
		)
		var err error
		if a.mtlsCertFile != "" && a.mtlsKeyFile != "" {
			err = a.httpServer.ListenAndServeTLS(a.mtlsCertFile, a.mtlsKeyFile)
		} else {
			err = a.httpServer.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	})

	select {
	case <-ctx.Done():
		return a.shutdown()
	case err := <-errCh:
		observability.ReportError(
			logging.RootContext("server", "http"),
			err,
			map[string]string{"event": "server.http.serve_failed"},
		)
		cleanupCtx, cleanupCancel := context.WithTimeout(logging.RootContext("server", "resource_cleanup_after_serve_error"), a.resourceCloseBudget())
		defer cleanupCancel()
		a.closeResources(cleanupCtx)
		return fmt.Errorf("listen and serve: %w", err)
	}
}

// shutdown first makes /readyz fail and waits SHUTDOWN_READINESS_DELAY_SECONDS
// so the proxy stops routing new requests here, and closes WebSockets (which
// the HTTP drain does not). It then stops accepting connections and drains
// in-flight requests within SHUTDOWN_TIMEOUT_SECONDS; connections still open
// after that are closed hard.
// Resources are released afterwards within resourceCloseTimeout even when the
// drain timed out, so jobs, Redis and the DB pools are never left running.
func (a *Application) shutdown() error {
	shutdownStart := time.Now()
	sdCtx := logging.RootContext("server", "shutdown")
	logging.InfraEvent(
		sdCtx, slog.LevelInfo, "server.shutdown.started",
		slog.Duration("http_drain_timeout", a.cfg.ShutdownTimeout),
	)
	if a.draining != nil {
		a.draining.Store(true)
	}
	if a.wsHubCancel != nil {
		a.wsHubCancel()
	}
	if a.cfg.ShutdownReadinessDelay > 0 {
		halt, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		timer := time.NewTimer(a.cfg.ShutdownReadinessDelay)
		select {
		case <-halt.Done():
			timer.Stop()
		case <-timer.C:
		}
		stop()
	}
	drainCtx, drainCancel := context.WithTimeout(logging.RootContext("server", "http_shutdown"), a.cfg.ShutdownTimeout)
	defer drainCancel()

	drainErr := a.httpServer.Shutdown(drainCtx)
	if drainErr != nil {
		logging.InfraEvent(
			sdCtx, slog.LevelWarn, "server.http.drain_incomplete",
			logging.ErrorAttr(drainErr),
			slog.String("elapsed", time.Since(shutdownStart).String()),
		)
		if closeErr := a.httpServer.Close(); closeErr != nil {
			drainErr = errors.Join(drainErr, closeErr)
		}
		drainErr = fmt.Errorf("drain http server: %w", drainErr)
	} else {
		logging.InfraEvent(
			sdCtx, slog.LevelInfo, "server.http.drained",
			slog.String("elapsed", time.Since(shutdownStart).String()),
		)
	}

	resourceCtx, resourceCancel := context.WithTimeout(logging.RootContext("server", "resource_close"), a.resourceCloseBudget())
	defer resourceCancel()
	a.closeResources(resourceCtx)

	logging.InfraEvent(
		sdCtx, slog.LevelInfo, "server.shutdown.completed",
		slog.String("total_elapsed", time.Since(shutdownStart).String()),
		slog.Bool("drained", drainErr == nil),
	)
	return drainErr
}

// resolveTenantResolver returns the host-to-tenant lookup; the router cannot
// scope requests without it, so a missing system capability fails boot. The
// lookup itself resolves CapSystemLookup per call.
func resolveTenantResolver(reg pluginkit.ServiceRegistry) (platformhttp.TenantResolver, error) {
	if !reg.Has(plugincaps.CapSystemLookup) {
		return nil, fmt.Errorf("tenant resolver: capability %q not registered", plugincaps.CapSystemLookup)
	}
	return pluginkit.SystemLookupFromRegistry(reg), nil
}
