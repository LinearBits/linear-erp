package audit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type createCall struct {
	ctx     context.Context
	entity  string
	payload map[string]any
}

type captureRepo struct {
	created   chan createCall
	createErr error
}

func (r *captureRepo) List(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	items, err := r.ListData(ctx, entity, filters, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	return items, 0, nil
}

func (r *captureRepo) ListData(_ context.Context, _ string, _ map[string]any, _, _ int32) ([]map[string]any, error) {
	return nil, nil
}

func (r *captureRepo) Count(_ context.Context, _ string, _ map[string]any) (int64, error) {
	return 0, nil
}

func (r *captureRepo) ListForUpdate(
	_ context.Context,
	_ string,
	_ map[string]any,
	_, _ int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (r *captureRepo) ListWithCursor(
	_ context.Context,
	_ string,
	_ map[string]any,
	_ int32,
	_ string,
) ([]map[string]any, int64, int64, error) {
	return nil, 0, 0, nil
}

func (r *captureRepo) Get(_ context.Context, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (r *captureRepo) Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error) {
	if r.createErr != nil {
		return nil, r.createErr
	}
	select {
	case r.created <- createCall{ctx: ctx, entity: entity, payload: payload}:
	default:
	}
	return payload, nil
}

func (r *captureRepo) Update(_ context.Context, _, _ string, _ map[string]any) (map[string]any, error) {
	return nil, nil
}

func (r *captureRepo) Delete(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

func (r *captureRepo) HardDelete(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

func (r *captureRepo) Archive(_ context.Context, _, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (r *captureRepo) Restore(_ context.Context, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (r *captureRepo) Void(_ context.Context, _, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (r *captureRepo) Search(_ context.Context, _ string, _ string, _ []string, _ int32) ([]map[string]any, error) {
	return nil, nil
}

func (r *captureRepo) SearchPage(
	_ context.Context,
	_ string,
	_ string,
	_ []string,
	_, _ int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (r *captureRepo) SearchPageData(
	_ context.Context,
	_ string,
	_ string,
	_ []string,
	_, _ int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (r *captureRepo) SearchCount(_ context.Context, _ string, _ string, _ []string) (int64, error) {
	return 0, nil
}

func (r *captureRepo) QueryEntityPage(
	_ context.Context,
	_ string,
	_ plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	return plugincaps.QueryPageResult{}, nil
}

func (r *captureRepo) QueryEntityData(_ context.Context, _ string, _ plugincaps.QueryPageParams, _ func(map[string]any) error) error {
	return nil
}

func (r *captureRepo) CountEntity(_ context.Context, _ string, _ plugincaps.QueryPageParams) (int64, error) {
	return 0, nil
}

func (r *captureRepo) QueryAnalytical(
	ctx context.Context,
	entity string,
	opts plugincaps.Pagination,
	filters map[string]any,
	groupBy []plugincaps.GroupOption,
	aggregations []plugincaps.AggregationOption,
) ([]map[string]any, error) {
	return nil, nil
}

func (r *captureRepo) Sum(_ context.Context, _, _ string, _ map[string]any) (float64, error) {
	return 0, nil
}

func (r *captureRepo) MaxUpdatedAt(_ context.Context, _ string, _ map[string]any) (*time.Time, error) {
	return nil, nil
}

func (r *captureRepo) ResolveRegisterHome(_ context.Context, _ string) (string, string, error) {
	return "", "", errors.New("not found")
}

func TestWriter_Write_UsesTenantScopeFallbackAndWorkerPropagatesScope(t *testing.T) {
	repo := &captureRepo{created: make(chan createCall, 1)}
	pool := NewWorkerPool(repo, 1, 8)
	pool.Start()
	t.Cleanup(func() {
		_ = pool.Shutdown(context.Background())
	})

	w := NewWriter(repo, pool)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "user-1",
	})
	ctx = logging.WithRequestID(ctx, "req-1")

	w.Write(ctx, "Product", "prod-1", "create", map[string]any{"name": "Phone"})

	select {
	case call := <-repo.created:
		scope := tenant.FromContext(call.ctx)
		if scope.TenantID != "tenant-1" {
			t.Fatalf("scope tenant_id=%q, want tenant-1", scope.TenantID)
		}
		if scope.CompanyID != "company-1" {
			t.Fatalf("scope company_id=%q, want company-1", scope.CompanyID)
		}
		if scope.UserID != "user-1" {
			t.Fatalf("scope user_id=%q, want user-1", scope.UserID)
		}
		if got := logging.TenantIDFromContext(call.ctx); got != "tenant-1" {
			t.Fatalf("logging tenant_id=%q, want tenant-1", got)
		}
		if got := logging.CompanyIDFromContext(call.ctx); got != "company-1" {
			t.Fatalf("logging company_id=%q, want company-1", got)
		}
		if got := logging.UserIDFromContext(call.ctx); got != "user-1" {
			t.Fatalf("logging user_id=%q, want user-1", got)
		}
		if got := logging.RequestIDFromContext(call.ctx); got != "req-1" {
			t.Fatalf("logging request_id=%q, want req-1", got)
		}
		if call.entity != auditLogEntity {
			t.Fatalf("entity=%q, want %q", call.entity, auditLogEntity)
		}
		if got, _ := call.payload["tenant_id"].(string); got != "tenant-1" {
			t.Fatalf("payload tenant_id=%q, want tenant-1", got)
		}
		if got, _ := call.payload["company_id"].(string); got != "company-1" {
			t.Fatalf("payload company_id=%q, want company-1", got)
		}
		if got, _ := call.payload["actor_id"].(string); got != "user-1" {
			t.Fatalf("payload actor_id=%q, want user-1", got)
		}
		if got, _ := call.payload["entity_type"].(string); got != "Product" {
			t.Fatalf("payload entity_type=%q, want Product", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for audit repo.Create call")
	}
}

func TestWriter_Write_WithoutScopeSkipsAuditWrite(t *testing.T) {
	repo := &captureRepo{created: make(chan createCall, 1)}
	pool := NewWorkerPool(repo, 1, 8)
	pool.Start()
	t.Cleanup(func() {
		_ = pool.Shutdown(context.Background())
	})

	w := NewWriter(repo, pool)
	w.Write(context.Background(), "Product", "prod-2", "update", map[string]any{"name": "No Scope"})

	select {
	case <-repo.created:
		t.Fatal("expected audit write to be skipped when scope is missing")
	case <-time.After(150 * time.Millisecond):
		// expected: no write attempted
	}
}

func TestWorkerPool_TracksFailedWrites(t *testing.T) {
	repo := &captureRepo{
		created:   make(chan createCall, 1),
		createErr: errors.New("boom"),
	}
	pool := NewWorkerPool(repo, 1, 8)
	pool.Start()
	t.Cleanup(func() {
		_ = pool.Shutdown(context.Background())
	})

	ok := pool.Submit(WorkItem{
		Payload: map[string]any{"id": "a1"},
	})
	if !ok {
		t.Fatal("expected submit to succeed")
	}

	require.Eventually(t, func() bool {
		return pool.Stats().Failed > 0
	}, 2*time.Second, 25*time.Millisecond, "expected failed counter to increment after repo.Create error")
}

var _ entitystore.EntityRepository = (*captureRepo)(nil)
