package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type infinitePageCRUD struct {
	plugincaps.CRUDPort
	page []map[string]any
}

func (c infinitePageCRUD) ListData(context.Context, string, map[string]any, int32, int32) ([]map[string]any, error) {
	return c.page, nil
}

func TestListAllRows_RespectsContextAndSafetyCeiling(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := listAllRows(canceled, infinitePageCRUD{}, "StockLevel", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	orig := valuationMaxRows
	valuationMaxRows = pagination.InternalScanBatch
	t.Cleanup(func() { valuationMaxRows = orig })
	full := make([]map[string]any, pagination.InternalScanBatch)
	_, err := listAllRows(context.Background(), infinitePageCRUD{page: full}, "StockLevel", nil)
	if err == nil || !strings.Contains(err.Error(), "safety row limit") {
		t.Fatalf("expected safety row limit error, got %v", err)
	}
}
