package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/changenotify"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (h *pluginsHandler) handleToggle(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.host == nil || h.pool == nil {
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("plugin service is not fully wired"))
		return
	}
	ctx := r.Context()
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("missing tenant context"))
		return
	}

	// Enabling/disabling plugins is a tenant-administration operation: only
	// admin-level roles (tenant_admin/owner/company_admin/superadmin) hold the
	// "*" wildcard with ActionManage. Non-admin roles (cashier, salesRep, …)
	// are rejected with Forbidden before any DB work happens.
	if err := h.authz.CheckPermission(ctx, "platform", plugincaps.ActionManage); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	id := chi.URLParam(r, "id")
	target, err := h.toggleTarget(ctx, id)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	desired, err := toggleDesiredState(r)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	newEnabled, err := h.setPluginState(ctx, tenantID, id, target, desired)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	resp := map[string]any{
		"id":         id,
		"enabled":    newEnabled,
		"company_id": tenant.FromContext(ctx).CompanyID,
	}
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

// toggleTarget is a plugin a tenant may toggle and its modules row.
type toggleTarget struct {
	manifest pluginkit.Manifest
	moduleID string
}

// toggleTarget resolves plugin id to its manifest and modules row: a plugin
// that is not registered, one whose state is fixed, or one without a modules
// row cannot be toggled.
func (h *pluginsHandler) toggleTarget(ctx context.Context, id string) (toggleTarget, error) {
	m, ok := h.host.Get(id)
	if !ok {
		return toggleTarget{}, apperr.NotFound("Plugin", id)
	}

	if !pluginkit.CanToggleShopModule(m) {
		return toggleTarget{}, checkToggleFixed(m)
	}

	// 1. Get the module ID from the modules table by canonical code
	moduleCode := pluginkit.ModuleCodeFor(id)
	var moduleID string
	err := h.pool.QueryRow(ctx, "SELECT id FROM modules WHERE code = $1 AND deleted_at IS NULL", moduleCode).Scan(&moduleID)
	if err != nil {
		// A registered plugin with no backing modules row is a 404 (the catalogue
		// is out of sync with the DB), not an opaque 500. Report the queried code
		// AND the plugin id so the divergence is diagnosable.
		if errors.Is(err, pgx.ErrNoRows) {
			return toggleTarget{}, apperr.NotFound("Module", moduleCode)
		}
		return toggleTarget{}, fmt.Errorf("lookup module code %q (plugin %q) in DB: %w", moduleCode, id, err)
	}
	return toggleTarget{manifest: m, moduleID: moduleID}, nil
}

// toggleDesiredState reads the state a toggle request asks for.
func toggleDesiredState(r *http.Request) (*bool, error) {
	// Accept an optional JSON payload {"enabled": true/false} to set an explicit state.
	// No Content-Length guard: chunked-encoding clients set Content-Length to -1.
	// The media type is parsed (not string-compared) so "application/json;
	// charset=utf-8" is honoured, and a malformed body is a 400 — silently
	// ignoring it would blind-flip the state instead of setting the one requested.
	// A nil desired means "flip the current effective state".
	var desired *bool
	if ct := r.Header.Get("Content-Type"); ct != "" {
		if mediaType, _, mtErr := mime.ParseMediaType(ct); mtErr == nil && mediaType == "application/json" {
			var payload struct {
				Enabled *bool `json:"enabled"`
			}
			switch decErr := json.NewDecoder(r.Body).Decode(&payload); {
			case decErr == nil:
				desired = payload.Enabled
			case errors.Is(decErr, io.EOF):
				// Empty body: keep the flip semantics.
			default:
				return nil, apperr.BadRequest("invalid JSON body")
			}
		}
	}
	return desired, nil
}

// auditToggle records a module switched on or off, for one company or (no
// companyID) for the whole workspace, on the transaction that switches it.
func auditToggle(ctx context.Context, tx pgx.Tx, m pluginkit.Manifest, tenantID, companyID string, enabled, changed bool) error {
	if !changed {
		return nil
	}
	action := "disable"
	if enabled {
		action = "enable"
	}
	entry := audit.NewEntry(ctx, "Module", m.ID, action)
	entry.TenantID, entry.CompanyID = tenantID, companyID
	entry.EntityName = m.Title
	entry.Severity = audit.SeverityHigh
	entry.Changes = []audit.ChangeSet{{Field: "enabled", OldValue: !enabled, NewValue: enabled}}
	return audit.Insert(ctx, tx, entry)
}

