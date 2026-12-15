package http

import (
	"context"
	"errors"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-bits/shared/migrate"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// pendingMigrations lists the migrations of the linear-pad tree that
// public.schema_migrations does not record.
func pendingMigrations(ctx context.Context, db *pgxpool.Pool, tree *migrate.Runner) ([]string, error) {
	if tree == nil {
		return nil, errors.New("the migration tree (backend/db/migrations) is not available")
	}
	status, err := tree.Inspect(ctx, db)
	if err != nil {
		logging.LogInfraFailure(ctx, "http.migrations_check.inspect_failed", "http.pendingMigrations", "inspect", err)
		return nil, err
	}
	return status.Pending, nil
}

// migrationTree is the runner for fsys, or nil without one.
func migrationTree(fsys fs.FS) *migrate.Runner {
	if fsys == nil {
		return nil
	}
	return migrate.Tree(fsys)
}
