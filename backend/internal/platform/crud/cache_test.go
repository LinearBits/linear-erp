package crud

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A row written behind the service's back (domain services write through the
// repository) must be visible on the next Get: single rows are never cached.
func TestCRUDService_GetAlwaysReadsRepository(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	repo := &cacheStubRepo{data: map[string]map[string]map[string]any{
		"Product": {"t1:p1": {"id": "p1", "name": "Before"}},
	}}
	cs := NewCompositeService(EntityConfig{EntityName: "Product"}, repo, events.NewBus(), rdb, testutil.BusOutbox{}, testutil.NoOpTxManager{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1"})

	if _, err := cs.Get(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	repo.data["Product"]["t1:p1"] = map[string]any{"id": "p1", "name": "After"}
	got, err := cs.Get(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if got["name"] != "After" {
		t.Fatalf("Get served a stale row: %#v", got)
	}
	if keys := mr.Keys(); len(keys) != 0 {
		t.Fatalf("Get wrote cache keys %v", keys)
	}
}

type cacheStubRepo struct {
	created map[string]map[string]any
	data    map[string]map[string]map[string]any
}

func (s *cacheStubRepo) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	if s.data != nil {
		key := scope.TenantID + ":" + id
		if m, ok := s.data[entity][key]; ok {
			return m, nil
		}
	}
	if s.created != nil {
		if m, ok := s.created[entity]; ok && m["id"] == id {
			return m, nil
		}
	}
	return nil, fmt.Errorf("not found")
}

func (s *cacheStubRepo) List(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (s *cacheStubRepo) ListData(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (s *cacheStubRepo) ListWithCursor(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit int32,
	cursor string,
) ([]map[string]any, int64, int64, error) {
	return nil, 0, 0, nil
}

func (s *cacheStubRepo) ListForUpdate(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (s *cacheStubRepo) Count(ctx context.Context, entity string, filters map[string]any) (int64, error) {
	return 0, nil
}

func (s *cacheStubRepo) Search(
	ctx context.Context,
	entity, query string,
	fields []string,
	limit int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (s *cacheStubRepo) SearchPage(
	ctx context.Context,
	entity, query string,
	fields []string,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (s *cacheStubRepo) SearchPageData(
	ctx context.Context,
	entity, query string,
	fields []string,
	limit, offset int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (s *cacheStubRepo) SearchCount(ctx context.Context, entity, query string, fields []string) (int64, error) {
	return 0, nil
}

func (s *cacheStubRepo) Sum(ctx context.Context, entity, column string, filters map[string]any) (float64, error) {
	return 0, nil
}

func (s *cacheStubRepo) MaxUpdatedAt(ctx context.Context, entity string, filters map[string]any) (*time.Time, error) {
	return nil, nil
}

func (s *cacheStubRepo) Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error) {
	return payload, nil
}

func (s *cacheStubRepo) Update(ctx context.Context, entity, id string, payload map[string]any) (map[string]any, error) {
	return payload, nil
}

func (s *cacheStubRepo) Delete(ctx context.Context, entity, id string) (bool, error) {
	return true, nil
}

func (s *cacheStubRepo) HardDelete(ctx context.Context, entity, id string) (bool, error) {
	return true, nil
}

func (s *cacheStubRepo) Archive(ctx context.Context, entity, id, reason string) (map[string]any, error) {
	return nil, nil
}

func (s *cacheStubRepo) Restore(ctx context.Context, entity, id string) (map[string]any, error) {
	return nil, nil
}

func (s *cacheStubRepo) Void(ctx context.Context, entity, id, reason string) (map[string]any, error) {
	return nil, nil
}

func (s *cacheStubRepo) QueryEntityPage(
	ctx context.Context,
	entity string,
	params plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	return plugincaps.QueryPageResult{}, nil
}

func (s *cacheStubRepo) QueryEntityData(ctx context.Context, entity string, params plugincaps.QueryPageParams) ([]map[string]any, error) {
	return nil, nil
}

func (s *cacheStubRepo) CountEntity(
	ctx context.Context,
	entity string,
	params plugincaps.QueryPageParams,
) (int64, error) {
	return 0, nil
}

func (s *cacheStubRepo) QueryAnalytical(
	context.Context,
	string,
	plugincaps.Pagination,
	map[string]any,
	[]plugincaps.GroupOption,
	[]plugincaps.AggregationOption,
) ([]map[string]any, error) {
	return nil, nil
}

func (s *cacheStubRepo) ResolveRegisterHome(ctx context.Context, registerID string) (string, string, error) {
	return "", "", nil
}
