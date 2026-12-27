package service

import (
	"context"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Leavers are archived once they are gone; their last pay is still a cost of
// the department they worked in.
func TestDepartmentCosts_AnArchivedLeaverKeepsTheirCostCenter(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = func(entity string, filters map[string]any, items []map[string]any) []map[string]any {
		if filters["include_archived"] != true {
			items = slices.DeleteFunc(slices.Clone(items), func(row map[string]any) bool { return row["archived"] == true })
		}
		return equalityListFilter(entity, filters, items)
	}
	repo.Seed("Department", map[string]any{"id": "kitchen", "company_id": "c1", "cost_center": "KIT", "archived": false})
	repo.Seed("Employee", map[string]any{"id": "left", "company_id": "c1", "department_id": "kitchen", "archived": true})
	slips := []map[string]any{{"id": "s1", "employee_id": "left", "gross_pay": 1000.0, "net_pay": 1000.0}}
	costs, err := departmentCosts(context.Background(), crud.NewCRUDPort(repo), nil, "t1", "c1", map[string]any{"period_end": "2026-06-30"}, slips, payrollAmounts{decimals: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(costs) != 1 || costs[0].departmentID != "kitchen" {
		t.Fatalf("costs = %+v, want the leaver's pay on the kitchen", costs)
	}
}
