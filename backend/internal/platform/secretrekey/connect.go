package secretrekey

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/suites"
)

const lockKey int64 = 0x4c42_4552_505f_4b31

// Connect opens the one connection a run uses and takes the lock that keeps two
// operators from running it at once. Closing the connection gives the lock
// back.
func Connect(ctx context.Context, databaseURL string) (*pgx.Conn, error) {
	config, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		// The error would quote the address, password and all.
		return nil, errors.New("the database address is not valid")
	}
	config.RuntimeParams["application_name"] = "linear-erp-secret-rekey"
	config.RuntimeParams["search_path"] = suites.SearchPath()
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return nil, errors.New("the database did not answer")
	}
	if err := prepare(ctx, conn); err != nil {
		_ = conn.Close(ctx)
		return nil, err
	}
	return conn, nil
}

func prepare(ctx context.Context, conn *pgx.Conn) error {
	// Under row-level security the tables look empty, and an empty table reads
	// as "all done".
	var role string
	var seesAll bool
	if err := conn.QueryRow(ctx, `SELECT rolname::text, rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&role, &seesAll); err != nil {
		return fmt.Errorf("inspect the database role: %w", err)
	}
	if !seesAll {
		return fmt.Errorf("database role %q sees no workspace's rows; set RLS_BYPASS_DATABASE_URL", role)
	}
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, lockKey).Scan(&locked); err != nil {
		return fmt.Errorf("take the lock: %w", err)
	}
	if !locked {
		return errors.New("another run is active")
	}
	return nil
}
