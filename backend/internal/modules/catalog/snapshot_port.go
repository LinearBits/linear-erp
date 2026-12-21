package catalog

import (
	"cmp"
	"context"
	"fmt"
	"slices"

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
	snaps, err := a.GetSnapshots(ctx, []string{productID}, nil)
	if err != nil {
		return nil, err
	}
	return cmp.Or(snaps.Products[productID], productSnapshot(productID, nil, false)), nil
}

func (a *catalogProductSnapshotAdapter) GetVariantSnapshot(ctx context.Context, variantID string) (*plugincaps.VariantSnapshot, error) {
	snaps, err := a.GetSnapshots(ctx, nil, []string{variantID})
	if err != nil {
		return nil, err
	}
	return cmp.Or(snaps.Variants[variantID], variantSnapshot(variantID, nil)), nil
}

func (a *catalogProductSnapshotAdapter) GetSnapshots(ctx context.Context, productIDs, variantIDs []string) (plugincaps.CatalogSnapshots, error) {
	productIDs, variantIDs = namedIDs(productIDs), namedIDs(variantIDs)
	reads := make([]plugincaps.EntityRead, 0, 2*len(productIDs)+len(variantIDs))
	for _, id := range productIDs {
		reads = append(reads,
			plugincaps.EntityRead{Entity: "Product", ID: id},
			plugincaps.EntityRead{Entity: "ProductVariant", Filters: map[string]any{"product_id": id, "__skip_total": true}, Limit: 1})
	}
	for _, id := range variantIDs {
		reads = append(reads, plugincaps.EntityRead{Entity: "ProductVariant", ID: id})
	}
	found, err := plugincaps.ReadEach(ctx, a.repo, reads)
	if err != nil {
		return plugincaps.CatalogSnapshots{}, fmt.Errorf("read catalog snapshots: %w", err)
	}
	out := plugincaps.CatalogSnapshots{
		Products: make(map[string]*plugincaps.ProductSnapshot, len(productIDs)),
		Variants: make(map[string]*plugincaps.VariantSnapshot, len(variantIDs)),
	}
	for i, id := range productIDs {
		out.Products[id] = productSnapshot(id, found[2*i].Row(), len(found[2*i+1].Rows) > 0)
	}
	for i, id := range variantIDs {
		out.Variants[id] = variantSnapshot(id, found[2*len(productIDs)+i].Row())
	}
	return out, nil
}

func namedIDs(ids []string) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return id == "" })
}

func productSnapshot(id string, row map[string]any, hasVariants bool) *plugincaps.ProductSnapshot {
	if row == nil {
		return &plugincaps.ProductSnapshot{ProductID: id}
	}
	allowNegative, _ := row["allow_negative_stock"].(bool)
	tracked, _ := row["track_inventory"].(bool)
	return &plugincaps.ProductSnapshot{
		ProductID:          id,
		Name:               conv.AsString(row["name"]),
		AllowNegativeStock: allowNegative,
		TrackInventory:     tracked,
		HasVariants:        hasVariants,
		Exists:             true,
	}
}

func variantSnapshot(id string, row map[string]any) *plugincaps.VariantSnapshot {
	if row == nil {
		return &plugincaps.VariantSnapshot{VariantID: id}
	}
	allowNegative, _ := row["allow_negative_stock"].(bool)
	return &plugincaps.VariantSnapshot{
		VariantID:          id,
		ProductID:          conv.AsString(row["product_id"]),
		Name:               conv.AsString(row["name"]),
		AllowNegativeStock: allowNegative,
		Exists:             true,
	}
}

func (a *catalogProductSnapshotAdapter) ProductExists(ctx context.Context, productID string) (bool, error) {
	row, err := a.repo.Get(ctx, "Product", productID)
	if err != nil && !apperr.IsNotFound(err) {
		return false, err
	}
	return row != nil, nil
}

var _ plugincaps.CatalogProductSnapshotPort = (*catalogProductSnapshotAdapter)(nil)