// setPluginState sets plugin id on or off (desired), or flips it (nil): for
// the caller's company when one is in scope, else tenant-wide. It validates the
// prospective set, writes the row and its event in one locked transaction,
// invalidates the enablement cache and runs the lifecycle hooks, and returns
// the state it stored.
func (h *pluginsHandler) setPluginState(ctx context.Context, tenantID, id string, target toggleTarget, desired *bool) (bool, error) {
	m, moduleID, moduleCode := target.manifest, target.moduleID, pluginkit.ModuleCodeFor(id)
	// Read, validate, and write under one transaction holding a per-tenant
	// advisory lock. Serializing toggles per tenant closes the check-then-write
	// race where two concurrent toggles (e.g. "enable A requiring B" and
	// "disable B") each validate against the pre-toggle snapshot, both pass, and
	// commit a dependency-inconsistent set. The lock is transaction-scoped, so
	// it releases automatically on commit or rollback.
	//
	// Use BeginTx so the RLS pool can propagate GUC settings (set_config calls
	// made by the RLS wrapper) inside this transaction, matching the contract
	// used everywhere else in the codebase. pool.Begin bypasses BeginTx and
	// skips any pool-level on-acquire hook, leaving RLS GUCs unset. (be-app-001)
	var (
		newEnabled   bool
		stateChanged bool
	)
	// Read committed: at the pool's repeatable read, the lock would be granted
	// after the snapshot was taken, which hides the toggle it waited for.
	txErr := postgres.WithTxOnceOptions(ctx, h.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			"SELECT pg_advisory_xact_lock(hashtextextended('plugin_toggle:' || $1::text, 0))",
			tenantID); err != nil {
			return fmt.Errorf("acquire plugin toggle lock: %w", err)
		}

		if companyID := tenant.FromContext(ctx).CompanyID; companyID != "" {
			var err error
			newEnabled, stateChanged, err = h.toggleCompanyModule(ctx, tx, tenantID, companyID, moduleID, id, m, desired)
			if err != nil {
				return err
			}
			if err := auditToggle(ctx, tx, m, tenantID, companyID, newEnabled, stateChanged); err != nil {
				return err
			}
			return h.enqueueToggleEvent(db.ContextWithTx(ctx, tx), tenantID, companyID, id, newEnabled, stateChanged)
		}

		// Query the existing enablement row inside the lock so the flip decision
		// and the INSERT/UPDATE branch see the current committed state. The filter
		// must match the upsert's conflict target below (live tenant-wide rows
		// only, per the partial unique index uq_tenant_modules_tenant_module) —
		// without it a soft-deleted or company-scoped row would be selected and
		// the UPDATE branch would write the wrong row while the reader keeps
		// serving the authoritative one.
		var (
			rowID      string
			rowEnabled bool
		)
		rowErr := tx.QueryRow(ctx,
			"SELECT id, enabled FROM tenant_modules WHERE tenant_id = $1 AND module_id = $2 AND company_id IS NULL AND deleted_at IS NULL",
			tenantID, moduleID).Scan(&rowID, &rowEnabled)
		if rowErr != nil && !errors.Is(rowErr, pgx.ErrNoRows) {
			return fmt.Errorf("lookup tenant module: %w", rowErr)
		}

		// The effective old state honours ShopModuleEnabledByDefault when no row
		// exists — matching Host.IsModuleEnabled so a bare flip turns an
		// optional app ON (not off) and never silently no-ops.
		effectiveOld := pluginkit.ShopModuleEnabledByDefault(m)
		if rowErr == nil {
			effectiveOld = rowEnabled
		}
		newEnabled = !effectiveOld
		if desired != nil {
			newEnabled = *desired
		}
		stateChanged = newEnabled != effectiveOld
		if err := h.checkEnableAllowed(ctx, tx, m, newEnabled); err != nil {
			return err
		}

		// Dependency validation against the stored state read through THIS
		// transaction (not the TTL cache): when disabling, refuse to leave an
		// enabled plugin's required capability unprovided; when enabling, refuse
		// if required capabilities are not provided by the prospective set.
		stored, err := queryEnabledPlugins(ctx, tx, tenantID)
		if err != nil {
			return fmt.Errorf("read tenant plugin enablement: %w", err)
		}
		isEnabled := prospectivePredicate(h.host, stored, id, newEnabled)
		// On DISABLE: produce a clear, user-facing error naming the dependent
		// plugin before falling through to the general set-consistency check.
		if !newEnabled {
			if dErr := h.host.ValidateDisable(id, isEnabled); dErr != nil {
				return &toggleConflictError{err: dErr}
			}
		}
		if vErr := h.host.ValidateEnabledSet(isEnabled); vErr != nil {
			return &toggleConflictError{err: vErr}
		}

		if errors.Is(rowErr, pgx.ErrNoRows) {
			// Row does not exist: insert a tenant-wide row (company_id NULL). The arbiter
			// predicate matches the partial unique index uq_tenant_modules_tenant_module
			// (migration 000198), scoped to live tenant-wide rows (deleted_at IS NULL AND
			// company_id IS NULL). On conflict (a non-toggle writer inserted concurrently)
			// DO UPDATE makes this write authoritative and idempotent — DO NOTHING would
			// silently drop the toggle while we still reported success, leaving the
			// persisted state out of sync with the response. RETURNING gives back the
			// row's final state so we respond with what was actually persisted.
			status, subscriptionType := tenantModuleToggleMeta(newEnabled)
			var finalEnabled bool
			if err := tx.QueryRow(ctx, `INSERT INTO tenant_modules (
					id, tenant_id, company_id, module_id, module_code,
					enabled, status, subscription_type, raw_payload
				) VALUES ($1, $2, NULL, $3, $4, $5, $6, $7, '{}')
				ON CONFLICT (tenant_id, module_id) WHERE deleted_at IS NULL AND company_id IS NULL
				DO UPDATE SET
					enabled = EXCLUDED.enabled,
					module_code = COALESCE(NULLIF(tenant_modules.module_code, ''), EXCLUDED.module_code),
					status = EXCLUDED.status,
					subscription_type = CASE WHEN EXCLUDED.enabled THEN EXCLUDED.subscription_type ELSE tenant_modules.subscription_type END,
					updated_at = NOW()
				RETURNING enabled`,
				uuid.New().String(), tenantID, moduleID, moduleCode, newEnabled, status, subscriptionType).Scan(&finalEnabled); err != nil {
				return fmt.Errorf("create tenant module mapping: %w", err)
			}
			newEnabled = finalEnabled
		} else {
			status, subscriptionType := tenantModuleToggleMeta(newEnabled)
			if _, err := tx.Exec(ctx, `UPDATE tenant_modules SET
					enabled = $1,
					module_code = COALESCE(NULLIF(module_code, ''), $2),
					status = $3,
					subscription_type = CASE WHEN $1 THEN $4 ELSE subscription_type END,
					updated_at = NOW()
				WHERE id = $5`,
				newEnabled, moduleCode, status, subscriptionType, rowID); err != nil {
				return fmt.Errorf("update tenant module mapping: %w", err)
			}
		}
		if err := auditToggle(ctx, tx, m, tenantID, "", newEnabled, stateChanged); err != nil {
			return err
		}
		return h.enqueueToggleEvent(db.ContextWithTx(ctx, tx), tenantID, "", id, newEnabled, stateChanged)
	})
	if txErr != nil {
		var conflict *toggleConflictError
		if errors.As(txErr, &conflict) {
			return false, apperr.Conflict(conflict.Error())
		}
		return false, txErr
	}

	// Invalidate the cached enablement set for this tenant so the gate reflects
	// the toggle immediately instead of after the cache TTL.
	if c, ok := h.enabled.(*pluginkit.CachingEnablementReader); ok {
		c.Invalidate(tenantID)
	}
	changenotify.Publish(ctx, h.pool, changenotify.Event{
		Kind:      changenotify.KindModule,
		TenantID:  tenantID,
		CompanyID: tenant.FromContext(ctx).CompanyID,
		ID:        id,
	})
	// Cross-instance invalidation is best-effort, but a failure means other
	// replicas serve stale enablement until the cache TTL — log it so the silent
	// staleness window is observable rather than swallowed.
	if pubErr := pluginkit.PublishInvalidation(ctx, h.otherServers, tenantID); pubErr != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "pluginkit.enablement.invalidation_publish_failed",
			slog.String("tenant_id", tenantID),
			slog.String("plugin", id),
			slog.String("error", pubErr.Error()),
		)
	}

	logging.DomainEvent(
		ctx, "pluginkit.toggled",
		slog.String(logging.FieldModule, "plugin"),
		slog.String(logging.FieldOperation, "toggle"),
		slog.String("plugin_id", id),
		slog.Bool("enabled", newEnabled),
		slog.Bool("changed", stateChanged),
	)

	// The capability registry is deliberately NOT touched here. It is
	// process-global and populated once at boot, while this toggle is
	// per-tenant; per-tenant denial happens at request time via the route/
	// function/entity gates and the serviceregistry enablement gate.

	companyID := tenant.FromContext(ctx).CompanyID
	// Outbox delivery runs the hooks and retries them. Without an outbox, a
	// tenant-wide toggle reports hook failure after the row is committed so
	// the caller can retry; OnInstall and OnUninstall must be idempotent.
	if h.outbox == nil && stateChanged && companyID == "" {
		if hookErr := h.invokeLifecycleHooks(ctx, id, tenantID, newEnabled); hookErr != nil {
			h.publishToggleInline(context.WithValue(ctx, skipPluginLifecycle{}, true), tenantID, companyID, id, newEnabled, stateChanged)
			return false, hookErr
		}
	}
	if h.outbox == nil && stateChanged {
		pubCtx := ctx
		if companyID == "" {
			pubCtx = context.WithValue(ctx, skipPluginLifecycle{}, true)
		}
		h.publishToggleInline(pubCtx, tenantID, companyID, id, newEnabled, stateChanged)
	}
	return newEnabled, nil
}

