package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var preservedShellModuleCodes = map[string]struct{}{
	"collaboration":        {},
	"core":                 {},
	"knowledge_management": {},
	"onboarding":           {},
	"operations":           {},
	"settings":             {},
	"settings_admin":       {},
}

// syncManifestFields carries manifest-derived columns written to modules on boot.
// Go manifest Core() is the source of truth for is_core; seed rows keep rich UI
// metadata (pages, icon, category, display_order) because upsert never touches them.
type syncManifestFields struct {
	code        string
	name        string
	description string
	version     string
	isCore      bool
}

func syncFieldsFromManifest(m pluginkit.Manifest) syncManifestFields {
	moduleCode := pluginkit.ModuleCodeFor(m.ID)
	desc := m.Description
	if moduleCode != m.ID && desc == "" {
		desc = m.Title
	}
	version := m.Version
	if version == "" {
		version = "1.0.0"
	}
	return syncManifestFields{
		code:        moduleCode,
		name:        m.Title,
		description: desc,
		version:     version,
		// is_core reflects the manifest's own Core flag (module criticality), not the
		// shop-UI essential/provider/optional classification from pluginkit.ShopRole,
		// which serves a different purpose (left-rail visibility, toggleability).
		isCore: m.Core,
	}
}

// syncPluginManifestsToDB upserts every registered plugin into modules. Aliased
// plugins (finance→accounting, dashboard→core_dashboard) update the canonical row.
// UI-only shell modules in modules.json (operations, knowledge_management, …) have
// no manifest and are left untouched by this sync.
func syncPluginManifestsToDB(ctx context.Context, pool db.Pool, manifests []pluginkit.Manifest) error {
	if pool == nil || len(manifests) == 0 {
		return nil
	}
	store := moduleSyncStore{db: pool}
	coreByCode, err := store.loadExistingCoreFlags(ctx)
	if err != nil {
		return err
	}
	var syncErrs []error
	for _, m := range manifests {
		if err := store.syncManifest(ctx, m, coreByCode); err != nil {
			syncErrs = append(syncErrs, err)
		}
	}
	if len(syncErrs) > 0 {
		joined := fmt.Errorf("manifest sync failed: %w", errors.Join(syncErrs...))
		logging.InfraEvent(
			ctx, slog.LevelError, "server.plugins.sync_manifests_failed",
			logging.ErrorAttr(joined),
			slog.String(logging.FieldFailureLocation, "app.syncPluginManifestsToDB"),
			slog.String(logging.FieldFailureStep, "sync_manifests"),
			slog.Int("failure_count", len(syncErrs)),
		)
		return joined
	}
	if err := store.tombstoneRemovedPlugins(ctx, manifests); err != nil {
		return err
	}
	return nil
}

func logCoreDriftIfNeeded(ctx context.Context, fields syncManifestFields, coreByCode map[string]bool) {
	existingCore, ok := coreByCode[fields.code]
	if !ok {
		return
	}
	if existingCore != fields.isCore {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"server.modules.core_flag_reconciled",
			slog.String("module_code", fields.code),
			slog.Bool("existing_is_core", existingCore),
			slog.Bool("manifest_is_core", fields.isCore),
			slog.String("failure_location", "app.logCoreDriftIfNeeded"),
			slog.String("error_kind", string(logging.ErrorKindInfra)),
		)
	}
}
