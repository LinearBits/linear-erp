package plugincaps

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type callRecorder struct {
	calls []string
	fail  string
}

func (r *callRecorder) call(format string, args ...any) error {
	call := fmt.Sprintf(format, args...)
	r.calls = append(r.calls, call)
	if call == r.fail {
		return errors.New("refused")
	}
	return nil
}

func (r *callRecorder) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if id == "gone" {
		_ = r.call("get %s %s", entity, id)
		return nil, apperr.NotFound(entity, id)
	}
	return map[string]any{"id": id}, r.call("get %s %s", entity, id)
}

func (r *callRecorder) ListData(_ context.Context, entity string, filters map[string]any, limit, _ int32) ([]map[string]any, error) {
	return []map[string]any{{"id": "l1"}, {"id": "l2"}}, r.call("list %s %v %d", entity, filters, limit)
}

func (r *callRecorder) ListForUpdate(_ context.Context, entity string, filters map[string]any, limit, _ int32) ([]map[string]any, int64, error) {
	return []map[string]any{{"id": "locked"}}, 1, r.call("lock %s %v %d", entity, filters, limit)
}

func (r *callRecorder) Sum(_ context.Context, entity, column string, _ map[string]any) (float64, error) {
	return 7, r.call("sum %s %s", entity, column)
}

func (r *callRecorder) Create(_ context.Context, entity string, _ map[string]any) (map[string]any, error) {
	return nil, r.call("create %s", entity)
}

func (r *callRecorder) Update(_ context.Context, entity, id string, _ map[string]any) (map[string]any, error) {
	return nil, r.call("update %s %s", entity, id)
}

// A port that cannot batch gets the same reads as single calls, in order; a
// missing row is an empty result, not an error.
func TestReadEachWithoutABatcher(t *testing.T) {
	port := &callRecorder{}
	got, err := ReadEach(context.Background(), port, []EntityRead{
		{Entity: "Product", ID: "p1"},
		{Entity: "Product", ID: "gone"},
		{Entity: "StockLevel", Filters: map[string]any{"a": 1}, Limit: 1, Lock: true},
		{Entity: "StockLevel", Filters: map[string]any{"b": 2}, Limit: 9},
		{Entity: "StockLevel", Sum: "quantity_on_hand"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"get Product p1", "get Product gone", "lock StockLevel map[a:1] 1", "list StockLevel map[b:2] 9", "sum StockLevel quantity_on_hand"}
	if !reflect.DeepEqual(port.calls, want) {
		t.Fatalf("calls = %q, want %q", port.calls, want)
	}
	if got[0].Row()["id"] != "p1" || got[1].Row() != nil || got[2].Row()["id"] != "locked" || len(got[3].Rows) != 2 || got[4].Sum != 7 {
		t.Fatalf("results = %+v", got)
	}
}

// A blank id must not turn a read of one row into a list of any.
func TestReadEachRefusesAListWithoutFilters(t *testing.T) {
	port := &callRecorder{}
	if _, err := ReadEach(context.Background(), port, []EntityRead{{Entity: "Product", ID: ""}}); err == nil || len(port.calls) != 0 {
		t.Fatalf("err = %v, calls = %q", err, port.calls)
	}
}

func TestGetEachTellsEntitiesApart(t *testing.T) {
	port := &callRecorder{}
	product, variant := EntityRef{"Product", "x"}, EntityRef{"ProductVariant", "x"}
	rows, err := GetEach(context.Background(), port, []EntityRef{variant, product, {"ProductVariant", ""}, {"Product", "gone"}, product})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"get ProductVariant x", "get Product x", "get Product gone"}; !reflect.DeepEqual(port.calls, want) {
		t.Fatalf("calls = %q, want %q", port.calls, want)
	}
	if len(rows) != 2 || rows[product] == nil || rows[variant] == nil {
		t.Fatalf("rows = %v", rows)
	}
}

func TestWriteEachStopsAtTheWriteThatFails(t *testing.T) {
	port := &callRecorder{fail: "update StockLevel s1"}
	failed, err := WriteEach(context.Background(), port, []EntityWrite{
		{Entity: "StockLevel"}, {Entity: "StockLevel", ID: "s1"}, {Entity: "StockMovement"},
	})
	if err == nil || failed != 1 || len(port.calls) != 2 {
		t.Fatalf("failed = %d, err = %v, calls = %q", failed, err, port.calls)
	}
}
