package jobs

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestStartSessionCleanup_CancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	StartSessionCleanup(ctx, testutil.NewMockEntityRepository(), nil, time.Hour, nil, nil)
}

func TestRunSessionCleanupTick_UnlockFailureDoesNotPublishCompletion(t *testing.T) {
	ctx, events := newJobEventTestContext()
	health := NewJobHealthStore()
	runSessionCleanupTick(
		ctx,
		nil,
		health,
		time.Minute,
		unlockFailingJobLock(errors.New("unlock failed")),
		func(context.Context, *slog.Logger) bool { return false },
	)

	if events.has("job.session_cleanup.completed") {
		t.Fatal("session cleanup completion was published before advisory unlock succeeded")
	}
	if got := health.Statuses()["session-cleanup"]; got != "recent_failure" {
		t.Fatalf("health status = %q, want recent_failure", got)
	}
}

type scopeListCall struct {
	ctx    context.Context
	entity string
}

// scopeRecordingRepo wraps the mock and records List calls with their context.
type scopeRecordingRepo struct {
	entitystore.EntityRepository
	mock  *testutil.MockEntityRepository
	calls *[]scopeListCall
}

func (r *scopeRecordingRepo) List(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	*r.calls = append(*r.calls, scopeListCall{ctx: ctx, entity: entity})
	return r.EntityRepository.List(ctx, entity, filters, limit, offset)
}

var _ entitystore.EntityRepository = (*scopeRecordingRepo)(nil)

func TestRunSessionCleanupForAllScopes_scopesTenantScopedLists(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Tenant", map[string]any{"id": "ten-a"})
	mock.Seed("Company", map[string]any{"id": "co-b", "tenant_id": "ten-a"})

	var calls []scopeListCall
	repo := &scopeRecordingRepo{EntityRepository: mock, mock: mock, calls: &calls}

	runSessionCleanupForAllScopes(context.Background(), repo, slog.Default(), nil)

	want := map[string]tenant.Scope{
		"UserSession":    {TenantID: "ten-a", CompanyID: "co-b"},
		"CashierSession": {TenantID: "ten-a", CompanyID: "co-b"},
	}
	for entity, w := range want {
		var got *tenant.Scope
		for _, c := range calls {
			if c.entity != entity {
				continue
			}
			sc := tenant.FromContext(c.ctx)
			if sc.TenantID == w.TenantID && sc.CompanyID == w.CompanyID {
				got = &sc
				break
			}
		}
		if got == nil {
			t.Fatalf(
				"entity %s: want List ctx scope tenant_id=%q company_id=%q; calls=%+v",
				entity,
				w.TenantID,
				w.CompanyID,
				calls,
			)
		}
	}
}
