package catalog

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// NewCatalogProductSnapshotPort creates the catalog.product_snapshot capability adapter.
func NewCatalogProductSnapshotPort(repo plugincaps.CRUDPort) plugincaps.CatalogProductSnapshotPort {
	return &catalogProductSnapshotAdapter{repo: repo}
}

type catalogProductSnapshotAdapter struct {
	repo plugincaps.CRUDPort
}

func (a *catalogProductSnapshotAdapter) GetProductSnapshot(ctx context.Context, productID string) (*plugincaps.ProductSnapshot, error) {
	row, err := a.repo.Get(ctx, "Product", productID)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, fmt.Errorf("get product snapshot %s: %w", productID, err)
	}
	if row == nil {
		return &plugincaps.ProductSnapshot{ProductID: productID, Exists: false}, nil
	}
	allowNegative, _ := row["allow_negative_stock"].(bool)
	tracked, _ := row["track_inventory"].(bool)
	variants, err := a.repo.ListData(ctx, "ProductVariant", map[string]any{"product_id": productID, "__skip_total": true}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("list variants of %s: %w", productID, err)
	}
	return &plugincaps.ProductSnapshot{
		ProductID:          productID,
		Name:               conv.AsString(row["name"]),
		AllowNegativeStock: allowNegative,
		TrackInventory:     tracked,
		HasVariants:        len(variants) > 0,
		Exists:             true,
	}, nil
}

func (a *catalogProductSnapshotAdapter) GetVariantSnapshot(ctx context.Context, variantID string) (*plugincaps.VariantSnapshot, error) {
	row, err := a.repo.Get(ctx, "ProductVariant", variantID)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, fmt.Errorf("get variant snapshot %s: %w", variantID, err)
	}
	if row == nil {
		return &plugincaps.VariantSnapshot{VariantID: variantID, Exists: false}, nil
	}
	allowNegative, _ := row["allow_negative_stock"].(bool)
	return &plugincaps.VariantSnapshot{
		VariantID:          variantID,
		ProductID:          conv.AsString(row["product_id"]),
		Name:               conv.AsString(row["name"]),
		AllowNegativeStock: allowNegative,
		Exists:             true,
	}, nil
}

func (a *catalogProductSnapshotAdapter) ProductExists(ctx context.Context, productID string) (bool, error) {
	row, err := a.repo.Get(ctx, "Product", productID)
	if err != nil && !apperr.IsNotFound(err) {
		return false, err
	}
	return row != nil, nil
}

var _ plugincaps.CatalogProductSnapshotPort = (*catalogProductSnapshotAdapter)(nil)
