package finance

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// nonNilTypes keeps an absent filter an empty array: pgx sends a nil slice as
// NULL, and cardinality(NULL) is not 0.
func nonNilTypes(types []string) []string {
	if types == nil {
		return []string{}
	}
	return types
}

// RetryPending is a person's retry (the Journals page): every pending
// request, however often it was refused.
func (j *journalRequests) RetryPending(ctx context.Context, sourceTypes []string, limit int) (int, int, error) {
	return j.retryPending(ctx, sourceTypes, limit, 0)
}

// retryPending posts the company's pending requests, oldest first. maxAttempts
// > 0 (the background job) skips the ones refused that often already.
func (j *journalRequests) retryPending(ctx context.Context, sourceTypes []string, limit, maxAttempts int) (int, int, error) {
	tenantID, companyID, err := requestScope(ctx, "")
	if err != nil {
		return 0, 0, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	sourceTypes = nonNilTypes(sourceTypes)
	type pending struct {
		req plugincaps.JournalRequest
	}
	var todo []pending
	err = j.inTx(ctx, func(txCtx context.Context) error {
		rows, err := j.q(txCtx).Query(txCtx, `SELECT source_type, source_id, COALESCE(source_number, ''), request
			FROM journal_post_requests
			WHERE tenant_id = $1 AND company_id = $2 AND status = 'pending' AND request IS NOT NULL
			  AND ($3::int = 0 OR attempts < $3) AND (cardinality($4::text[]) = 0 OR source_type = ANY ($4))
			ORDER BY created_at, id LIMIT $5`, tenantID, companyID, maxAttempts, sourceTypes, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p pending
			var raw []byte
			if err := rows.Scan(&p.req.SourceType, &p.req.SourceID, &p.req.SourceNumber, &raw); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &p.req.Entry); err != nil {
				return fmt.Errorf("decode journal request: %w", err)
			}
			todo = append(todo, p)
		}
		return rows.Err()
	})
	if err != nil {
		return 0, 0, fmt.Errorf("list pending journal requests: %w", err)
	}
	posted := 0
	for _, p := range todo {
		// A kept request's source is not waiting: report the posting.
		out, err := j.postOrQueue(ctx, p.req, true)
		if err != nil {
			return len(todo), posted, err
		}
		if out.Posted {
			posted++
		}
	}
	return len(todo), posted, nil
}

// retryAllPending is the background job: the pending requests of every
// tenant and company with finance on, up to journalRequestRetryScopes of them
// a run, those waiting longest first. Scopes with finance off are skipped
// before the cap, so they never crowd out the ones that can post.
func (j *journalRequests) retryAllPending(ctx context.Context) (int, error) {
	rows, err := j.pool.Query(tenant.BypassContext(ctx), `SELECT tenant_id::text, company_id FROM journal_post_requests
		WHERE status = 'pending' AND request IS NOT NULL AND attempts < $1
		GROUP BY 1, 2 ORDER BY MIN(updated_at), 1, 2`, journalRequestRetryMaxAttempts)
	if err != nil {
		return 0, fmt.Errorf("list pending journal request scopes: %w", err)
	}
	var scopes [][2]string
	for rows.Next() {
		var sc [2]string
		if err := rows.Scan(&sc[0], &sc[1]); err != nil {
			rows.Close()
			return 0, err
		}
		scopes = append(scopes, sc)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	posted, tried := 0, 0
	for _, sc := range scopes {
		if tried >= journalRequestRetryScopes {
			break
		}
		if j.enabled != nil && !j.enabled(ctx, sc[0], sc[1]) {
			continue
		}
		tried++
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: sc[0], CompanyID: sc[1]})
		_, n, err := j.retryPending(scoped, nil, 200, journalRequestRetryMaxAttempts)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "finance.journal_request.retry_scope_failed",
				logging.ErrorAttr(err), slog.String("tenant_id", sc[0]), slog.String("company_id", sc[1]))
			continue
		}
		posted += n
	}
	return posted, nil
}

// LateRequests counts the requests waiting longer than age in companies with
// finance on, for the operator. A company with finance off waits on purpose.
func (j *journalRequests) LateRequests(ctx context.Context, age time.Duration, limit int) (plugincaps.LateJournalRequests, error) {
	var late plugincaps.LateJournalRequests
	rows, err := j.pool.Query(tenant.BypassContext(ctx), `
		SELECT id::text, tenant_id::text, company_id, source_type, created_at, total FROM (
			SELECT id, tenant_id, company_id::text AS company_id, source_type, created_at,
			       count(*) OVER (PARTITION BY tenant_id, company_id) AS total,
			       row_number() OVER (PARTITION BY tenant_id, company_id ORDER BY created_at DESC, id) AS newest
			FROM journal_post_requests
			WHERE status = 'pending' AND created_at < now() - $1 * interval '1 second'
		) pending WHERE newest <= $2 ORDER BY created_at DESC, id`, age.Seconds(), limit)
	if err != nil {
		return late, fmt.Errorf("list late journal requests: %w", err)
	}
	type company struct{ tenantID, id string }
	type lateRequest struct {
		plugincaps.LateJournalRequest
		of company
	}
	byCompany := map[company]int64{}
	var all []lateRequest
	for rows.Next() {
		var req lateRequest
		var total int64
		if err := rows.Scan(&req.ID, &req.TenantID, &req.of.id, &req.SourceType, &req.CreatedAt, &total); err != nil {
			rows.Close()
			return late, err
		}
		req.of.tenantID = req.TenantID
		byCompany[req.of] = total
		all = append(all, req)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return late, err
	}
	for of, total := range byCompany {
		if j.enabled != nil && !j.enabled(ctx, of.tenantID, of.id) {
			delete(byCompany, of)
			continue
		}
		late.Count += total
	}
	for _, req := range all {
		if _, on := byCompany[req.of]; on && len(late.Newest) < limit {
			late.Newest = append(late.Newest, req.LateJournalRequest)
		}
	}
	return late, nil
}

var _ plugincaps.JournalRequestBacklogPort = (*journalRequests)(nil)

// handleOutboxEvent takes a request another suite deferred to the outbox. An
// error makes the outbox retry the delivery.
func (j *journalRequests) handleOutboxEvent(ctx context.Context, ev events.Event) error {
	// Keep the outbox dispatcher's scope (its role lets a system delivery
	// through permission checks; RLS stays confined to the event's tenant),
	// only pinned to the event's tenant and company.
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = ev.TenantID, ev.CompanyID
	ctx = tenant.WithScope(ctx, scope)
	switch ev.Type {
	case journalpost.EventPostRequested:
		req, err := journalpost.DecodeRequest(ev)
		if err != nil {
			return err
		}
		_, err = j.postOrQueue(ctx, req, true)
		return err
	case journalpost.EventReverseRequested:
		rev, err := journalpost.DecodeReversal(ev)
		if err != nil {
			return err
		}
		_, err = j.reverseOrCancel(ctx, rev, true)
		return err
	}
	return nil
}

func firstNonBlank(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
