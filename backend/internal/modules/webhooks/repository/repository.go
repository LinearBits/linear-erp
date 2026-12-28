// Package repository holds the raw-SQL persistence for the webhooks module:
// subscription lookup and the delivery queue. The queue claim preserves the
// FOR UPDATE SKIP LOCKED semantics so concurrent workers never claim the same
// pending delivery row.
package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

// Repository persists webhook subscriptions and the delivery queue.
type Repository struct {
	pool db.Pool
}

// New returns a Repository over pool.
func New(pool db.Pool) *Repository {
	return &Repository{pool: pool}
}

// ListHooksForEvent returns the company's active hooks subscribed to event.
// Every webhook belongs to a company, so an event without one reaches none.
func (r *Repository) ListHooksForEvent(
	ctx context.Context,
	tenantID, companyID, event string,
) ([]map[string]any, error) {
	if companyID == "" {
		return nil, nil
	}
	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	eventJSON, err := json.Marshal([]string{event})
	if err != nil {
		return nil, err
	}
	const query = `
		SELECT row_to_json(t)
		FROM (
			SELECT id, url, secret, events, company_id, max_retries
			FROM webhooks
			WHERE status = 'active' AND tenant_id = $1 AND company_id = $2
			  AND deleted_at IS NULL
			  AND (events @> $3::jsonb OR events @> '["*"]'::jsonb)
			ORDER BY id
		) t`
	return pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		paged, args := pagination.AppendLimitOffset(query, []any{tenantID, companyID, string(eventJSON)}, limit, offset)
		rows, err := postgres.Querier(ctx, r.pool).Query(ctx, paged, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := make([]map[string]any, 0)
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return nil, err
			}
			var row map[string]any
			if err := json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			out = append(out, row)
		}
		return out, rows.Err()
	})
}

// EnqueueDeliveries inserts queue rows in chunks. A row whose id is already
// queued (a redelivered event) is skipped, so a retry after a partial enqueue
// adds only the missing rows.
func (r *Repository) EnqueueDeliveries(ctx context.Context, items []map[string]any) error {
	if len(items) == 0 {
		return nil
	}
	const chunkSize = 100
	for start := 0; start < len(items); start += chunkSize {
		end := start + chunkSize
		if end > len(items) {
			end = len(items)
		}
		chunk := items[start:end]
		if err := r.enqueueDeliveryChunk(ctx, chunk); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) enqueueDeliveryChunk(ctx context.Context, items []map[string]any) error {
	var (
		placeholders []string
		args         []any
	)
	for i, item := range items {
		base := i * 11
		// Parameters of a VALUES list in FROM are text unless cast, and text is
		// not assignable to the uuid, jsonb, timestamptz and integer columns.
		placeholders = append(placeholders, fmt.Sprintf(
			"($%d,$%d,$%d::uuid,$%d,$%d,$%d,$%d,$%d::jsonb,$%d,$%d::timestamptz,$%d::int)",
			base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9, base+10, base+11,
		))
		payloadJSON, err := json.Marshal(item["payload"])
		if err != nil {
			return fmt.Errorf("marshal webhook payload: %w", err)
		}
		now := time.Now()
		if createdAt, ok := item["created_at"].(time.Time); ok {
			now = createdAt
		}
		args = append(args,
			item["id"],
			item["webhook_id"],
			item["tenant_id"],
			item["company_id"],
			item["event"],
			item["url"],
			item["secret"],
			string(payloadJSON),
			item["status"],
			now,
			queueMaxRetries(item["max_retries"]),
		)
	}
	q := pgkit.FormatSQL(`
		INSERT INTO webhook_delivery_queue (
			id, webhook_id, tenant_id, company_id, event, url, secret, payload, status, created_at, updated_at, next_retry_at, max_retries
		)
		SELECT v.id, v.webhook_id, v.tenant_id, v.company_id, v.event, v.url, v.secret, v.payload, v.status, v.created_at, v.created_at, v.created_at, v.max_retries
		FROM (VALUES %s) AS v(id, webhook_id, tenant_id, company_id, event, url, secret, payload, status, created_at, max_retries)
		ON CONFLICT (id) DO NOTHING
	`, pgkit.LiteralSQL(strings.Join(placeholders, ", "))).SQL()
	_, err := postgres.Querier(ctx, r.pool).Exec(ctx, q, args...)
	return err
}

// queueMaxRetries keeps the per-row retry budget inside the column's CHECK
// (1..4), defaulting to 4.
func queueMaxRetries(v any) int {
	n, ok := v.(int)
	if !ok || n < 1 || n > 4 {
		return 4
	}
	return n
}

// ClaimPendingQueueItems atomically claims up to limit pending delivery rows.
// Those of the waiting webhooks stay in the queue, except the ones that were
// queued before tooOld.
func (r *Repository) ClaimPendingQueueItems(ctx context.Context, limit int, waiting []string, tooOld time.Time) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 10
	}
	return r.claimQueueItems(ctx, limit, `q.attempts <= q.max_retries AND q.next_retry_at <= NOW()
				AND (q.webhook_id <> ALL(COALESCE($2::text[], '{}')) OR q.created_at < $3)`, "next_retry_at", waiting, tooOld)
}

// ClaimPastBudget claims exhausted deliveries for dead-lettering after lost leases.
func (r *Repository) ClaimPastBudget(ctx context.Context, limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 50
	}
	return r.claimQueueItems(ctx, limit, "q.attempts > q.max_retries", "updated_at")
}

// claimQueueItems leaves the deliveries of a closed workspace or company where
// they are: they go out when it is open again, or go with it.
func (r *Repository) claimQueueItems(ctx context.Context, limit int, eligibility, orderColumn string, args ...any) ([]map[string]any, error) {
	// Materialize the locking selection exactly once. A joined subquery can
	// be evaluated again for each row under RLS, exceeding the claim limit.
	rows, err := postgres.Querier(ctx, r.pool).Query(ctx, `
		WITH picked AS MATERIALIZED (
			SELECT q.id
			FROM webhook_delivery_queue q
			JOIN tenants t ON t.id = q.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true) AND NOT COALESCE(t.archived, false)
			JOIN companies c ON c.id = q.company_id AND c.tenant_id = q.tenant_id AND c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)
			WHERE q.status = 'pending' AND q.deleted_at IS NULL AND `+eligibility+`
			ORDER BY q.`+orderColumn+` ASC, q.id ASC
			FOR UPDATE OF q SKIP LOCKED
			LIMIT $1
		)
		UPDATE webhook_delivery_queue q
		SET status = 'processing', updated_at = NOW()
		FROM picked
		WHERE q.id = picked.id
		RETURNING row_to_json(q)
	`, append([]any{limit}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var row map[string]any
		if err := json.Unmarshal(raw, &row); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ReleaseStaleProcessing resets rows stuck in processing longer than
// staleAfter: the worker that claimed them died (a crash, a deploy, a panic)
// before recording an outcome. The lost claim counts as an attempt, so a
// delivery that takes its worker down every time runs out of budget, is no
// longer claimed for delivery and is handled by ClaimPastBudget
// instead of being retried every few minutes forever.
func (r *Repository) ReleaseStaleProcessing(ctx context.Context, staleAfter time.Duration) error {
	_, err := postgres.Querier(ctx, r.pool).Exec(ctx, `
		UPDATE webhook_delivery_queue
		SET status = 'pending', attempts = attempts + 1, updated_at = NOW()
		WHERE status = 'processing'
		  AND updated_at < $1
		  AND deleted_at IS NULL
	`, time.Now().Add(-staleAfter))
	return err
}
