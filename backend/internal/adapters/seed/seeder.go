package seed

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var safeColumn = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// Seeder runs platform seed from profile JSON (e.g. development/modules.json)
// and users from users.json in the same transaction.
// A constraint error fails the run. Rows are never skipped.
type Seeder struct {
	db            *pgxpool.Pool
	exec          sqlExecutor
	profile       string
	DryRun        bool
	moduleSeedIDs map[string]string
	// inserted holds, per table, the keys of the insert-only rows this run
	// wrote (inserted, or already there from an import that stopped part
	// way): the follow-up steps that fill in seeded rows touch only those.
	inserted map[string][]string
	// skipTenants holds the shared tenant bundles this run leaves out, decided
	// once (decideSharedTenants) before the run writes anything.
	skipTenants map[string]bool
	skipDecided bool
}

type sqlExecutor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// NewSeeder returns a Seeder that writes to db. Profile defaults to [DefaultSeedProfile] if empty.
func NewSeeder(db *pgxpool.Pool, profile string) *Seeder {
	if profile == "" {
		profile = DefaultSeedProfile
	}
	return &Seeder{
		db:      db,
		exec:    db,
		profile: profile,
	}
}

// seedDataRoot returns db/seed/data (profile-agnostic). Empty if not found.
func (s *Seeder) seedDataRoot() string {
	root := os.Getenv("SEED_DATA_DIR")
	if root == "" {
		var err error
		root, err = AutoDetectSeedDataDir(s.profile)
		if err != nil {
			return ""
		}
	}
	return root
}

// profileDataDir returns the path to db/seed/data/<profile>. Empty if not found.
func (s *Seeder) profileDataDir() string {
	root := s.seedDataRoot()
	if root == "" {
		return ""
	}
	return filepath.Join(root, dataProfile(s.profile))
}

func (s *Seeder) loadMergedJSON(filename string, v *[]map[string]any) (bool, error) {
	root := os.Getenv("SEED_DATA_DIR")
	if root == "" {
		var err error
		root, err = AutoDetectSeedDataDir(s.profile)
		if err != nil {
			return false, err
		}
	}
	if root == "" {
		return false, fmt.Errorf("seed data directory is empty")
	}
	merged, err := loadMergedRecords(root, s.profile, filename, true, s.skipTenants)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	*v = merged
	return true, nil
}

// seedGenericEntities reads a JSON array from profile/<filename> and upserts each record into the given table.
// It emits wide INSERT ... ON CONFLICT (id) DO UPDATE statements (all row columns), matching PostgreSQL logs
// from JSON seed runs in containers—distinct from narrower sqlc upserts used at runtime.