// tenantModuleToggleMeta returns status and subscription_type for plugin toggle writes.
// Enabled rows use active/included; disabled rows use cancelled (matches seed convention).
func tenantModuleToggleMeta(enabled bool) (status, subscriptionType *string) {
	if enabled {
		s := "active"
		t := "included"
		return &s, &t
	}
	s := "cancelled"
	return &s, nil
}

// toggleConflictError marks a dependency-validation failure raised inside the
// toggle transaction so the handler maps it to 409 Conflict instead of a 500.
type toggleConflictError struct{ err error }

func (e *toggleConflictError) Error() string { return e.err.Error() }
func (e *toggleConflictError) Unwrap() error { return e.err }

// enqueueToggleEvent writes plugin.enabled or plugin.disabled in the toggle
// transaction when an outbox is configured. A no-op change enqueues nothing.
func (h *pluginsHandler) enqueueToggleEvent(ctx context.Context, tenantID, companyID, pluginID string, enabled, changed bool) error {
	if !changed || h.outbox == nil {
		return nil
	}
	evtType := events.PluginDisabled
	if enabled {
		evtType = events.PluginEnabled
	}
	return events.PublishDomainEvent(ctx, h.eventBus, h.outbox, evtType, tenantID, companyID, pluginID, "plugin", map[string]any{
		"plugin_id": pluginID,
		"enabled":   enabled,
	})
}

