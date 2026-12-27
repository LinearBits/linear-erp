//go:build integration

package webhooks

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	webhookrepo "github.com/LinearBits/linear-erp/internal/modules/webhooks/repository"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/service"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestWebhookQueueClaimsAreBoundedAndExclusive(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, hookID := uuid.NewString(), "wh-claim-"+uuid.NewString()[:8], uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "Webhook claim", "Webhook claim")
	if _, err := admin.Exec(ctx, `
		INSERT INTO webhooks (id, tenant_id, company_id, url, secret, events, status)
		VALUES ($1, $2, $3, 'https://example.invalid/hook', '', '["*"]', 'active')`, hookID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM webhook_delivery_queue WHERE webhook_id = $1`, hookID)
		_, _ = admin.Exec(context.Background(), `DELETE FROM webhooks WHERE id = $1`, hookID)
	})

	for _, attempts := range []int{0, 0, 5, 5} {
		if _, err := admin.Exec(ctx, `
			INSERT INTO webhook_delivery_queue (
				id, webhook_id, tenant_id, company_id, event, url, secret, payload, status, attempts, max_retries, next_retry_at
			) VALUES ($1, $2, $3, $4, 'sale.created', 'https://example.invalid/hook', '', '{}', 'pending', $5, 4, NOW())`,
			uuid.NewString(), hookID, tenantID, companyID, attempts); err != nil {
			t.Fatal(err)
		}
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "tenant_admin"})
	repo := webhookrepo.New(testutil.OpenIntegrationRLSDBPool(t, ctx))
	pending := func(ctx context.Context, limit int) ([]map[string]any, error) {
		return repo.ClaimPendingQueueItems(ctx, limit, nil, time.Time{})
	}
	for _, claim := range []func(context.Context, int) ([]map[string]any, error){pending, repo.ClaimPastBudget} {
		first, err := claim(ctx, 1)
		if err != nil || len(first) != 1 {
			t.Fatalf("first claim returned %d rows: %v", len(first), err)
		}
		second, err := claim(ctx, 1)
		if err != nil || len(second) != 1 || second[0]["id"] == first[0]["id"] {
			t.Fatalf("second claim did not return a distinct row, count=%d: %v", len(second), err)
		}
		remaining, err := claim(ctx, 1)
		if err != nil || len(remaining) != 0 {
			t.Fatalf("claim returned %d previously claimed rows: %v", len(remaining), err)
		}
	}
}

// What was queued before a workspace or one of its companies closed is not sent
// while it is closed, does not hold up anybody else's, and waits for it to open.
func TestWebhookQueueWaitsForAClosedWorkspace(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}
	queued := map[string]string{} // tenant → its delivery
	seed := func(name string) (tenantID, companyID string) {
		tenantID, companyID = uuid.NewString(), "wh-closed-"+uuid.NewString()[:8]
		testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, name, name)
		hookID := uuid.NewString()
		exec(`INSERT INTO webhooks (id, tenant_id, company_id, url, secret, events, status)
			VALUES ($1, $2, $3, 'https://example.invalid/hook', '', '["*"]', 'active')`, hookID, tenantID, companyID)
		queued[tenantID] = uuid.NewString()
		exec(`INSERT INTO webhook_delivery_queue (id, webhook_id, tenant_id, company_id, event, url, secret, payload, status, next_retry_at)
			VALUES ($1, $2, $3, $4, 'sale.created', 'https://example.invalid/hook', '', '{}', 'pending', NOW() - interval '1 day')`,
			queued[tenantID], hookID, tenantID, companyID)
		t.Cleanup(func() {
			_, _ = admin.Exec(context.Background(), `DELETE FROM webhook_delivery_queue WHERE webhook_id = $1`, hookID)
			_, _ = admin.Exec(context.Background(), `DELETE FROM webhooks WHERE id = $1`, hookID)
		})
		return tenantID, companyID
	}
	suspended, _ := seed("Suspended")
	deleted, _ := seed("Deleted")
	withClosedCompany, closedCompany := seed("Closed company")
	open, _ := seed("Open")
	exec(`UPDATE tenants SET is_active = false WHERE id = $1`, suspended)
	exec(`UPDATE tenants SET deleted_at = NOW() WHERE id = $1`, deleted)
	exec(`UPDATE companies SET is_active = false WHERE id = $1`, closedCompany)

	// The worker reads the queue of every workspace.
	repo := webhookrepo.New(testutil.OpenIntegrationRLSDBPool(t, ctx))
	claimed := func() map[string]bool {
		t.Helper()
		rows, err := repo.ClaimPendingQueueItems(tenant.BypassContext(ctx), 1000, nil, time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		ids := map[string]bool{}
		for _, row := range rows {
			ids[row["id"].(string)] = true
		}
		return ids
	}
	got := claimed()
	if !got[queued[open]] || got[queued[suspended]] || got[queued[deleted]] || got[queued[withClosedCompany]] {
		t.Fatalf("claimed %v, want only the open workspace's of %v", got, queued)
	}
	exec(`UPDATE tenants SET is_active = true WHERE id = $1`, suspended)
	exec(`UPDATE companies SET is_active = true WHERE id = $1`, closedCompany)
	got = claimed()
	if !got[queued[suspended]] || !got[queued[withClosedCompany]] || got[queued[deleted]] || got[queued[open]] {
		t.Fatalf("after they opened again: claimed %v of %v", got, queued)
	}
}

// An event is queued for the company's webhook, the worker attempts it, logs
// the attempt and schedules the retry, and a webhook disabled or deleted
// afterwards gets nothing more: all as the RLS-bound role, against the real
// tables. The webhook's URL is a private address, so the attempt is refused
// before any network call.
func TestWebhookDeliveryPersistsAgainstPostgres(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), "wh-it-"+uuid.NewString()[:8]
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "Webhook IT", "Webhook IT")
	// The webhook entities as this plugin declares them, and the revision
	// table the system plugin owns (a webhook update records a revision).
	entitywire.ManifestEntities([]pluginkit.Manifest{
		webhooksManifest,
		pluginkit.New("webhooks_it").Title("Webhooks IT").EntityWithPolicy("entityrevisions", "entity_revisions", pluginkit.FlagStandardIsolation).Build(),
	})

	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(entityrepo.NewPostgresEntityRepository(pool)),
		DB:       pool,
		TxMgr:    typedrepo.NewTxManager(pool),
		EventBus: events.NewBus(),
		Config:   testutil.Config(),
	}))

	hookID := uuid.NewString()
	seed, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = seed.Rollback(ctx) }()
	// The secret is unreadable on purpose: the hook is only looked up, and the
	// delivery is signed with the queued copy.
	if _, err := seed.Exec(ctx, `
		INSERT INTO webhooks (id, tenant_id, company_id, url, secret, events, status)
		VALUES ($1, $2, $3, 'http://10.0.0.1/hook', '', '["*"]', 'active')`, hookID, tenantID, companyID); err != nil {
		t.Fatalf("seed webhook: %v", err)
	}
	if err := seed.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = admin.Exec(c, `DELETE FROM webhook_logs WHERE webhook_id = $1`, hookID)
		_, _ = admin.Exec(c, `DELETE FROM webhook_delivery_queue WHERE webhook_id = $1`, hookID)
		_, _ = admin.Exec(c, `DELETE FROM webhooks WHERE id = $1`, hookID)
	})

	payload := map[string]any{"event_id": uuid.NewString(), "company_id": companyID, "entity_id": "s-1"}
	for i := 0; i < 2; i++ { // an outbox redelivery of the event queues nothing more
		if err := svc.DeliverWebhook(ctx, tenantID, "sale.created", payload); err != nil {
			t.Fatalf("queue delivery %d: %v", i, err)
		}
	}
	queue := func() (rows, attempts int, status string) {
		t.Helper()
		if err := admin.QueryRow(ctx, `
			SELECT count(*), COALESCE(max(attempts), 0), COALESCE(max(status), '')
			FROM webhook_delivery_queue WHERE webhook_id = $1 AND tenant_id = $2 AND company_id = $3`,
			hookID, tenantID, companyID).Scan(&rows, &attempts, &status); err != nil {
			t.Fatal(err)
		}
		return rows, attempts, status
	}
	if rows, attempts, status := queue(); rows != 1 || attempts != 0 || status != "pending" {
		t.Fatalf("queued rows=%d attempts=%d status=%q, want one pending delivery", rows, attempts, status)
	}

	workerCtx, stop := context.WithCancel(ctx)
	defer stop()
	go svc.StartDeliveryWorker(workerCtx)
	t.Cleanup(svc.StopDeliveryWorker)

	waitFor(t, "the first attempt to be recorded", func() bool { _, attempts, _ := queue(); return attempts == 1 })
	if _, _, status := queue(); status != "pending" {
		t.Fatalf("queue status after a failed attempt = %q, want pending for the retry", status)
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-webhooks", Role: "tenant_admin"})
	logs, err := svc.GetWebhookLogs(scoped, types.GetWebhookLogsRequest{WebhookID: hookID})
	if err != nil || len(logs.Items) != 1 {
		t.Fatalf("delivery logs = %+v, err %v, want the failed attempt", logs.Items, err)
	}
	if l := logs.Items[0]; l.Success || l.Attempt != 1 || l.CompanyID != companyID || l.ErrorMessage == "" {
		t.Fatalf("delivery log = %+v", l)
	}

	// A delivery out of retries is dead-lettered with its payload and leaves
	// the queue; the first delivery is parked meanwhile.
	if _, err := admin.Exec(ctx, `UPDATE webhook_delivery_queue SET next_retry_at = NOW() + interval '1 hour' WHERE webhook_id = $1`, hookID); err != nil {
		t.Fatal(err)
	}
	lastID := uuid.NewString()
	if _, err := admin.Exec(ctx, `
		INSERT INTO webhook_delivery_queue (id, webhook_id, tenant_id, company_id, event, url, secret, payload, status, attempts, max_retries, next_retry_at)
		VALUES ($1, $2, $3, $4, 'sale.voided', 'http://10.0.0.1/hook', '', '{"entity_id": "s-2"}', 'pending', 4, 4, NOW() - interval '1 minute')`,
		lastID, hookID, tenantID, companyID); err != nil {
		t.Fatalf("seed last attempt: %v", err)
	}
	waitFor(t, "the last attempt to be dead-lettered", func() bool {
		var left int
		if err := admin.QueryRow(ctx, `SELECT count(*) FROM webhook_delivery_queue WHERE id = $1`, lastID).Scan(&left); err != nil {
			t.Fatal(err)
		}
		return left == 0
	})
	dead, err := svc.ListDeadLetterLogs(scoped, types.ListDeadLetterLogsRequest{})
	var deadLetter types.WebhookLogRecord
	for _, l := range dead.Items {
		if l.WebhookID == hookID {
			deadLetter = l
		}
	}
	if err != nil || deadLetter.Event != "sale.voided" || deadLetter.Attempt != 5 || deadLetter.PayloadSnapshot["entity_id"] != "s-2" {
		t.Fatalf("dead letter = %+v, err %v", deadLetter, err)
	}
	// Retrying it is a new, logged attempt (refused here, like the first). A
	// retry the endpoint did not accept is an answer with its reason, not an error.
	retried, err := svc.RetryDeadLetter(scoped, types.RetryDeadLetterRequest{LogID: deadLetter.ID})
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if retried.Success || retried.Message == "" {
		t.Fatalf("retry to the unreachable test address = %+v, want a refusal with its reason", retried)
	}
	if logs, err := svc.GetWebhookLogs(scoped, types.GetWebhookLogsRequest{WebhookID: hookID}); err != nil || len(logs.Items) != 3 {
		t.Fatalf("logs after the dead letter and its retry = %d, err %v, want 3", len(logs.Items), err)
	}

	// Disabled: the parked retry is dropped unsent, and a dead letter cannot be retried.
	if _, err := svc.UpdateWebhook(scoped, types.UpdateWebhookRequest{WebhookID: hookID, Status: "disabled"}); err != nil {
		t.Fatalf("disable webhook: %v", err)
	}
	makeDue(ctx, t, admin, hookID)
	waitFor(t, "the queued retry to be dropped", func() bool { rows, _, _ := queue(); return rows == 0 })
	if _, err := svc.RetryDeadLetter(scoped, types.RetryDeadLetterRequest{LogID: deadLetter.ID}); !apperr.IsBadRequest(err) {
		t.Fatalf("retry to a disabled webhook: %v, want a refusal", err)
	}
	if logs, err := svc.GetWebhookLogs(scoped, types.GetWebhookLogsRequest{WebhookID: hookID}); err != nil || len(logs.Items) != 3 {
		t.Fatalf("a disabled webhook was attempted again: %d logs, err %v", len(logs.Items), err)
	}

	t.Run("directory and delivery history", func(t *testing.T) {
		oldHook := uuid.NewString()
		if _, err := admin.Exec(ctx, `
			INSERT INTO webhooks (id, tenant_id, company_id, url, secret, events, status, created_at)
			SELECT CASE WHEN n=1 THEN $1 ELSE $1 || '-' || n END,
			       $2, $3, 'https://example.invalid/registry-fixture-' || n, 'fixture',
			       CASE WHEN n=1 THEN '["fixture.uncommon"]' ELSE '["fixture.common"]' END::jsonb,
			       'disabled', TIMESTAMPTZ '2005-01-01' + n * INTERVAL '1 minute'
			FROM generate_series(1, 103) AS n`, oldHook, tenantID, companyID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			cleanup := context.Background()
			_, _ = admin.Exec(cleanup, `DELETE FROM webhook_logs WHERE webhook_id = $1`, oldHook)
			_, _ = admin.Exec(cleanup, `DELETE FROM webhooks WHERE tenant_id = $2 AND (id = $1 OR id LIKE $1 || '-%')`, oldHook, tenantID)
		})
		first, err := svc.ListWebhooks(scoped, types.ListWebhooksRequest{Query: "registry-fixture", Size: 100})
		if err != nil || first.Total != 103 || len(first.Items) != 100 || first.Items[0].Secret != "" {
			t.Fatalf("directory page = (%d, %d), err %v", first.Total, len(first.Items), err)
		}
		old, err := svc.ListWebhooks(scoped, types.ListWebhooksRequest{WebhookID: oldHook, Size: 1})
		if err != nil || len(old.Items) != 1 || old.Items[0].ID != oldHook {
			t.Fatalf("direct link = %+v, err %v", old, err)
		}
		found, err := svc.ListWebhooks(scoped, types.ListWebhooksRequest{Query: "fixture.uncommon", Size: 25})
		if err != nil || found.Total != 1 || len(found.Items) != 1 || found.Items[0].ID != oldHook {
			t.Fatalf("event search = %+v, err %v", found, err)
		}

		oldLog := uuid.NewString()
		if _, err := admin.Exec(ctx, `
			INSERT INTO webhook_logs (id, webhook_id, tenant_id, company_id, url, event, status_code, success, attempt, error_message, duration_ms, dead_letter, payload_snapshot, created_at)
			SELECT CASE WHEN n=1 THEN $1 ELSE $1 || '-' || n END,
			       $2, $3, $4, 'https://example.invalid/registry-fixture-1',
			       CASE WHEN n=1 THEN 'fixture.uncommon' ELSE 'fixture.common' END,
			       CASE WHEN n=1 THEN 503 ELSE 204 END, n<>1, 1, '', 10, n=1,
			       '{"test":"snapshot"}'::jsonb, TIMESTAMPTZ '2005-01-01' + n * INTERVAL '1 minute'
			FROM generate_series(1, 57) AS n`, oldLog, oldHook, tenantID, companyID); err != nil {
			t.Fatal(err)
		}
		batch, err := svc.GetWebhookLogs(scoped, types.GetWebhookLogsRequest{WebhookID: oldHook, Page: 2, Size: 50, Summary: true})
		if err != nil || batch.Total != 57 || len(batch.Items) != 7 || batch.Items[6].ID != oldLog || batch.Items[6].PayloadSnapshot != nil {
			t.Fatalf("history page = %+v, err %v", batch, err)
		}
		outcome, err := svc.GetWebhookLogs(scoped, types.GetWebhookLogsRequest{WebhookID: oldHook, Outcome: "dead_letter", Query: "503", Summary: true})
		if err != nil || outcome.Total != 1 || len(outcome.Items) != 1 || outcome.Items[0].ID != oldLog {
			t.Fatalf("delivery search = %+v, err %v", outcome, err)
		}
		failed, err := svc.GetWebhookLogs(scoped, types.GetWebhookLogsRequest{WebhookID: oldHook, Query: "failed", Summary: true})
		if err != nil || failed.Total != 1 || len(failed.Items) != 1 || failed.Items[0].ID != oldLog {
			t.Fatalf("failed status search = %+v, err %v", failed, err)
		}
		detail, err := svc.GetWebhookLogs(scoped, types.GetWebhookLogsRequest{WebhookID: oldHook, LogID: oldLog, Size: 1})
		if err != nil || len(detail.Items) != 1 || detail.Items[0].PayloadSnapshot["test"] != "snapshot" {
			t.Fatalf("delivery details = %+v, err %v", detail, err)
		}
		unrelated, err := svc.GetWebhookLogs(scoped, types.GetWebhookLogsRequest{WebhookID: hookID, LogID: oldLog, Size: 1})
		if err != nil || len(unrelated.Items) != 0 {
			t.Fatalf("unrelated delivery = %+v, err %v", unrelated, err)
		}
	})

	// Deleted: it reads as not found, including for a second delete.
	if _, err := svc.DeleteWebhook(scoped, types.DeleteWebhookRequest{WebhookID: hookID}); err != nil {
		t.Fatalf("delete webhook: %v", err)
	}
	if _, err := svc.DeleteWebhook(scoped, types.DeleteWebhookRequest{WebhookID: hookID}); !apperr.IsNotFound(err) {
		t.Fatalf("second delete: %v, want not found", err)
	}
	if _, err := svc.UpdateWebhook(scoped, types.UpdateWebhookRequest{WebhookID: hookID, Status: "active"}); !apperr.IsNotFound(err) {
		t.Fatalf("update of a deleted webhook: %v, want not found", err)
	}
}

func makeDue(ctx context.Context, t *testing.T, admin *pgxpool.Pool, hookID string) {
	t.Helper()
	if _, err := admin.Exec(ctx, `UPDATE webhook_delivery_queue SET next_retry_at = NOW() - interval '1 minute' WHERE webhook_id = $1`, hookID); err != nil {
		t.Fatal(err)
	}
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if done() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
