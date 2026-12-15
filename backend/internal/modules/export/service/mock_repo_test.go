package service

import (
	"context"
	"errors"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type mockExportRepo struct {
	plugincaps.CRUDPort
	listFunc func(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

func (m *mockExportRepo) List(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	if m.listFunc != nil {
		return m.listFunc(ctx, entity, filters, limit, offset)
	}
	return nil, 0, nil
}

func (m *mockExportRepo) ListForUpdate(
	context.Context,
	string,
	map[string]any,
	int32,
	int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (m *mockExportRepo) ListWithCursor(
	context.Context,
	string,
	map[string]any,
	int32,
	string,
) ([]map[string]any, int64, int64, error) {
	return nil, 0, 0, nil
}

func (m *mockExportRepo) Get(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

func (m *mockExportRepo) Create(context.Context, string, map[string]any) (map[string]any, error) {
	return nil, nil
}

func (m *mockExportRepo) Update(context.Context, string, string, map[string]any) (map[string]any, error) {
	return nil, nil
}

func (m *mockExportRepo) Delete(context.Context, string, string) (bool, error) { return false, nil }

func (m *mockExportRepo) HardDelete(context.Context, string, string) (bool, error) { return false, nil }

func (m *mockExportRepo) Archive(context.Context, string, string, string) (map[string]any, error) {
	return nil, nil
}

func (m *mockExportRepo) Restore(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

func (m *mockExportRepo) Void(context.Context, string, string, string) (map[string]any, error) {
	return nil, nil
}

func (m *mockExportRepo) Search(context.Context, string, string, []string, int32) ([]map[string]any, error) {
	return nil, nil
}

func (m *mockExportRepo) ListData(context.Context, string, map[string]any, int32, int32) ([]map[string]any, error) {
	return nil, nil
}

func (m *mockExportRepo) Count(context.Context, string, map[string]any) (int64, error) {
	return 0, nil
}

func (m *mockExportRepo) SearchPage(
	context.Context,
	string,
	string,
	[]string,
	int32,
	int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (m *mockExportRepo) SearchPageData(
	context.Context,
	string,
	string,
	[]string,
	int32,
	int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (m *mockExportRepo) SearchCount(context.Context, string, string, []string) (int64, error) {
	return 0, nil
}

func (m *mockExportRepo) QueryEntityPage(
	context.Context,
	string,
	plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	return plugincaps.QueryPageResult{}, nil
}

func (m *mockExportRepo) QueryEntityData(
	context.Context,
	string,
	plugincaps.QueryPageParams,
) ([]map[string]any, error) {
	return nil, nil
}

func (m *mockExportRepo) CountEntity(context.Context, string, plugincaps.QueryPageParams) (int64, error) {
	return 0, nil
}

func (m *mockExportRepo) QueryAnalytical(
	context.Context,
	string,
	plugincaps.Pagination,
	map[string]any,
	[]plugincaps.GroupOption,
	[]plugincaps.AggregationOption,
) ([]map[string]any, error) {
	return []map[string]any{}, nil
}

func (m *mockExportRepo) Sum(context.Context, string, string, map[string]any) (float64, error) {
	return 0, nil
}

func (m *mockExportRepo) MaxUpdatedAt(context.Context, string, map[string]any) (*time.Time, error) {
	return nil, nil
}

func (m *mockExportRepo) ResolveRegisterHome(context.Context, string) (string, string, error) {
	return "", "", errors.New("not found")
}
