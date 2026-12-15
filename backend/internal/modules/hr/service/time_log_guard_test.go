package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestTimeLogNamesATaskAndHours(t *testing.T) {
	data := map[string]any{"task_id": " task-1 ", "hours": "1.5", "description": "Review"}
	if err := normalizeTimeLog(data, true); err != nil {
		t.Fatal(err)
	}
	if data["hours"] != 1.5 {
		t.Fatalf("hours = %#v", data["hours"])
	}
	if err := normalizeTimeLog(map[string]any{"hours": 2}, true); err == nil {
		t.Fatal("a time log needs a task")
	}
	if err := normalizeTimeLog(map[string]any{"task_id": "task-1"}, true); err == nil {
		t.Fatal("a time log needs hours")
	}
	if err := normalizeTimeLog(map[string]any{"task_id": "task-1", "hours": 1, "status": "paid"}, true); err == nil {
		t.Fatal("a payroll status must be refused")
	}
	if err := normalizeTimeLog(map[string]any{"task_id": "task-1", "hours": 1, "minutes": 60}, true); err == nil {
		t.Fatal("minutes must not be a second quantity")
	}
	if err := normalizeTimeLog(map[string]any{"description": "note"}, false); err != nil {
		t.Fatalf("description update: %v", err)
	}
}

// The stored row has minutes and is_system columns (NULL/false); an update
// that sets neither must not be refused for them.
func TestTimeLogUpdateIgnoresStoredColumns(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("TimeLog", map[string]any{
		"id": "tl1", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1", "task_id": "task-1",
		"minutes": nil, "hours": 2.0, "description": "Draft", "is_system": false, "is_active": true,
	})
	svc := newLeaveTestService(repo)
	ctx := testutil.AdminContext(t)

	updated, err := svc.TimeLogs().Update(ctx, "tl1", map[string]any{"description": "Review", "hours": "1.5"})
	if err != nil {
		t.Fatalf("editing a time log: %v", err)
	}
	if updated["description"] != "Review" || updated["hours"] != 1.5 {
		t.Fatalf("updated = %v", updated)
	}
	// The whole record sent back, as an edit form does; is_system is dropped.
	echoed := map[string]any{"id": "tl1", "task_id": "task-1", "minutes": nil, "hours": 3.0, "description": "Review", "is_system": true, "is_active": true}
	if updated, err = svc.TimeLogs().Update(ctx, "tl1", echoed); err != nil {
		t.Fatalf("saving the echoed record: %v", err)
	}
	if updated["hours"] != 3.0 || updated["is_system"] != false {
		t.Fatalf("after the echoed save = %v", updated)
	}
	for name, patch := range map[string]map[string]any{
		"minutes":  {"minutes": 90},
		"no task":  {"task_id": " "},
		"no hours": {"hours": 0},
	} {
		if _, err := svc.TimeLogs().Update(ctx, "tl1", patch); err == nil {
			t.Errorf("%s: the update was accepted", name)
		}
	}
}
