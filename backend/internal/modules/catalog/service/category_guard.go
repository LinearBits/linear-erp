package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const categoryParentDepth = 20

func (s *DefaultService) normalizeCategoryCreate(ctx context.Context, data map[string]any) error {
	if err := prepareCategoryWrite(data, false); err != nil {
		return err
	}
	if err := s.rejectCategoryParentCycle(ctx, conv.AsString(data["id"]), data); err != nil {
		return err
	}
	return s.rejectDuplicateCategory(ctx, "", data)
}

func (s *DefaultService) normalizeCategoryUpdate(ctx context.Context, id string, data map[string]any) error {
	if err := prepareCategoryWrite(data, true); err != nil {
		return err
	}
	if err := s.rejectCategoryParentCycle(ctx, id, data); err != nil {
		return err
	}
	return s.rejectDuplicateCategory(ctx, id, data)
}

// refuseCategoryInUse refuses deleting a category that products are filed
// under (as their main category or one of several, archived and deleted
// products included: their rows still point at it) or that has subcategories.
func (s *DefaultService) refuseCategoryInUse(ctx context.Context, id string) error {
	if s.repo == nil {
		return nil
	}
	products, err := s.repo.ListData(ctx, "Product", map[string]any{
		"category_id": id, "include_deleted": true, "include_archived": true, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(products) > 0 {
		return apperr.Conflict("products are filed under this category; move them to another category first")
	}
	children, err := s.repo.ListData(ctx, "Category", map[string]any{"parent_id": id, "__skip_total": true}, 1, 0)
	if err != nil {
		return err
	}
	if len(children) > 0 {
		return apperr.Conflict("this category has subcategories; move or delete them first")
	}
	return nil
}

// rejectDuplicateCategory refuses a second live category with the same name
// under the same parent, before the unique index does it with a raw message.
func (s *DefaultService) rejectDuplicateCategory(ctx context.Context, id string, data map[string]any) error {
	name := strings.TrimSpace(conv.AsString(data["name"]))
	if name == "" {
		return nil
	}
	parent, set := data["parent_id"]
	if !set && id != "" {
		stored, err := s.repo.Get(ctx, "Category", id)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		parent = stored["parent_id"]
	}
	parentID := strings.TrimSpace(conv.AsString(parent))
	return s.rejectDuplicateFields(ctx, "Category", id, data, []uniqueField{{
		field:   "name",
		message: "a category with this name already exists here",
		same: func(row map[string]any) bool {
			return strings.TrimSpace(conv.AsString(row["parent_id"])) == parentID
		},
	}})
}

func prepareCategoryWrite(data map[string]any, update bool) error {
	if data == nil {
		return apperr.Validation("category data is required")
	}
	if _, ok := data["status"]; ok {
		return apperr.Validation("a category has no status; use is_active")
	}
	if err := entityplugin.RequireTrimmedStrings(data, []entityplugin.TrimmedStringRule{
		{Field: "name", Message: "name is required"},
	}, update); err != nil {
		return err
	}
	return normalizeCategoryActive(data, !update)
}

func normalizeCategoryActive(data map[string]any, create bool) error {
	raw, ok := data["is_active"]
	if !ok {
		if create {
			data["is_active"] = true
		}
		return nil
	}
	active, ok := raw.(bool)
	if !ok {
		return apperr.Validation("is_active must be true or false")
	}
	data["is_active"] = active
	return nil
}

// rejectCategoryParentCycle refuses a category that is its own parent or that
// sits under one of its descendants.
func (s *DefaultService) rejectCategoryParentCycle(ctx context.Context, id string, data map[string]any) error {
	raw, ok := data["parent_id"]
	if !ok || raw == nil {
		return nil
	}
	parentID := strings.TrimSpace(conv.AsString(raw))
	if parentID == "" {
		// A root category: NULL, not "" (the column is a uuid foreign key).
		data["parent_id"] = nil
		return nil
	}
	data["parent_id"] = parentID
	id = strings.TrimSpace(id)
	if id != "" && parentID == id {
		return apperr.Validation("a category cannot be its own parent")
	}
	seen := map[string]struct{}{}
	if id != "" {
		seen[id] = struct{}{}
	}
	current := parentID
	for range categoryParentDepth {
		if _, loop := seen[current]; loop {
			return apperr.Validation("a category cannot be filed under one of its children")
		}
		seen[current] = struct{}{}
		row, err := s.repo.Get(ctx, "Category", current)
		if err != nil {
			if apperr.IsNotFound(err) {
				return apperr.Validation("parent category was not found")
			}
			return err
		}
		next := strings.TrimSpace(conv.AsString(row["parent_id"]))
		if next == "" {
			return nil
		}
		current = next
	}
	return apperr.Validation("category parent chain is too deep")
}
