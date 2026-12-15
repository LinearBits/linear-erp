package crud

import (
	"context"
	"fmt"
	"maps"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// BaseService provides a typed wrapper around CompositeService.
// It handles the conversion between map[string]any and the domain model T.
type BaseService[T any] struct {
	*CompositeService
}

// NewBaseService creates a new BaseService for the given model and config.
func NewBaseService[T any](cs *CompositeService) *BaseService[T] {
	return &BaseService[T]{
		CompositeService: cs,
	}
}

// NewBaseServiceFromDeps creates a new BaseService using standard service dependencies.
func NewBaseServiceFromDeps[T any](cfg EntityConfig, deps pluginkit.ServiceDeps) *BaseService[T] {
	return &BaseService[T]{
		CompositeService: NewCompositeServiceFromDeps(cfg, deps),
	}
}

// ListTyped returns a typed slice of T and total count.
func (s *BaseService[T]) ListTyped(
	ctx context.Context,
	filters map[string]any,
	limit, offset int32,
) ([]T, int64, error) {
	items, total, err := s.List(ctx, filters, limit, offset)
	if err != nil {
		return nil, 0, err
	}

	typedItems, err := conv.ToStructResult[[]T](items)
	if err != nil {
		return nil, 0, fmt.Errorf("map to struct: %w", err)
	}

	return typedItems, total, nil
}

// GetTyped returns a single typed model T.
func (s *BaseService[T]) GetTyped(ctx context.Context, id string) (T, error) {
	var target T
	item, err := s.Get(ctx, id)
	if err != nil {
		return target, err
	}
	if item == nil {
		return target, apperr.NotFound("Entity", id)
	}

	target, err = conv.ToStructResult[T](item)
	if err != nil {
		return target, fmt.Errorf("map to struct: %w", err)
	}

	return target, nil
}

// CreateTyped creates a record and returns the typed model T.
func (s *BaseService[T]) CreateTyped(ctx context.Context, model T) (T, error) {
	var target T
	data, err := conv.ToSingleMap(model)
	if err != nil {
		return target, fmt.Errorf("struct to map: %w", err)
	}

	res, err := s.Create(ctx, data)
	if err != nil {
		return target, err
	}

	target, err = conv.ToStructResult[T](res)
	if err != nil {
		return target, fmt.Errorf("map to struct: %w", err)
	}

	return target, nil
}

// UpdateTyped updates a record and returns the typed model T.
func (s *BaseService[T]) UpdateTyped(ctx context.Context, id string, model T) (T, error) {
	var target T
	data, err := conv.ToSingleMap(model)
	if err != nil {
		return target, fmt.Errorf("struct to map: %w", err)
	}

	res, err := s.Update(ctx, id, data)
	if err != nil {
		return target, err
	}

	target, err = conv.ToStructResult[T](res)
	if err != nil {
		return target, fmt.Errorf("map to struct: %w", err)
	}

	return target, nil
}

// ListRevisions returns a paginated list of revisions matching the filters.
func (s *CRUDService) ListRevisions(
	ctx context.Context,
	filters map[string]any,
	limit, offset int32,
) ([]EntityRevision, int64, error) {
	// Force entity_name scoping rather than trusting the caller, so revisions of
	// other entity types never leak through the generic path.
	if filters == nil {
		filters = make(map[string]any)
	} else {
		filters = maps.Clone(filters)
	}
	filters["entity_name"] = s.cfg.EntityName
	// A revision is its snapshots and changed fields, which the lean list of
	// the revisions table leaves out.
	filters["__full_row"] = true
	filters = pagination.IncludeTotal(filters)

	rows, total, err := s.repo.List(ctx, "entity_revisions", filters, limit, offset)
	if err != nil {
		return nil, 0, err
	}

	revisions, err := conv.ToStructResult[[]EntityRevision](rows)
	if err != nil {
		return nil, 0, fmt.Errorf("map to struct: %w", err)
	}
	return revisions, total, nil
}

// Validate delegates to CompositeService.Validate.
func (s *BaseService[T]) Validate(ctx context.Context, data map[string]any) error {
	return s.CompositeService.Validate(ctx, data)
}

// BatchCreate implements crud.Service.
func (s *BaseService[T]) BatchCreate(ctx context.Context, items []map[string]any) ([]map[string]any, error) {
	return s.CompositeService.BatchCreate(ctx, items)
}

// BatchDelete implements crud.Service.
func (s *BaseService[T]) BatchDelete(ctx context.Context, ids []string) error {
	return s.CompositeService.BatchDelete(ctx, ids)
}
