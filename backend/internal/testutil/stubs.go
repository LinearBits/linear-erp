package testutil

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type NoOpRepository[T any] struct{}

func (r NoOpRepository[T]) Create(_ context.Context, _ *T) error                  { return nil }
func (r NoOpRepository[T]) GetByID(_ context.Context, _, _, _ string) (*T, error) { return nil, nil }
func (r NoOpRepository[T]) Update(_ context.Context, _ *T) error                  { return nil }
func (r NoOpRepository[T]) Delete(_ context.Context, _, _, _ string) error        { return nil }

func (r NoOpRepository[T]) List(
	_ context.Context,
	_, _ string,
	_ store.QueryOptions,
) (store.ListResult[T], error) {
	return store.ListResult[T]{}, nil
}

func (r NoOpRepository[T]) Count(_ context.Context, _, _ string, _ []store.FilterOption) (int64, error) {
	return 0, nil
}

func (r NoOpRepository[T]) Sum(_ context.Context, _, _, _ string, _ []store.FilterOption) (float64, error) {
	return 0, nil
}

func (r NoOpRepository[T]) Exists(_ context.Context, _, _, _ string) (bool, error) { return false, nil }
func (r NoOpRepository[T]) BulkCreate(_ context.Context, _ []T) error              { return nil }
func (r NoOpRepository[T]) BulkUpdate(_ context.Context, _ []T) error              { return nil }
