//go:build integration

package outbox

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The poller claims one row per dispatch. Under row-level security (the role
// the API runs as) the planner put the pick on the inner side of a nested loop
// and ran it again for every outer row, and each run locked another row: one
// claim leased several events for five minutes and dispatched only the first.
func TestOutboxClaimOfOneRowClaimsOneUnderRLS_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx = tenant.BypassContext(ctx)
	admin := testutil.OpenIntegrationPool(t, ctx)
	restricted := testutil.OpenIntegrationRLSPool(t, ctx)

	evtType := events.Type("test.outbox.claim_one." + uuid.NewString())
	tenantID := uuid.NewString()
	for i := 0; i < 4; i++ {
		if err := NewPostgresOutbox(admin).Enqueue(ctx, events.Event{
			Type: evtType, TenantID: tenantID, CompanyID: "company-claim", EntityID: uuid.NewString(),
			Payload: map[string]any{"k": "v"}, Timestamp: time.Now(),
		}); err != nil {
			t.Fatalf("enqueue: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM `+outboxTable+` WHERE event_type = $1`, string(evtType))
	})

	tx, err := restricted.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	// Rolled back: the claim under test must not lease rows other tests wait on.
	defer func() { _ = tx.Rollback(context.Background()) }()
	// The poller runs on the bypass pool, where no policy applies. Scoping the
	// tenant role to the test's tenant keeps the policy in the plan.
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantID); err != nil {
		t.Fatalf("set tenant: %v", err)
	}

	batch, err := NewPostgresOutbox(restricted).loadPendingRows(ctx, tx, 1)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if len(batch) != 1 {
		t.Fatalf("a claim of one row claimed %d", len(batch))
	}
}
