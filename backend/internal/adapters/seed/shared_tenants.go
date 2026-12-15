package seed

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// sharedTenantBundle is a shared tenant bundle, named by its directory, and
// the tenants its tenant/tenants.json names.
type sharedTenantBundle struct {
	name      string
	label     string
	dir       string
	tenantIDs []string
}

func listSharedTenantBundles(seedDataDir string) ([]sharedTenantBundle, error) {
	var bundles []sharedTenantBundle
	seen := make(map[string]bool)
	for _, root := range seedDataRoots(seedDataDir) {
		dirs, err := readSeedDirectories(filepath.Join(root, SharedTenantsDir))
		if err != nil {
			return nil, fmt.Errorf("read shared tenant bundles: %w", err)
		}
		for _, dir := range dirs {
			name := filepath.Base(dir)
			if seen[name] {
				continue
			}
			seen[name] = true
			label := SharedTenantsDir + "/" + name
			rows, _, err := loadJSONArraySource(root, jsonArraySource{
				Root: root, Path: filepath.Join(dir, "tenant", "tenants.json"), Label: label + "/tenant/tenants.json",
			})
			if err != nil {
				return nil, err
			}
			bundle := sharedTenantBundle{name: name, label: label, dir: dir}
			for _, row := range rows {
				if id := strVal(row["id"]); id != "" {
					bundle.tenantIDs = append(bundle.tenantIDs, id)
				}
			}
			bundles = append(bundles, bundle)
		}
	}
	return bundles, nil
}

// sharedTenantMarkerMode is the seed_metadata mode recording that a bundle's
// import finished: every step, the follow-ups after the main transaction too.
func sharedTenantMarkerMode(bundle string) string {
	return "tenant_bundle_imported:" + bundle
}

// completedBundles are the bundles whose import a database has recorded as
// finished. A bundle is imported once: after that its tenant's rows are live
// data, and a row deleted there must stay deleted. A bundle whose tenant is
// present without the marker stopped part way and is imported again (insert
// only) so that it finishes.
func completedBundles(bundles []sharedTenantBundle, marked map[string]bool) []sharedTenantBundle {
	var done []sharedTenantBundle
	for _, bundle := range bundles {
		if marked[sharedTenantMarkerMode(bundle.name)] {
			done = append(done, bundle)
		}
	}
	return done
}

// importedSharedTenants returns, outside the development profile, the shared
// bundles to leave out because the database records their import as
// finished. The development profile always loads every bundle.
func importedSharedTenants(ctx context.Context, q sqlExecutor, seedDataDir, profile string) (map[string]bool, error) {
	if isDemoSeedProfile(profile) || q == nil {
		return nil, nil
	}
	bundles, err := listSharedTenantBundles(seedDataDir)
	if err != nil || len(bundles) == 0 {
		return nil, err
	}
	modes := make([]string, 0, len(bundles))
	for _, bundle := range bundles {
		modes = append(modes, sharedTenantMarkerMode(bundle.name))
	}
	rows, err := q.Query(ctx, `SELECT DISTINCT mode FROM seed_metadata WHERE mode = ANY($1::text[])`, modes)
	if err != nil {
		return nil, fmt.Errorf("check imported shared tenants: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("check imported shared tenants: %w", err)
	}
	marked := make(map[string]bool, len(found))
	for _, mode := range found {
		marked[mode] = true
	}
	skip := map[string]bool{}
	lctx := logging.WithOperation(ctx, "seed", "shared_tenants")
	for _, bundle := range completedBundles(bundles, marked) {
		skip[bundle.name] = true
		logging.InfraEvent(lctx, slog.LevelInfo, "seed.shared_tenant.skipped",
			slog.String("bundle", bundle.label),
			slog.String("profile", dataProfile(profile)),
			slog.String("reason", "seed_metadata records its import as finished; outside development a shared bundle is imported once"),
		)
	}
	return skip, nil
}

// decideSharedTenants settles once, before the run writes anything, which
// shared bundles this seeder leaves out.
func (s *Seeder) decideSharedTenants(ctx context.Context) error {
	if s.skipDecided {
		return nil
	}
	root := s.seedDataRoot()
	if root == "" {
		return fmt.Errorf("seed data directory not found for profile %q", s.profile)
	}
	var q sqlExecutor
	if s.db != nil {
		q = s.db
	}
	skip, err := importedSharedTenants(ctx, q, root, s.profile)
	if err != nil {
		return err
	}
	s.skipTenants, s.skipDecided = skip, true
	return nil
}

// RecordSharedTenantImports marks, outside the development profile, every
// shared bundle this run imported as finished. Call it last, once every seed
// step (the main transaction and the follow-ups after it) has succeeded.
func (s *Seeder) RecordSharedTenantImports(ctx context.Context, appVersion string) error {
	if isDemoSeedProfile(s.profile) || s.DryRun {
		return nil
	}
	if !s.skipDecided {
		return fmt.Errorf("record shared tenant imports: the run did not decide its shared bundles")
	}
	bundles, err := listSharedTenantBundles(s.seedDataRoot())
	if err != nil {
		return err
	}
	for _, bundle := range bundles {
		if s.skipTenants[bundle.name] {
			continue
		}
		if _, err := s.db.Exec(ctx,
			`INSERT INTO seed_metadata (run_at, profile, mode, app_env, app_version) VALUES (now(), $1, $2, $3, NULLIF($4, ''))`,
			dataProfile(s.profile), sharedTenantMarkerMode(bundle.name), string(config.ProcessEnv()), appVersion); err != nil {
			return fmt.Errorf("record shared tenant import %s: %w", bundle.label, err)
		}
	}
	return nil
}
