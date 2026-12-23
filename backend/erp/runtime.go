// Package erp exposes the in-process Linear ERP backend runtime, migration
// helpers, and Pad-to-ERP identity bridge to the host Linear Pad server while
// keeping ERP's internal packages encapsulated behind Go's internal/ boundary.
package erp

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-bits/shared/clientip"
	"github.com/LinearBits/linear-bits/shared/erpcontract"
	"github.com/LinearBits/linear-bits/shared/migrate"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	trainingservice "github.com/LinearBits/linear-erp/internal/modules/training/service"
	erpapp "github.com/LinearBits/linear-erp/internal/platform/app"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/suites"
	_ "github.com/LinearBits/linear-erp/internal/suites/profile"
)

// Options, DomainModuleInfo, and RuntimeStatus are aliased to shared/erpcontract.
type (
	Options          = erpcontract.Options
	DomainModuleInfo = erpcontract.DomainModuleInfo
	RuntimeStatus    = erpcontract.RuntimeStatus
)

// databaseModeShared is the only database mode: the ERP runs on Linear Pad's
// database.
const databaseModeShared = "shared"

// Runtime owns a running in-process Linear ERP Application mounted inside
// Linear Pad.
type Runtime struct {
	app                *erpapp.Application
	migrations         *migrate.Runner
	padSessionResolver PadSessionResolver
	sessionCache       *sessionClaimsCache
	unregisterRBAC     func()
	appBaseDomain      string
	maxOwnedWorkspaces int

	trainingOnce sync.Once
	training     *trainingservice.Service
}

// Open boots the in-process Linear ERP runtime. The host has migrated the
// database (the ERP schema is part of its migration tree); when
// opts.ReconcileSuites is set the suite layout is reconciled before pools and
// modules start.
func Open(ctx context.Context, opts Options) (*Runtime, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cfg, err := platformcfg.LoadEmbedded(platformcfg.EmbeddedOptions{
		AppEnv:           opts.AppEnv,
		HTTPPort:         opts.HTTPPort,
		DatabaseURL:      opts.DatabaseURL,
		OwnerDatabaseURL: opts.OwnerDatabaseURL,
		Migrations:       opts.Migrations,
		AllowedOrigins:   opts.AllowedOrigins,
		APIDocsEnabled:   opts.APIDocsEnabled,
		AppURL:           opts.AppURL,
	})
	if err != nil {
		return nil, fmt.Errorf("erp config: %w", err)
	}

	if opts.ReconcileSuites {
		ownerDSN := strings.TrimSpace(cfg.OwnerDatabaseURL)
		if ownerDSN == "" {
			ownerDSN = cfg.DatabaseURL
		}
		if err := ReconcileSuiteSchemas(ctx, ownerDSN); err != nil {
			return nil, err
		}
		// The tenant role and the RLS bypass role get the same DML; the bypass
		// role's only extra power is its BYPASSRLS attribute.
		for _, runtimeDSN := range []string{cfg.DatabaseURL, cfg.RLSBypassDatabaseURL} {
			if err := grantRuntimeSchemaDMLFromOwner(ctx, ownerDSN, runtimeDSN); err != nil {
				return nil, fmt.Errorf("erp grant runtime privileges: %w", err)
			}
		}
	}

	rt := &Runtime{
		padSessionResolver: opts.PadSessionResolver,
		sessionCache:       newSessionClaimsCache(),
		appBaseDomain:      strings.TrimSpace(strings.ToLower(cfg.AppBaseDomain)),
		maxOwnedWorkspaces: cfg.MaxOwnedWorkspaces,
	}
	rt.unregisterRBAC = platformauth.AddRBACInvalidationListener(func(ctx context.Context, _ string) {
		if tenantID := tenant.FromContext(ctx).TenantID; tenantID != "" {
			rt.sessionCache.forgetTenant(tenantID)
			return
		}
		rt.sessionCache.forgetAll()
	})

	var eventHook func(ctx context.Context, ev events.Event)
	if opts.DomainEventHook != nil {
		hook := opts.DomainEventHook
		eventHook = func(ctx context.Context, ev events.Event) {
			hook(ctx, string(ev.Type), ev.TenantID, ev.CompanyID, ev.EntityID)
		}
	}

	application, err := erpapp.NewEmbeddedWithDeps(ctx, cfg, erpapp.EmbeddedDeps{
		SharedDBPool:       opts.SharedDBPool,
		SessionResolver:    rt.resolveRequestSessionClaims,
		ExternalMailSender: opts.ExternalMailSender,
		ExternalFileMailer: hostFileMailer(opts.ExternalFileMailer),
		DomainEventHook:    eventHook,
		ErrorReporter:      observability.HostReporter{Error: opts.ReportError, Panic: opts.ReportPanic},
	})
	if err != nil {
		if rt.unregisterRBAC != nil {
			rt.unregisterRBAC()
		}
		return nil, err
	}
	rt.app = application
	if tree := cfg.MigrationTree(); tree != nil {
		rt.migrations = migrate.Tree(tree)
	}
	return rt, nil
}

