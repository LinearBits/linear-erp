package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type moduleSyncStore struct {
	db db.DBTX
}

func (s moduleSyncStore) syncManifest(ctx context.Context, m pluginkit.Manifest, coreByCode map[string]bool) error {
	fields := syncFieldsFromManifest(m)
	if fields.code != m.ID {
		if err := s.updateAliasedModuleRow(ctx, m.ID, fields, coreByCode); err != nil {
			return fmt.Errorf("sync plugin %q (module %q): %w", m.ID, fields.code, err)
		}
		return nil
	}

	// A module tombstoned by an older binary (rollback, rolling deploy) comes
	// back as the same row: a new row would get a new id, orphan the
	// companies' module settings (joined on module_id) and leave a second
	// tenant-wide row the toggle can never turn off.
	if _, err := s.restoreTombstonedModuleRow(ctx, fields); err != nil {
		return fmt.Errorf("sync plugin %q: %w", m.ID, err)
	}
	if err := s.upsertModuleRow(ctx, fields, coreByCode); err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"server.plugins.sync_manifest_failed",
			slog.String("plugin", m.ID),
			logging.ErrorAttr(err),
			slog.String("note", "manifest drift detected; check schema and plugin registry"),
			slog.String(logging.FieldFailureLocation, "app.moduleSyncStore.syncManifest"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return fmt.Errorf("sync plugin %q: %w", m.ID, err)
	}
	return nil
}

func (s moduleSyncStore) updateAliasedModuleRow(ctx context.Context, pluginID string, fields syncManifestFields, coreByCode map[string]bool) error {
	logCoreDriftIfNeeded(ctx, fields, coreByCode)
	s.logManifestUpgradeIfNeeded(ctx, fields.code, fields.version)
	tag, err := s.db.Exec(ctx,
		`UPDATE modules SET
		   name = $2,
		   description = COALESCE(NULLIF($3, ''), description),
		   version = COALESCE(NULLIF($4, ''), version),
		   is_core = $5,
		   updated_at = NOW()
		 WHERE code = $1 AND deleted_at IS NULL`,
		fields.code, fields.name, fields.description, fields.version, fields.isCore)
	if err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"server.plugins.sync_aliased_manifest_failed",
			slog.String("plugin", pluginID),
			slog.String("module_code", fields.code),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "app.moduleSyncStore.updateAliasedModuleRow"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return err
	}
	if tag.RowsAffected() == 0 {
		restored, err := s.restoreTombstonedModuleRow(ctx, fields)
		if err != nil {
			return err
		}
		if restored {
			return nil
		}
		return s.upsertModuleRow(ctx, fields, coreByCode)
	}
	return nil
}

func (s moduleSyncStore) restoreTombstonedModuleRow(ctx context.Context, fields syncManifestFields) (bool, error) {
	tag, err := s.db.Exec(ctx,
		`UPDATE modules AS target SET
		   name = $2,
		   description = COALESCE(NULLIF($3, ''), target.description),
		   version = COALESCE(NULLIF($4, ''), target.version),
		   is_core = $5,
		   is_active = true,
		   deleted_at = NULL,
		   updated_at = NOW()
		 WHERE target.id = (
		   SELECT candidate.id
		     FROM modules AS candidate
		    WHERE candidate.code = $1 AND candidate.deleted_at IS NOT NULL
		    ORDER BY candidate.updated_at DESC NULLS LAST, candidate.created_at DESC
		    LIMIT 1
		 )
		   AND NOT EXISTS (
		     SELECT 1 FROM modules AS active
		      WHERE active.code = $1 AND active.deleted_at IS NULL
		   )`,
		fields.code, fields.name, fields.description, fields.version, fields.isCore)
	if err != nil {
		return false, logging.LogInfraErrorAndReturn(
			ctx,
			"server.plugins.restore_aliased_module_row_failed",
			"app.moduleSyncStore.restoreTombstonedModuleRow",
			"restore",
			err,
		)
	}
	return tag.RowsAffected() > 0, nil
}

func (s moduleSyncStore) upsertModuleRow(ctx context.Context, fields syncManifestFields, coreByCode map[string]bool) error {
	logCoreDriftIfNeeded(ctx, fields, coreByCode)
	s.logManifestUpgradeIfNeeded(ctx, fields.code, fields.version)
	_, err := s.db.Exec(ctx,
		`INSERT INTO modules (id, code, name, description, version, is_core, is_active, raw_payload)
		 VALUES ($1, $2, $3, $4, $5, $6, true, '{}')
		 ON CONFLICT (code) WHERE code IS NOT NULL AND code <> ''::text AND deleted_at IS NULL
		 DO UPDATE SET
		   name = EXCLUDED.name,
		   description = COALESCE(NULLIF(EXCLUDED.description, ''), modules.description),
		   version = COALESCE(NULLIF(EXCLUDED.version, ''), modules.version),
		   is_core = EXCLUDED.is_core,
		   is_active = COALESCE(modules.is_active, true),
		   updated_at = NOW()`,
		uuid.New().String(), fields.code, fields.name, fields.description, fields.version, fields.isCore)
	if err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx,
			"server.plugins.upsert_module_row_failed",
			"app.moduleSyncStore.upsertModuleRow",
			"upsert",
			err,
		)
	}
	return nil
}

