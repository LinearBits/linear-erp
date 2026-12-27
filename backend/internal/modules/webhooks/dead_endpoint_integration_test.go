//go:build integration

package webhooks

import (
	"context"
	"testing"

	"github.com/google/uuid"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A company whose endpoint is down queues more every hour. The deliveries of
// everybody else must not wait until each of those was put off in its turn.
// The endpoints are private addresses, which count as down before any network
// call.
func TestAnEndpointThatIsDownHoldsUpNobodyElse(t *testing.T) {
	ctx := t.Context()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), "wh-down-"+uuid.NewString()[:8]
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "Webhook down", "Webhook down")
	entitywire.ManifestEntities([]pluginkit.Manifest{webhooksManifest})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}
	hook := func(url string, queued int, since string) string {
		t.Helper()
		id := uuid.NewString()
		t.Cleanup(func() {
			for _, rows := range []string{"webhook_logs WHERE webhook_id", "webhook_delivery_queue WHERE webhook_id", "webhooks WHERE id"} {
				_, _ = admin.Exec(context.WithoutCancel(ctx), `DELETE FROM `+rows+` = $1`, id)
			}
		})
		exec(`INSERT INTO webhooks (id, tenant_id, company_id, url, secret, events, status) VALUES ($1, $2, $3, $4, '', '["*"]', 'active')`,
			id, tenantID, companyID, url)
		exec(`INSERT INTO webhook_delivery_queue (id, webhook_id, tenant_id, company_id, event, url, secret, payload, created_at, next_retry_at)
			SELECT gen_random_uuid()::text, $1, $2, $3, 'sale.created', $4, '', '{}', NOW() - $5::interval, NOW() - $5::interval FROM generate_series(1, $6)`,
			id, tenantID, companyID, url, since, queued)
		return id
	}
	count := func(where, id string) (n int) {
		t.Helper()
		if err := admin.QueryRow(ctx, `SELECT count(*) FROM webhook_delivery_queue WHERE webhook_id = $1 AND `+where, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	const queued = 600
	down := hook("http://10.0.0.1/hook", queued, "1 hour")
	other := hook("http://10.0.0.2/hook", 1, "1 second")
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(entityrepo.NewPostgresEntityRepository(pool)), DB: pool,
		TxMgr: typedrepo.NewTxManager(pool), EventBus: events.NewBus(), Config: testutil.Config(),
	}))
	go svc.StartDeliveryWorker(ctx)
	t.Cleanup(svc.StopDeliveryWorker)

	waitFor(t, "the delivery of another webhook", func() bool { return count("attempts = 1", other) == 1 })
	if n := count("next_retry_at > NOW()", down); n > 50 {
		t.Fatalf("it went out after %d deliveries for the endpoint that is down", n)
	}
	exec(`UPDATE webhook_delivery_queue SET created_at = NOW() - INTERVAL '25 hours'
		WHERE id IN (SELECT id FROM webhook_delivery_queue WHERE webhook_id = $1 AND next_retry_at <= NOW() LIMIT 20)`, down)
	waitFor(t, "the deliveries that waited for a day to be given up", func() bool { return count("TRUE", down) == queued-20 })
}