// hostFileMailer sends ERP's emails with files through the host's mail service.
func hostFileMailer(send func(context.Context, erpcontract.MailWithFiles) error) platformemail.ExternalFilesFunc {
	if send == nil {
		return nil
	}
	return func(ctx context.Context, message platformemail.Message) error {
		mail := erpcontract.MailWithFiles{
			To: strings.Join(message.To, ","), Subject: message.Subject, HTML: message.HTML, IdempotencyKey: message.IdempotencyKey,
		}
		for _, file := range message.Attachments {
			mail.Files = append(mail.Files, erpcontract.MailFile{Name: file.Filename, ContentType: file.ContentType, Content: file.Content})
		}
		return send(ctx, mail)
	}
}

func grantRuntimeSchemaDMLFromOwner(ctx context.Context, ownerDSN, runtimeDSN string) error {
	ownerDSN = strings.TrimSpace(ownerDSN)
	runtimeDSN = strings.TrimSpace(runtimeDSN)
	if ownerDSN == "" || runtimeDSN == "" || ownerDSN == runtimeDSN {
		return nil
	}
	ownerCfg, err := pgxpool.ParseConfig(ownerDSN)
	if err != nil {
		return err
	}
	runtimeCfg, err := pgxpool.ParseConfig(runtimeDSN)
	if err != nil {
		return err
	}
	runtimeRole := strings.TrimSpace(runtimeCfg.ConnConfig.User)
	ownerRole := strings.TrimSpace(ownerCfg.ConnConfig.User)
	if runtimeRole == "" || runtimeRole == ownerRole {
		return nil
	}
	ownerPool, err := pgxpool.NewWithConfig(ctx, ownerCfg)
	if err != nil {
		return err
	}
	defer ownerPool.Close()

	rows, err := ownerPool.Query(ctx, `
		SELECT nspname FROM pg_namespace
		WHERE nspname NOT LIKE 'pg_%' AND nspname <> 'information_schema'
		  AND nspname !~ '^(legacy_|cutover($|_))'
		ORDER BY nspname`)
	if err != nil {
		return err
	}
	var schemas []string
	for rows.Next() {
		var ns string
		if err := rows.Scan(&ns); err != nil {
			rows.Close()
			return err
		}
		schemas = append(schemas, ns)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	roleIdent := pgx.Identifier{runtimeRole}.Sanitize()
	ownerIdent := pgx.Identifier{ownerRole}.Sanitize()
	for _, ns := range schemas {
		schemaIdent := pgx.Identifier{ns}.Sanitize()
		defaults := "ALTER DEFAULT PRIVILEGES FOR ROLE " + ownerIdent + " IN SCHEMA " + schemaIdent
		for _, stmt := range []string{
			"GRANT USAGE ON SCHEMA " + schemaIdent + " TO " + roleIdent,
			"GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA " + schemaIdent + " TO " + roleIdent,
			"GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA " + schemaIdent + " TO " + roleIdent,
			"GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA " + schemaIdent + " TO " + roleIdent,
			defaults + " GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO " + roleIdent,
			defaults + " GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO " + roleIdent,
			defaults + " GRANT EXECUTE ON FUNCTIONS TO " + roleIdent,
		} {
			if _, err := ownerPool.Exec(ctx, stmt); err != nil {
				return err
			}
		}
	}
	return nil
}

// Handler returns the ERP chi HTTP router serving /api/v1/*, /api/platform/*,
// /openapi.json, /docs, /workerz, and /startupz, wrapped so embedded requests
// inherit Pad's edge-verified client IP resolution.
func (r *Runtime) Handler() http.Handler {
	if r == nil || r.app == nil {
		return nil
	}
	router := r.app.Router()
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if ip := clientip.From(req); ip != "" {
			req = req.WithContext(platformhttp.WithResolvedClientIP(req.Context(), ip))
		}
		router.ServeHTTP(w, req)
	})
}

// PublishExternalEvent delivers a domain event originating from Linear Pad
// (for example "pad.course.completed" or "pad.account.created") onto the ERP
// domain event bus so ERP modules and workflows can react to Pad activity.
func (r *Runtime) PublishExternalEvent(ctx context.Context, eventType, actorID, entityID string, payload map[string]any) {
	if r == nil || r.app == nil {
		return
	}
	bus := r.app.EventBus()
	if bus == nil || strings.TrimSpace(eventType) == "" {
		return
	}
	bus.Publish(ctx, events.Event{
		Type:      events.Type(eventType),
		ActorID:   actorID,
		EntityID:  entityID,
		Payload:   payload,
		Timestamp: time.Now().UTC(),
	})
}

