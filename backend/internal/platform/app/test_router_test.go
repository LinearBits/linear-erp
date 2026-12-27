package app

import (
	"context"
	"fmt"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/cluster"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// newHTTPHandlerForTest builds the production router ([buildHTTPStack]) on a
// caller-supplied pool, skipping only process infrastructure (tracing, error
// tracking, background jobs). rdb may be nil. Call the returned cleanup before
// closing the pool; the JWT manager lets tests mint access tokens.
func newHTTPHandlerForTest(pool *pgxpool.Pool, rdb *redis.Client) (http.Handler, func(context.Context), *platformauth.JWTManager, error) {
	handler, cleanup, jwtMgr, _, err := newServerForTest(pool, rdb)
	return handler, cleanup, jwtMgr, err
}

func newServerForTest(pool *pgxpool.Pool, rdb *redis.Client) (http.Handler, func(context.Context), *platformauth.JWTManager, *events.Bus, error) {
	server, err := newTestServer(pool, rdb)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return server.handler, server.cleanup, server.core.jwtMgr, server.bus, nil
}

type testServer struct {
	handler http.Handler
	cleanup func(context.Context)
	core    *applicationBootCore
	bus     *events.Bus
}

func newTestServer(pool *pgxpool.Pool, rdb *redis.Client) (*testServer, error) {
	// The first entity service of a kind stays for the whole process: a second
	// server would write through those of the first, on the pool its test closed.
	services := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(nil)
	cfg, err := platformcfg.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	cfg.FileUploadDir = os.TempDir()

	// As in production, where the modules get a pool that joins the transaction
	// of the request and refuses a second one inside it.
	served := wrapAppPool(pool, pool)
	infra := &Infra{
		DB:       pool,
		ReadDB:   pool,
		JobsDB:   pool,
		RDB:      rdb,
		DBPool:   served,
		ReadPool: served,
		JobsPool: served,
		Cache:    cache.New(rdb),
		EventBus: events.NewBus(),
		Cluster:  cluster.New(rdb, pool),
	}
	core, err := wireApplicationBootCore(cfg, infra)
	if err != nil {
		return nil, err
	}
	stack, err := buildHTTPStack(cfg, infra, core)
	if err != nil {
		return nil, err
	}
	cleanup := func(ctx context.Context) {
		stack.wsHubCancel()
		_ = stack.impersonationAuditWriter.Shutdown(ctx)
		_ = core.auditPool.Shutdown(ctx)
		// The boot sets these for the whole process, on the pool the test closes
		// next: they would refuse everything in the tests that follow.
		crud.SetDefaultRegistryForTest(services)
		platformauth.SetABACEvaluator(nil)
		platformauth.SetRolePolicyLoader(nil)
		platformauth.SetCustomRoleLoader(nil)
		platformauth.SetUserStatusChecker(nil)
		platformauth.SetPermissionAuditWriter(nil)
	}
	return &testServer{handler: stack.router, cleanup: cleanup, core: core, bus: infra.EventBus}, nil
}
