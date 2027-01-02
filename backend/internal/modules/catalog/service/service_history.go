package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func (s *DefaultService) GetProductEditHistory(
	ctx context.Context,
	productID string,
	variantID string,
	includeVariants bool,
) (*types.ProductHistoryResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetProductEditHistory")
	defer span.End()
	if productID == "" {
		return nil, apperr.Validation("product_id is required")
	}
	if _, err := s.products.Get(ctx, productID); err != nil {
		return nil, err
	}
	product, err := s.repo.Get(ctx, "Product", productID)
	if err != nil {
		return nil, err
	}
	if !s.inDataScope(ctx, "Product", product) {
		return nil, apperr.NotFound("product", productID)
	}
	if variantID != "" {
		variant, err := s.repo.Get(ctx, "ProductVariant", variantID)
		if err != nil && !apperr.IsNotFound(err) {
			return nil, err
		}
		if variant == nil || crud.Stringify(variant["product_id"]) != productID {
			return nil, apperr.NotFound("variant", variantID)
		}
	}

	// ListRevisions pins entity_name to the service's own entity, so variant
	// revisions must be read through the variant service.
	const historyLimit = 50
	var revisions []types.EntityRevision
	var total int64
	switch {
	case variantID != "":
		revs, n, err := s.variants.ListRevisions(ctx, map[string]any{"entity_id": variantID}, historyLimit, 0)
		if err != nil {
			return nil, fmt.Errorf("list variant revisions: %w", err)
		}
		revisions, total = revs, n
	case !includeVariants:
		revs, n, err := s.ListRevisions(ctx, map[string]any{"entity_id": productID}, historyLimit, 0)
		if err != nil {
			return nil, fmt.Errorf("list revisions: %w", err)
		}
		revisions, total = revs, n
	default:
		// Unified view: the product's revisions plus its variants' (both carry
		// metadata.product_id), newest first.
		filters := map[string]any{"metadata->>'product_id'": productID}
		productRevs, productTotal, err := s.ListRevisions(ctx, filters, historyLimit, 0)
		if err != nil {
			return nil, fmt.Errorf("list revisions: %w", err)
		}
		variantRevs, variantTotal, err := s.variants.ListRevisions(ctx, filters, historyLimit, 0)
		if err != nil {
			return nil, fmt.Errorf("list variant revisions: %w", err)
		}
		revisions = append(productRevs, variantRevs...)
		total = productTotal + variantTotal
	}
	sort.SliceStable(revisions, func(i, j int) bool {
		return revisions[i].CreatedAt.After(revisions[j].CreatedAt)
	})
	if len(revisions) > historyLimit {
		revisions = revisions[:historyLimit]
	}

	items := make([]types.ProductEditHistory, 0, len(revisions))
	for _, rev := range revisions {
		item, err := revisionToProductEditHistory(rev)
		if err != nil {
			return nil, err
		}
		items = append(items, s.readableHistory(ctx, item))
	}

	return &types.ProductHistoryResponse{
		Items: items,
		Total: int(total),
	}, nil
}

func revisionToProductEditHistory(rev types.EntityRevision) (types.ProductEditHistory, error) {
	var meta map[string]any
	if len(rev.Metadata) > 0 && string(rev.Metadata) != "null" {
		if err := json.Unmarshal(rev.Metadata, &meta); err != nil {
			return types.ProductEditHistory{}, fmt.Errorf("unmarshal revision metadata: %w", err)
		}
	}

	prodID, _ := meta["product_id"].(string)

	var vID string
	if rev.EntityName == "ProductVariant" {
		vID = rev.EntityID
	}

	return types.ProductEditHistory{
		BaseModel:      rev.BaseModel,
		ProductID:      prodID,
		VariantID:      vID,
		EntityType:     strings.ToLower(rev.EntityName),
		EditReason:     rev.EditReason,
		PreviousData:   rev.PreviousData,
		NewData:        rev.NewData,
		RollbackFromID: rev.RollbackFromID,
		IsRollback:     rev.IsRollback,
		EditedBy:       rev.EditedBy,
		ChangedFields:  rev.ChangedFields,
	}, nil
}

func (s *DefaultService) RollbackProductEditHistory(ctx context.Context, historyID string) (*types.ProductEditHistory, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.RollbackProductEditHistory")
	defer span.End()
	id := strings.TrimSpace(historyID)
	if id == "" {
		return nil, apperr.Validation("history_id is required")
	}

	var item *types.ProductEditHistory
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		// A history id may belong to the product or to one of its variants.
		// The function is gated by product:view (listing history); a
		// rollback rewrites the record, so it is checked as an edit of it.
		var owner crud.Service = s
		entity := "Product"
		revs, _, err := s.ListRevisions(txCtx, map[string]any{"id": id}, 1, 0)
		if err == nil && len(revs) == 0 {
			owner, entity = s.variants, "ProductVariant"
			revs, _, err = s.variants.ListRevisions(txCtx, map[string]any{"id": id}, 1, 0)
		}
		if err != nil {
			return err
		}
		if len(revs) == 0 {
			return apperr.NotFound("Revision", id)
		}
		if err := s.requireRollbackAllowed(txCtx, entity, revs[0]); err != nil {
			return err
		}
		res, err := owner.Rollback(txCtx, id)
		if err != nil {
			return err
		}

		// Fetch the latest revision (the one we just created for the rollback)
		entityID := crud.Stringify(res["id"])
		revisions, _, err := owner.ListRevisions(txCtx, map[string]any{"entity_id": entityID}, 1, 0)
		if err != nil {
			return err
		}
		if len(revisions) == 0 {
			return fmt.Errorf("rollback succeeded but failed to fetch history entry")
		}
		revItem, err := revisionToProductEditHistory(revisions[0])
		if err != nil {
			return err
		}
		redacted := s.readableHistory(txCtx, revItem)
		item = &redacted
		return nil
	})

	return item, err
}