type skipPluginLifecycle struct{}

func (h *pluginsHandler) publishToggleInline(ctx context.Context, tenantID, companyID, pluginID string, enabled, changed bool) {
	if !changed || h.eventBus == nil {
		return
	}
	evtType := events.PluginDisabled
	if enabled {
		evtType = events.PluginEnabled
	}
	h.eventBus.Publish(ctx, events.Event{
		Type:      evtType,
		TenantID:  tenantID,
		CompanyID: companyID,
		Payload:   map[string]any{"plugin_id": pluginID, "enabled": enabled},
	})
}

func (h *pluginsHandler) onPluginLifecycle(ctx context.Context, evt events.Event) error {
	if ctx.Value(skipPluginLifecycle{}) != nil || strings.TrimSpace(evt.CompanyID) != "" {
		return nil
	}
	id, _ := evt.Payload["plugin_id"].(string)
	enabled, _ := evt.Payload["enabled"].(bool)
	return h.invokeLifecycleHooks(ctx, strings.TrimSpace(id), evt.TenantID, enabled)
}

// invokeLifecycleHooks calls OnInstall/OnUninstall on the module implementing
// the toggled plugin, when it opts into pluginkit.PluginLifecycle. The toggle
// row is already committed; a returned error is retried by the outbox.
func (h *pluginsHandler) invokeLifecycleHooks(ctx context.Context, id, tenantID string, enabled bool) error {
	// Post-commit hooks must not inherit request cancellation (client disconnect).
	hookCtx := context.WithoutCancel(ctx)
	for _, mod := range h.modules {
		lc, ok := mod.(pluginkit.PluginLifecycle)
		if !ok {
			continue
		}
		// Match the module to the toggled plugin id via the Plugin interface.
		p, isPlugin := mod.(pluginkit.Plugin)
		if !isPlugin || p.Manifest().ID != id {
			continue
		}
		var lcErr error
		if enabled {
			lcErr = lc.OnInstall(hookCtx, tenantID)
		} else {
			lcErr = lc.OnUninstall(hookCtx, tenantID)
		}
		if lcErr != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "pluginkit.lifecycle.hook_failed",
				slog.String("plugin_id", id),
				slog.Bool("enabled", enabled),
				slog.String("tenant_id", tenantID),
				logging.ErrorAttr(lcErr),
			)
			return lcErr
		}
		return nil
	}
	return nil
}

// prospectivePredicate returns a predicate reporting whether a plugin would be
// enabled for the tenant after overrideID is forced to overrideState. It mirrors
// Host.IsEnabled's resolution rules — Core is always enabled, an explicit
// tenant_modules row wins, otherwise EffectiveEnabledByDefault decides — but
// evaluates the whole catalogue against a single stored snapshot so dependency
// integrity can be checked without N round trips. overrideID is pinned to
// overrideState regardless of its stored/default state, modelling the toggle
// that has not yet been written.
