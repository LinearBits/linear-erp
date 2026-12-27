package service

import (
	"context"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type leaveTypeCRUD struct {
	plugincaps.CRUDPort
	rows []map[string]any
}

func (c *leaveTypeCRUD) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return c.rows, int64(len(c.rows)), nil
}

func (c *leaveTypeCRUD) Create(_ context.Context, _ string, row map[string]any) (map[string]any, error) {
	c.rows = append(c.rows, row)
	return row, nil
}

func TestSeedDefaultLeaveTypes(t *testing.T) {
	repo, told := &leaveTypeCRUD{}, recordAnnouncements(t)
	for range 2 {
		if err := SeedDefaultLeaveTypes(context.Background(), repo, "t1", "c1"); err != nil {
			t.Fatal(err)
		}
	}
	if len(repo.rows) != len(defaultLeaveTypes) {
		t.Fatalf("%d leave types after two runs, want %d", len(repo.rows), len(defaultLeaveTypes))
	}
	told.want(t, "LeaveType", slices.Repeat([]string{"created active"}, len(defaultLeaveTypes))...)
	own := &leaveTypeCRUD{rows: []map[string]any{{"name": "Holiday"}}}
	if err := SeedDefaultLeaveTypes(context.Background(), own, "t1", "c1"); err != nil || len(own.rows) != 1 {
		t.Fatalf("a company with its own leave types got more: %v, %v", own.rows, err)
	}
}
