package hr

import (
	"slices"
	"testing"
)

// time_logs has no user_id column. The repository drops a filter on a missing
// column, so allowing it would answer "this user's logs" with everyone's.
func TestTimeLogFiltersNameOnlyRealColumns(t *testing.T) {
	for _, entity := range hrManifest.Entities {
		if entity.Table != "time_logs" {
			continue
		}
		if slices.Contains(entity.AllowedFilterFields, "user_id") {
			t.Fatalf("time log filters = %v: user_id is not a column of time_logs", entity.AllowedFilterFields)
		}
		if !slices.Contains(entity.AllowedFilterFields, "employee_id") || !slices.Contains(entity.AllowedFilterFields, "task_id") {
			t.Fatalf("time log filters = %v, want task_id and employee_id", entity.AllowedFilterFields)
		}
		return
	}
	t.Fatal("time_logs entity not declared")
}