func (s moduleSyncStore) loadExistingCoreFlags(ctx context.Context) (map[string]bool, error) {
	// Skip NULL/empty codes (orphan test rows or bad inserts). Matches
	// queryEnabledPlugins / CompanyEnabledPlugins filters and ux_modules_code.
	rows, err := s.db.Query(ctx, `SELECT code, is_core FROM modules
		WHERE deleted_at IS NULL AND code IS NOT NULL AND code <> ''`)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"server.plugins.load_core_flags_failed",
			"app.moduleSyncStore.loadExistingCoreFlags",
			"query",
			err,
		)
	}
	if rows == nil {
		return map[string]bool{}, nil
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var code string
		var isCore bool
		if err := rows.Scan(&code, &isCore); err != nil {
			return nil, logging.LogInfraErrorAndReturn(
				ctx,
				"server.plugins.load_core_flags_scan_failed",
				"app.moduleSyncStore.loadExistingCoreFlags",
				"scan",
				err,
			)
		}
		out[code] = isCore
	}
	if err := rows.Err(); err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"server.plugins.load_core_flags_rows_err",
			"app.moduleSyncStore.loadExistingCoreFlags",
			"rows_err",
			err,
		)
	}
	return out, nil
}

// tombstoneRemovedPlugins soft-deletes modules rows whose canonical code is no
// longer present in the compiled manifest set (plugin removed from the binary).
func (s moduleSyncStore) tombstoneRemovedPlugins(ctx context.Context, manifests []pluginkit.Manifest) error {
	if s.db == nil || len(manifests) == 0 {
		return nil
	}
	codes := activeModuleCodes(manifests)
	tag, err := s.db.Exec(ctx,
		`UPDATE modules SET deleted_at = NOW(), updated_at = NOW()
		  WHERE deleted_at IS NULL
		    AND code IS NOT NULL AND code <> ''
		    AND NOT (code = ANY($1::text[]))`,
		codes)
	if err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx,
			"server.plugins.tombstone_removed_plugins_failed",
			"app.moduleSyncStore.tombstoneRemovedPlugins",
			"update",
			err,
		)
	}
	if tag.RowsAffected() > 0 {
		logging.InfraEvent(
			ctx,
			slog.LevelInfo,
			"server.plugins.sync_tombstones_applied",
			slog.Int64("count", tag.RowsAffected()),
			slog.String(logging.FieldFailureLocation, "app.moduleSyncStore.tombstoneRemovedPlugins"),
		)
	}
	return nil
}

func activeModuleCodes(manifests []pluginkit.Manifest) []string {
	active := make(map[string]struct{}, len(manifests)+len(preservedShellModuleCodes))
	for _, m := range manifests {
		active[pluginkit.ModuleCodeFor(m.ID)] = struct{}{}
	}
	for code := range preservedShellModuleCodes {
		active[code] = struct{}{}
	}
	codes := make([]string, 0, len(active))
	for code := range active {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

func (s moduleSyncStore) logManifestUpgradeIfNeeded(ctx context.Context, moduleCode, newVersion string) {
	if s.db == nil || moduleCode == "" || newVersion == "" {
		return
	}
	var oldVersion *string
	err := s.db.QueryRow(ctx,
		`SELECT version FROM modules WHERE code = $1 AND deleted_at IS NULL`,
		moduleCode).Scan(&oldVersion)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			logging.InfraEvent(
				ctx,
				slog.LevelWarn,
				"server.plugins.load_manifest_version_failed",
				slog.String("module_code", moduleCode),
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "app.moduleSyncStore.logManifestUpgradeIfNeeded"),
			)
		}
		return
	}
	if oldVersion == nil || *oldVersion == "" {
		return
	}
	if pluginkit.CompareSemver(newVersion, *oldVersion) <= 0 {
		return
	}
	logging.InfraEvent(
		ctx,
		slog.LevelInfo,
		"server.plugins.manifest_upgraded",
		slog.String("module_code", moduleCode),
		slog.String("from_version", *oldVersion),
		slog.String("to_version", newVersion),
		slog.String(logging.FieldFailureLocation, "app.moduleSyncStore.logManifestUpgradeIfNeeded"),
	)
}
