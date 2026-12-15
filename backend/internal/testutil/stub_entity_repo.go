package testutil

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// StubEntityRepository is an embeddable no-op implementation of
// repository.EntityRepository. Test files can embed it and override
// only the methods they need.
type StubEntityRepository struct{}

func (StubEntityRepository) Get(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

func (StubEntityRepository) List(
	context.Context,
	string,
	map[string]any,
	int32,
	int32,
) ([]map[string]any, int64, error) {
	return []map[string]any{}, 0, nil
}

func (StubEntityRepository) ListData(context.Context, string, map[string]any, int32, int32) ([]map[string]any, error) {
	return []map[string]any{}, nil
}

func (StubEntityRepository) Count(context.Context, string, map[string]any) (int64, error) {
	return 0, nil
}

func (StubEntityRepository) ListWithCursor(
	context.Context,
	string,
	map[string]any,
	int32,
	string,
) ([]map[string]any, int64, int64, error) {
	return []map[string]any{}, 0, 0, nil
}

func (StubEntityRepository) ListForUpdate(
	context.Context,
	string,
	map[string]any,
	int32,
	int32,
) ([]map[string]any, int64, error) {
	return []map[string]any{}, 0, nil
}

func (StubEntityRepository) Search(context.Context, string, string, []string, int32) ([]map[string]any, error) {
	return []map[string]any{}, nil
}

func (StubEntityRepository) SearchPage(
	context.Context,
	string,
	string,
	[]string,
	int32,
	int32,
) ([]map[string]any, int64, error) {
	return []map[string]any{}, 0, nil
}

func (StubEntityRepository) SearchPageData(
	context.Context,
	string,
	string,
	[]string,
	int32,
	int32,
) ([]map[string]any, error) {
	return []map[string]any{}, nil
}

func (StubEntityRepository) SearchCount(context.Context, string, string, []string) (int64, error) {
	return 0, nil
}

func (StubEntityRepository) Sum(context.Context, string, string, map[string]any) (float64, error) {
	return 0, nil
}

func (StubEntityRepository) MaxUpdatedAt(context.Context, string, map[string]any) (*time.Time, error) {
	return nil, nil
}

func (StubEntityRepository) Create(context.Context, string, map[string]any) (map[string]any, error) {
	return nil, nil
}

func (StubEntityRepository) Update(context.Context, string, string, map[string]any) (map[string]any, error) {
	return nil, nil
}

func (StubEntityRepository) Delete(context.Context, string, string) (bool, error) {
	return false, nil
}

func (StubEntityRepository) HardDelete(context.Context, string, string) (bool, error) {
	return false, nil
}

func (StubEntityRepository) QueryEntityPage(
	context.Context,
	string,
	plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	return plugincaps.QueryPageResult{}, nil
}

func (StubEntityRepository) QueryEntityData(ctx context.Context, entity string, params plugincaps.QueryPageParams, cb func(map[string]any) error) error {
	return nil
}

func (StubEntityRepository) CountEntity(context.Context, string, plugincaps.QueryPageParams) (int64, error) {
	return 0, nil
}

func (StubEntityRepository) QueryAnalytical(
	context.Context,
	string,
	plugincaps.Pagination,
	map[string]any,
	[]plugincaps.GroupOption,
	[]plugincaps.AggregationOption,
) ([]map[string]any, error) {
	return []map[string]any{}, nil
}

func (StubEntityRepository) Archive(context.Context, string, string, string) (map[string]any, error) {
	return nil, nil
}

func (StubEntityRepository) Restore(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

func (StubEntityRepository) Void(context.Context, string, string, string) (map[string]any, error) {
	return nil, nil
}

func (StubEntityRepository) ResolveRegisterHome(context.Context, string) (string, string, error) {
	return "", "", apperr.NotFound("register", "stub")
}

var _ repository.EntityRepository = StubEntityRepository{}
