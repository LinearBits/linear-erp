package crud

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCompositeService_List(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := &stubCRUDRepo{}
	bus := events.NewBus()
	cs := NewCompositeService(EntityConfig{
		EntityName: "Product",
	}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})

	_, _, err := cs.List(ctx, map[string]any{}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
}

func TestCompositeService_Create(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()

	var eventReceived bool
	bus.Subscribe("Product:created", "test", func(ctx context.Context, e events.Event) error {
		eventReceived = true
		return nil
	})

	cs := NewCompositeService(EntityConfig{
		EntityName:   "Product",
		EventCreated: "Product:created",
	}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})

	payload := map[string]any{"name": "New Product"}
	_, err := cs.Create(ctx, payload)
	if err != nil {
		t.Fatal(err)
	}

	if !eventReceived {
		t.Error("expected Product:created event, but none received")
	}
}

func TestSoftDelete(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := &stubCRUDRepo{created: make(map[string]map[string]any)}
	bus := events.NewBus()

	cfg := EntityConfig{
		EntityName:      "Product",
		SoftDeleteField: "deleted_at",
	}
	cs := NewCompositeService(cfg, repo, bus, nil, testutil.BusOutbox{Bus: bus}, testutil.NoOpTxManager{})

	// Create
	_, _ = cs.Create(ctx, map[string]any{"id": "p1", "name": "Soft Product"})

	// Delete (should soft delete)
	err := cs.Delete(ctx, "p1")
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}

	// Verify repo has it with deleted_at set
	repoItem, _ := repo.Get(ctx, "Product", "p1")
	if repoItem["deleted_at"] == nil {
		t.Error("expected deleted_at to be set in repo")
	}

	// Verify Get fails (NotFound)
	_, err = cs.Get(ctx, "p1")
	if err == nil {
		t.Error("expected error getting soft-deleted item, but got nil")
	}
}

type stubCRUDRepo struct {
	created map[string]map[string]any
}

func (s *stubCRUDRepo) List(
	_ context.Context,
	_ string,
	_ map[string]any,
	_, _ int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (s *stubCRUDRepo) ListData(_ context.Context, _ string, _ map[string]any, _, _ int32) ([]map[string]any, error) {
	return nil, nil
}

func (s *stubCRUDRepo) ListForUpdate(
	_ context.Context,
	_ string,
	_ map[string]any,
	_, _ int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (s *stubCRUDRepo) ListWithCursor(
	_ context.Context,
	_ string,
	_ map[string]any,
	_ int32,
	_ string,
) ([]map[string]any, int64, int64, error) {
	return nil, 0, 0, nil
}

func (s *stubCRUDRepo) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if s.created != nil {
		if m, ok := s.created[entity]; ok && m["id"] == id {
			return m, nil
		}
	}
	return nil, errors.New("not found")
}

func (s *stubCRUDRepo) Create(_ context.Context, entity string, payload map[string]any) (map[string]any, error) {
	out := make(map[string]any)
	for k, v := range payload {
		out[k] = v
	}
	if s.created != nil {
		s.created[entity] = out
	}
	return out, nil
}

func (s *stubCRUDRepo) Update(_ context.Context, entity, id string, payload map[string]any) (map[string]any, error) {
	if s.created != nil {
		if m, ok := s.created[entity]; ok && m["id"] == id {
			for k, v := range payload {
				m[k] = v
			}
			return m, nil
		}
	}
	return payload, nil
}

func (s *stubCRUDRepo) Delete(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

func (s *stubCRUDRepo) HardDelete(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

func (s *stubCRUDRepo) Archive(_ context.Context, _, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (s *stubCRUDRepo) Restore(_ context.Context, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (s *stubCRUDRepo) Void(_ context.Context, _, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (s *stubCRUDRepo) Search(_ context.Context, _ string, _ string, _ []string, _ int32) ([]map[string]any, error) {
	return nil, nil
}

func (s *stubCRUDRepo) SearchPage(
	_ context.Context,
	_ string,
	_ string,
	_ []string,
	_, _ int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (s *stubCRUDRepo) SearchPageData(
	_ context.Context,
	_ string,
	_ string,
	_ []string,
	_, _ int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (s *stubCRUDRepo) SearchCount(_ context.Context, _ string, _ string, _ []string) (int64, error) {
	return 0, nil
}

func (s *stubCRUDRepo) Count(_ context.Context, _ string, _ map[string]any) (int64, error) {
	return 0, nil
}

func (s *stubCRUDRepo) QueryEntityPage(
	_ context.Context,
	_ string,
	_ plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	return plugincaps.QueryPageResult{}, nil
}

func (s *stubCRUDRepo) QueryEntityData(_ context.Context, _ string, _ plugincaps.QueryPageParams) ([]map[string]any, error) {
	return nil, nil
}

func (s *stubCRUDRepo) CountEntity(_ context.Context, _ string, _ plugincaps.QueryPageParams) (int64, error) {
	return 0, nil
}

func (s *stubCRUDRepo) QueryAnalytical(
	context.Context,
	string,
	plugincaps.Pagination,
	map[string]any,
	[]plugincaps.GroupOption,
	[]plugincaps.AggregationOption,
) ([]map[string]any, error) {
	return nil, nil
}

func (s *stubCRUDRepo) Sum(_ context.Context, _, _ string, _ map[string]any) (float64, error) {
	return 0, nil
}

func (s *stubCRUDRepo) MaxUpdatedAt(_ context.Context, _ string, _ map[string]any) (*time.Time, error) {
	return nil, nil
}

func (s *stubCRUDRepo) ResolveRegisterHome(context.Context, string) (string, string, error) {
	return "", "", nil
}
