package testutil

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

// Typed Repository Implementations (remain mostly unchanged but now delegating to tenant-aware MockEntityRepository)

// NewMockGenericRepository returns a typed repository over one entity of m.
func NewMockGenericRepository[T any](m *MockEntityRepository, entity string) *MockGenericRepository[T] {
	return &MockGenericRepository[T]{MockEntityRepository: m, entity: entity}
}

type MockGenericRepository[T any] struct {
	*MockEntityRepository
	entity string
}

func (r *MockGenericRepository[T]) Create(ctx context.Context, model *T) error {
	raw, err := json.Marshal(model)
	if err != nil {
		return err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	_, err = r.MockEntityRepository.Create(ctx, r.entity, m)
	return err
}

func (r *MockGenericRepository[T]) GetByID(ctx context.Context, tenantID, companyID, id string) (*T, error) {
	raw, err := r.MockEntityRepository.Get(ctx, r.entity, id)
	if err != nil {
		return nil, err
	}
	var out T
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *MockGenericRepository[T]) Update(ctx context.Context, model *T) error {
	b, err := json.Marshal(model)
	if err != nil {
		return err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	id, ok := m["id"].(string)
	if !ok {
		if idVal := m["id"]; idVal != nil {
			id = fmt.Sprintf("%v", idVal)
		}
	}
	if id == "" {
		return fmt.Errorf("mock_repository: missing or invalid id in model")
	}
	_, err = r.MockEntityRepository.Update(ctx, r.entity, id, m)
	return err
}

func (r *MockGenericRepository[T]) Delete(ctx context.Context, tenantID, companyID, id string) error {
	_, err := r.MockEntityRepository.Delete(ctx, r.entity, id)
	return err
}

func (r *MockGenericRepository[T]) List(
	ctx context.Context,
	tenantID, companyID string,
	options store.QueryOptions,
) (store.ListResult[T], error) {
	filters := map[string]any{"tenant_id": tenantID, "company_id": companyID}
	for _, f := range options.Filters {
		key := f.Field
		if f.Op != "" && f.Op != "eq" {
			key = key + "_" + f.Op
		}
		filters[key] = f.Value
	}
	items, total, err := r.MockEntityRepository.List(
		ctx,
		r.entity,
		filters,
		options.Pagination.Limit,
		options.Pagination.Offset,
	)
	if err != nil {
		return store.ListResult[T]{}, err
	}
	out := make([]T, 0, len(items))
	for _, it := range items {
		var t T
		b, err := json.Marshal(it)
		if err != nil {
			return store.ListResult[T]{}, err
		}
		if err := json.Unmarshal(b, &t); err != nil {
			return store.ListResult[T]{}, err
		}
		out = append(out, t)
	}
	return store.ListResult[T]{Items: out, Total: total}, nil
}

func (r *MockGenericRepository[T]) Count(
	ctx context.Context,
	tenantID, companyID string,
	filters []store.FilterOption,
) (int64, error) {
	f := map[string]any{"tenant_id": tenantID, "company_id": companyID}
	for _, filter := range filters {
		key := filter.Field
		if filter.Op != "" && filter.Op != "eq" {
			key = key + "_" + filter.Op
		}
		f[key] = filter.Value
	}
	return r.MockEntityRepository.Count(ctx, r.entity, f)
}

func (r *MockGenericRepository[T]) Sum(
	ctx context.Context,
	tenantID, companyID, field string,
	filters []store.FilterOption,
) (float64, error) {
	return 0, nil
}

func (r *MockGenericRepository[T]) Exists(ctx context.Context, tenantID, companyID, id string) (bool, error) {
	_, err := r.MockEntityRepository.Get(ctx, r.entity, id)
	return err == nil, nil
}

func (r *MockGenericRepository[T]) BulkCreate(ctx context.Context, items []T) error {
	for _, it := range items {
		if err := r.Create(ctx, &it); err != nil {
			return err
		}
	}
	return nil
}

func (r *MockGenericRepository[T]) BulkUpdate(ctx context.Context, items []T) error {
	for _, it := range items {
		if err := r.Update(ctx, &it); err != nil {
			return err
		}
	}
	return nil
}
