package catalog

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/service"
)

type skuListService struct {
	service.Service
	rows        []map[string]any
	lastFilters map[string]any
}

func (s *skuListService) List(_ context.Context, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	s.lastFilters = filters
	var out []map[string]any
	for _, row := range s.rows {
		if row["sku"] == filters["sku"] {
			out = append(out, row)
		}
	}
	return out, int64(len(out)), nil
}

func TestCatalogLookupPort_SKULookupsFilterBySKU(t *testing.T) {
	svc := &skuListService{rows: []map[string]any{{"id": "p-deep", "sku": "SKU-900", "name": "Deep product"}}}
	port := NewCatalogLookupPort(svc, nil)

	info, err := port.GetProductBySKU(context.Background(), "SKU-900")
	if err != nil || info.ProductID != "p-deep" {
		t.Fatalf("GetProductBySKU = %#v, %v", info, err)
	}
	if svc.lastFilters["sku"] != "SKU-900" {
		t.Fatalf("expected a sku filter, got %#v", svc.lastFilters)
	}
}
