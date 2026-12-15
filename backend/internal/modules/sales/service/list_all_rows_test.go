package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type cappedPagingCRUD struct {
	plugincaps.CRUDPort
	rows  []map[string]any
	calls int
}

func (p *cappedPagingCRUD) List(_ context.Context, _ string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	p.calls++
	if p.calls > 5 {
		return nil, 0, fmt.Errorf("repeated capped page")
	}
	start := int(offset)
	if start > 500 {
		start = 500
	}
	if condition, ok := filters["id"].(map[string]any); ok {
		cursor, _ := condition["$gt"].(string)
		start = 0
		for start < len(p.rows) && p.rows[start]["id"].(string) <= cursor {
			start++
		}
	}
	if start >= len(p.rows) {
		return nil, int64(len(p.rows)), nil
	}
	end := min(start+int(limit), len(p.rows))
	return p.rows[start:end], int64(len(p.rows)), nil
}

func TestListAllRowsDoesNotRepeatCappedOffsets(t *testing.T) {
	rows := make([]map[string]any, 1200)
	for i := range rows {
		rows[i] = map[string]any{"id": fmt.Sprintf("row-%04d", i)}
	}
	port := &cappedPagingCRUD{rows: rows}
	got, err := listAllRows(context.Background(), port, "Return", map[string]any{"sale_id": "sale-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(rows) || got[len(got)-1]["id"] != rows[len(rows)-1]["id"] {
		t.Fatalf("scanned %d rows, want %d through %v", len(got), len(rows), rows[len(rows)-1]["id"])
	}
}

func TestListAllRows_PagesPast500(t *testing.T) {
	rows := make([]map[string]any, 0, 510)
	for i := 0; i < 510; i++ {
		rows = append(rows, map[string]any{"id": fmt.Sprintf("row-%04d", i)})
	}
	got, err := listAllRows(context.Background(), &cappedPagingCRUD{rows: rows}, "Return", map[string]any{"sale_id": "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 510 {
		t.Fatalf("got %d rows, want 510", len(got))
	}
}
