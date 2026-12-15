package suiteschema

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	ownership "github.com/LinearBits/linear-erp/internal/platform/suiteownership"
)

// Apply runs after every migration run of the linear-pad tree: it reconciles
// the suite layout from the environment (ERP_SUITE_SCHEMAS,
// ERP_DECOUPLE_SUITE_FKS). A suite's schema changes are ordinary migrations in
// backend/db/migrations; a new table is created in public and moved here.
func Apply(ctx context.Context, pool *pgxpool.Pool, manifests []pluginkit.Manifest, logger *slog.Logger) (Report, error) {
	if logger == nil {
		logger = slog.Default()
	}
	layout, err := LayoutFromEnv()
	if err != nil {
		return Report{}, err
	}
	decouple, err := DecoupleFromEnv(layout)
	if err != nil {
		return Report{}, err
	}
	if len(manifests) == 0 {
		// Without the manifests every entity table reads as unowned: a move
		// or a decoupling would split suites. Nothing to reconcile safely.
		if os.Getenv(EnvSuiteSchemas) != "" || os.Getenv(EnvDecoupleFKs) != "" {
			return Report{}, fmt.Errorf("suiteschema: %s/%s set but no plugin manifests are registered", EnvSuiteSchemas, EnvDecoupleFKs)
		}
		return Report{}, nil
	}
	owners, err := ownership.Build(manifests)
	if err != nil {
		return Report{}, err
	}
	return Reconcile(ctx, pool, Config{Layout: layout, DecoupleFKs: decouple, Owners: owners, Logger: logger})
}
