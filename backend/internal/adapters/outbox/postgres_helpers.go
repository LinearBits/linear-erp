package outbox

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
)

// isNoRows reports whether err is the pgx "no rows" sentinel.
func isNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}

// outboxDedupKeyParam stores NULL when callers omit DedupKey so the partial unique
// index (WHERE dedup_key IS NOT NULL) does not treat every unset event as one key.
func outboxDedupKeyParam(dedupKey string) any {
	if strings.TrimSpace(dedupKey) == "" {
		return nil
	}
	return dedupKey
}

func normalizeOutboxCompanyID(companyID string) string {
	if strings.TrimSpace(companyID) == "" {
		return outboxUnknownCompanyID
	}
	return companyID
}

func normalizeOutboxTenantID(tenantID string) string {
	if strings.TrimSpace(tenantID) == "" {
		return outboxUnknownTenantID
	}
	return tenantID
}

func isValidTenantContextValue(tenantID string) bool {
	v := strings.TrimSpace(tenantID)
	if v == "" {
		return false
	}
	switch strings.ToLower(v) {
	case "undefined", "null", outboxUnknownTenantID:
		// Reject the sentinel zero UUID used when enqueue received an empty
		// tenant_id. Dispatching events under this UUID mis-routes them to
		// handlers that filter by tenant_id and could silently corrupt state.
		return false
	default:
		return true
	}
}

// DeadLetterStatus returns the count of events in the dead-letter queue and any errors.
// Used by health checks to alert on poison escalations; replayed
// (acknowledged) rows no longer count.
func (o *PostgresOutbox) DeadLetterStatus(ctx context.Context) (int64, error) {
	var count int64
	err := typedrepo.Querier(ctx, o.db).QueryRow(
		ctx,
		`SELECT COUNT(*) FROM `+outboxDeadTable+` WHERE acknowledged_at IS NULL`,
	).Scan(&count)
	if err != nil {
		return 0, annotateOutboxErr(err)
	}
	return count, nil
}

// BacklogStats returns the number of undelivered outbox rows and the age in seconds
// of the oldest undelivered row (0 when the queue is empty). Used to emit backlog
// depth/lag gauges so a stuck or growing queue is visible before something downstream
// breaks.
func (o *PostgresOutbox) BacklogStats(ctx context.Context) (count int64, oldestSeconds float64, err error) {
	q := typedrepo.Querier(ctx, o.db)
	// COALESCE so an empty queue yields 0 rather than NULL.
	row := q.QueryRow(
		ctx,
		`SELECT COUNT(*), COALESCE(EXTRACT(EPOCH FROM (NOW() - MIN(created_at))), 0)
			FROM `+outboxTable+`
			WHERE delivered_at IS NULL`,
	)
	if scanErr := row.Scan(&count, &oldestSeconds); scanErr != nil {
		return 0, 0, annotateOutboxErr(scanErr)
	}
	return count, oldestSeconds, nil
}

// annotateOutboxErr adds operator hints for common PostgreSQL states seen on hosted DBs
// (missing migrations, read replica URL, search_path). Server logs often show only STATEMENT,
// not the SQLSTATE line — application logs will carry the full wrapped error.
func annotateOutboxErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "42P01": // undefined_table
			return fmt.Errorf("event_outbox not found: run backend migrations against this DATABASE_URL: %w", err)
		case "42501": // insufficient_privilege
			return fmt.Errorf(
				"event_outbox permission denied: grant usage on schema public and table privileges to the app role: %w",
				err,
			)
		case "25006": // read_only_sql_transaction
			return fmt.Errorf(
				"outbox needs a read-write connection; use the primary DATABASE_URL (not a read replica): %w",
				err,
			)
		}
	}
	return err
}

// emitBacklogMetrics publishes the undelivered-backlog depth/age gauges and the
// dead-letter size gauge. Failures are logged (not fatal) so a transient DB hiccup
// never disrupts the poller loop.