// CheckHealth pings the ERP database pool and verifies the runtime is not draining.
func (r *Runtime) CheckHealth(ctx context.Context) error {
	if r == nil || r.app == nil {
		return fmt.Errorf("erp runtime is not initialized")
	}
	if r.app.Draining() {
		return fmt.Errorf("erp runtime is draining")
	}
	pool := r.app.PrimaryDB()
	if pool == nil {
		return fmt.Errorf("erp database pool unavailable")
	}
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return pool.Ping(pingCtx)
}

// Modules returns the sorted catalog of all registered ERP domain modules.
func (r *Runtime) Modules() []DomainModuleInfo {
	manifests := pluginkit.All()
	out := make([]DomainModuleInfo, 0, len(manifests))
	for _, m := range manifests {
		status := strings.TrimSpace(m.CatalogStatus)
		if status == "" {
			if m.Core {
				status = "production"
			} else {
				status = "module"
			}
		}
		suiteID, _ := suites.SuiteForModule(m.ID)
		out = append(out, DomainModuleInfo{
			ID:               m.ID,
			Suite:            string(suiteID),
			Title:            m.Title,
			Description:      m.Description,
			Version:          m.Version,
			Core:             m.Core,
			EnabledByDefault: m.EnabledByDefault,
			CatalogStatus:    status,
			DependsOn:        append([]string(nil), m.DependsOn...),
			Routes:           append([]string(nil), m.Routes...),
			PublicRoutes:     append([]string(nil), m.PublicRoutes...),
			EntityCount:      len(m.Entities),
			FunctionCount:    len(m.Functions),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Core != out[j].Core {
			return out[i].Core
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Status returns a live diagnostic snapshot of the mounted ERP subsystem.
func (r *Runtime) Status(ctx context.Context) RuntimeStatus {
	mods := r.Modules()
	coreCount := 0
	for _, m := range mods {
		if m.Core {
			coreCount++
		}
	}
	if r == nil || r.app == nil {
		return RuntimeStatus{
			Mounted:           false,
			DatabaseMode:      databaseModeShared,
			MigrationsTable:   MigrationsLedger,
			PendingMigrations: []string{},
			ModuleCount:       len(mods),
			CoreModuleCount:   coreCount,
			JobStatuses:       map[string]string{},
			Modules:           mods,
		}
	}

	status := RuntimeStatus{
		Mounted:           true,
		DatabaseMode:      databaseModeShared,
		MigrationsTable:   MigrationsLedger,
		PendingMigrations: []string{},
		RedisConnected:    r.app.RedisClient() != nil,
		Healthy:           true,
		ModuleCount:       len(mods),
		CoreModuleCount:   coreCount,
		JobStatuses:       r.app.JobStatuses(),
		Modules:           mods,
	}
	if err := r.CheckHealth(ctx); err != nil {
		status.Healthy = false
		status.HealthError = "unavailable"
	}

	if pool := r.app.PrimaryDB(); pool != nil {
		if r.migrations != nil {
			migrations, err := r.migrations.Inspect(ctx, pool)
			if err != nil {
				logging.LogInfraWarning(ctx, "erp.status.pending_migrations_failed", "erp.Runtime.Status", "pending_migrations", err)
			} else if migrations.Pending != nil {
				status.PendingMigrations = migrations.Pending
			}
		}
		var tenantCount int64
		countCtx, cancel := context.WithTimeout(tenant.BypassContext(ctx), 2*time.Second)
		defer cancel()
		if err := r.app.DBPool().QueryRow(countCtx, `SELECT COUNT(*) FROM tenants WHERE is_active = true AND deleted_at IS NULL`).Scan(&tenantCount); err != nil {
			logging.LogInfraWarning(ctx, "erp.status.tenant_count_failed", "erp.Runtime.Status", "tenant_count", err)
		} else {
			status.TenantCount = tenantCount
		}
	}

	return status
}

// Operations reports what waits for an operator across every workspace.
func (r *Runtime) Operations(ctx context.Context) erpcontract.OperationsSnapshot {
	if r == nil {
		return erpcontract.OperationsSnapshot{}
	}
	return r.app.Operations(ctx)
}

var _ erpcontract.OperationsPort = (*Runtime)(nil)

// Close gracefully stops ERP background jobs, modules, WebSocket hub, Redis,
// and database pools within ctx.
func (r *Runtime) Close(ctx context.Context) error {
	if r == nil {
		return nil
	}
	if r.unregisterRBAC != nil {
		r.unregisterRBAC()
		r.unregisterRBAC = nil
	}
	if r.app == nil {
		return nil
	}
	return r.app.CloseEmbedded(ctx)
}
