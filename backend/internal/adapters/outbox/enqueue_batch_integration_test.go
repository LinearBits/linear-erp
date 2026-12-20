//go:build integration

package outbox

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestOutboxEnqueueBatchStoresEachDedupKeyOnce_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	box := NewPostgresOutbox(db.NewRLSPool(testutil.OpenIntegrationRLSPool(t, ctx)))
	tenantID := uuid.NewString()
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: "company-batch"})
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM event_outbox WHERE tenant_id = $1`, tenantID)
	})

	event := func(id, dedupKey string) events.Event {
		return events.Event{
			Type: events.InvoiceOverdue, TenantID: tenantID, CompanyID: "company-batch",
			EntityID: id, DedupKey: dedupKey, Payload: map[string]any{"invoice_number": "№ " + id},
		}
	}
	require.NoError(t, box.Enqueue(ctx, event("single", "key-0")))
	batch := []events.Event{event("no-key-a", ""), event("no-key-b", " ")}
	for i := range enqueueBatchSize + 10 {
		batch = append(batch, event(fmt.Sprintf("inv-%d", i), fmt.Sprintf("key-%d", i)))
	}
	batch = append(batch, event("repeated", "key-1"))
	require.NoError(t, box.EnqueueBatch(ctx, batch))
	require.NoError(t, box.EnqueueBatch(ctx, batch[2:]))

	var rows, keyed, unkeyed int
	require.NoError(t, admin.QueryRow(ctx, `
		SELECT count(*), count(DISTINCT dedup_key), count(*) FILTER (WHERE dedup_key IS NULL)
		FROM event_outbox WHERE tenant_id = $1`, tenantID).Scan(&rows, &keyed, &unkeyed))
	require.Equal(t, enqueueBatchSize+10, keyed)
	require.Equal(t, 2, unkeyed)
	require.Equal(t, keyed+unkeyed, rows)

	const stored = `SELECT event_type, company_id, payload_json, schema_version, created_at IS NOT NULL FROM event_outbox WHERE tenant_id = $1 AND entity_id = $2`
	type row struct {
		eventType, companyID string
		payload              map[string]any
		version              int
		dated                bool
	}
	read := func(id string) (r row) {
		require.NoError(t, admin.QueryRow(ctx, stored, tenantID, id).Scan(&r.eventType, &r.companyID, &r.payload, &r.version, &r.dated))
		return r
	}
	single, batched := read("single"), read("inv-5")
	require.Equal(t, "№ inv-5", batched.payload["invoice_number"])
	batched.payload["invoice_number"] = single.payload["invoice_number"]
	require.Equal(t, single, batched)
}
