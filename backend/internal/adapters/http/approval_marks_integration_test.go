//go:build integration

package http_test

import (
	"testing"

	systemservice "github.com/LinearBits/linear-erp/internal/modules/system/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Whichever way the requests are read, a pending one says that the only
// administrator may decide what they asked for themselves, and for whom a
// stand-in would decide. A sorted list, which the inbox reads, said neither.
func TestApprovalMarksOnEveryRead(t *testing.T) {
	w := newApprovalsWorld(t)
	owner, manager, standIn := w.member("company_admin"), w.member("manager"), w.member("supervisor")

	reads := func(user, role, id string) map[string]map[string]any {
		t.Helper()
		ctx := tenant.WithScope(w.ctx, tenant.Scope{TenantID: w.tenantID, CompanyID: w.companyID, UserID: user, Role: role})
		svc := crud.Get("ApprovalWorkflow")
		filters := map[string]any{"id": id}
		out := map[string]map[string]any{}
		first := func(name string, rows []map[string]any, err error) {
			if err != nil || len(rows) != 1 {
				t.Fatalf("%s = %v, %v", name, rows, err)
			}
			out[name] = rows[0]
		}
		row, err := svc.Get(ctx, id)
		first("Get", []map[string]any{row}, err)
		rows, _, err := svc.List(ctx, filters, 10, 0)
		first("List", rows, err)
		rows, err = svc.ListData(ctx, filters, 10, 0)
		first("ListData", rows, err)
		rows, _, _, err = svc.ListWithCursor(ctx, filters, 10, "")
		first("ListWithCursor", rows, err)
		page, err := svc.QueryPage(ctx, plugincaps.QueryPageParams{Filters: filters, Sort: "-created_at", Limit: 10})
		first("QueryPage", page.Items, err)
		return out
	}

	w.chain(`[{"name":"Owner","approver":{"type":"user","user_id":"` + owner + `"},"required_approvals":1}]`)
	_, own := w.creditRequest(owner)
	for name, row := range reads(owner, "company_admin", own) {
		if row[systemservice.CanSelfApproveField] != true {
			t.Errorf("%s: %s = %v for the only administrator", name, systemservice.CanSelfApproveField, row[systemservice.CanSelfApproveField])
		}
	}
	for name, row := range reads(manager, "manager", own) {
		if row[systemservice.CanSelfApproveField] != nil || row[systemservice.DecidesForField] != nil {
			t.Errorf("%s: marked for somebody who may not decide it: %v", name, row)
		}
	}

	w.text(`WITH d AS (DELETE FROM approval_chains WHERE company_id = $1 RETURNING 1) SELECT count(*)::text FROM d`, w.companyID)
	w.chain(`[{"name":"Sales","approver":{"type":"user","user_id":"` + manager + `"},"required_approvals":1}]`)
	_, waiting := w.creditRequest(owner)
	w.ok(manager, "manager", "saveApprovalStandIn", map[string]any{"stand_in_id": standIn, "starts_on": w.day(0), "ends_on": w.day(3), "record_types": []string{}})
	for name, row := range reads(standIn, "supervisor", waiting) {
		if row[systemservice.DecidesForField] != manager {
			t.Errorf("%s: %s = %v for the stand-in", name, systemservice.DecidesForField, row[systemservice.DecidesForField])
		}
	}
}
