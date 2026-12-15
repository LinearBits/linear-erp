package repository

import (
	"context"
	"testing"
)

func TestProductVariantWhere(t *testing.T) {
	filters := map[string]any{
		"product_id": "00adf424-88b1-47c9-927b-4feb91009634",
		"tenant_id":  "t1",
		"company_id": "c1",
	}
	whereSQL, args, err := compileEntityFilterQuery(context.Background(), "ProductVariant", filters, 1)
	if err != nil {
		t.Fatalf("Error: %v", err)
	}
	t.Logf("SQL: %s", whereSQL)
	t.Logf("Args: %v", args)
}
