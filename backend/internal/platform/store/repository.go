// Package store holds the typed persistence contract shared by module
// repositories: the base entity fields, list and filter options, and the
// generic repository interface.
package store

import "context"

// QueryOptions controls paging, sorting, filtering and grouping for List.
type QueryOptions struct {
	Pagination   Pagination
	Sort         []SortOption
	Filters      []FilterOption
	GroupBy      []GroupOption
	Aggregations []AggregationOption
}

// Repository is the typed CRUD contract for one tenant-scoped entity.
type Repository[T any] interface {
	Create(ctx context.Context, model *T) error
	GetByID(ctx context.Context, tenantID, companyID, id string) (*T, error)
	Update(ctx context.Context, model *T) error
	Delete(ctx context.Context, tenantID, companyID, id string) error
	List(ctx context.Context, tenantID, companyID string, options QueryOptions) (ListResult[T], error)
	Count(ctx context.Context, tenantID, companyID string, filters []FilterOption) (int64, error)
	Sum(ctx context.Context, tenantID, companyID, field string, filters []FilterOption) (float64, error)
	Exists(ctx context.Context, tenantID, companyID, id string) (bool, error)
	BulkCreate(ctx context.Context, items []T) error
	BulkUpdate(ctx context.Context, items []T) error
}
