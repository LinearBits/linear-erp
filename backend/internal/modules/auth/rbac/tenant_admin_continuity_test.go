package rbac

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// pagedAssignments lists like the entity repository: at most 1000 rows a page.
type pagedAssignments []map[string]any

func (p pagedAssignments) ListForUpdate(_ context.Context, _ string, _ map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	limit = min(limit, 1000)
	if int(offset) >= len(p) {
		return nil, 0, nil
	}
	return p[offset:min(int(offset+limit), len(p))], 0, nil
}

// The other tenant administrator of a large tenant can sit beyond the first
// page of assignments; revoking one administrator must still find them.
func TestEnsureTenantAdminContinuity_FindsAnAdministratorBeyondTheFirstPage(t *testing.T) {
	rows := pagedAssignments{{"id": "leaving", "role_type": "tenant_admin", "is_active": true, "status": "active"}}
	for i := range 1200 {
		rows = append(rows, map[string]any{
			"id": fmt.Sprintf("cashier-%04d", i), "role_type": "cashier", "company_id": "c1", "is_active": true, "status": "active",
		})
	}
	withoutOther := rows
	rows = append(rows, map[string]any{"id": "staying", "role_type": "tenant_admin", "is_active": true, "status": "active"})

	if err := ensureTenantAdminContinuity(context.Background(), rows, "leaving", "t1", time.Time{}); err != nil {
		t.Fatalf("another administrator exists on the second page: %v", err)
	}
	if err := ensureTenantAdminContinuity(context.Background(), withoutOther, "leaving", "t1", time.Time{}); err == nil {
		t.Fatal("the last tenant administrator was allowed to leave")
	}
}
