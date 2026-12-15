//go:build integration

package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The zone a schedule is evaluated in is resolved in SQL, from the workflow
// graph as it is stored: the trigger node's "timezone" input, else the company
// timezone, else "" (UTC). All three scheduler reads share that expression, so
// each is checked against workflows saved through the real repository. The
// whole test runs in a transaction that is rolled back.
func TestScheduleTimezoneResolution_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	base, cancel := context.WithTimeout(tenant.BypassContext(context.Background()), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, base)
	tx, err := pool.Begin(base)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	tenantID, companyID, owner := uuid.NewString(), "tz-"+uuid.NewString(), uuid.NewString()
	ctx := db.ContextWithTx(tenant.WithScope(base, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: owner, Role: "manager"}), tx)
	if _, err := tx.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Schedule timezone test')`, tenantID); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency, timezone) VALUES ($1, $2, 'Schedule timezone test', 'USD', 'Africa/Cairo')`,
		companyID, tenantID); err != nil {
		t.Fatalf("insert company: %v", err)
	}

	repo := NewRepository(pool)
	now := time.Now()
	scheduled := func(name string, inputs ...wftypes.Parameter) string {
		t.Helper()
		trigger := wftypes.Node{
			ID: "trigger", Type: "receive-scheduled-trigger",
			Inputs: append([]wftypes.Parameter{{Name: "scheduleExpression", Value: "0 9 * * *"}}, inputs...),
		}
		wf := &wftypes.Workflow{
			ID: uuid.NewString(), Name: name, Trigger: wftypes.TriggerScheduled, Enabled: true,
			// A second node with its own "timezone" input must not be mistaken
			// for the schedule's.
			Nodes:    []wftypes.Node{{ID: "format", Type: "erp-send-notification", Inputs: []wftypes.Parameter{{Name: "timezone", Value: "Pacific/Auckland"}}}, trigger},
			TenantID: tenantID, CompanyID: companyID, CreatedBy: owner, CreatedAt: now, UpdatedAt: now,
		}
		if err := repo.CreateWorkflow(ctx, wf); err != nil {
			t.Fatalf("create workflow %q: %v", name, err)
		}
		if err := repo.UpsertScheduledTrigger(ctx, &ScheduledTrigger{
			WorkflowID: wf.ID, TenantID: tenantID, CompanyID: companyID,
			ScheduleExpression: "0 9 * * *", Active: true, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("upsert trigger %q: %v", name, err)
		}
		return wf.ID
	}
	withNodeZone := scheduled("node zone", wftypes.Parameter{Name: "timezone", Value: " Asia/Riyadh "})
	withBlankZone := scheduled("blank node zone", wftypes.Parameter{Name: "timezone", Value: "  "})
	withoutZone := scheduled("no node zone")

	zones := func(workflowID string) map[string]string {
		t.Helper()
		got := map[string]string{}
		zone, err := repo.ScheduleTimezone(ctx, workflowID, tenantID, companyID)
		if err != nil {
			t.Fatalf("ScheduleTimezone: %v", err)
		}
		got["ScheduleTimezone"] = zone
		state, err := repo.GetScheduledTrigger(ctx, workflowID)
		if err != nil {
			t.Fatalf("GetScheduledTrigger: %v", err)
		}
		if state.ScheduleExpression != "0 9 * * *" || !state.Active {
			t.Fatalf("GetScheduledTrigger = %+v, want the active 09:00 schedule", state)
		}
		got["GetScheduledTrigger"] = state.Timezone
		jobs, err := repo.ListActiveScheduledTriggers(ctx)
		if err != nil {
			t.Fatalf("ListActiveScheduledTriggers: %v", err)
		}
		got["ListActiveScheduledTriggers"] = "<not listed>"
		for _, job := range jobs {
			if job.WorkflowID == workflowID {
				got["ListActiveScheduledTriggers"] = job.Timezone
			}
		}
		return got
	}
	expect := func(step, workflowID, want string) {
		t.Helper()
		for query, zone := range zones(workflowID) {
			if zone != want {
				t.Errorf("%s: %s resolved %q, want %q", step, query, zone, want)
			}
		}
	}

	expect("node zone set", withNodeZone, "Asia/Riyadh")
	expect("blank node zone falls back to the company", withBlankZone, "Africa/Cairo")
	expect("no node zone falls back to the company", withoutZone, "Africa/Cairo")

	if _, err := tx.Exec(ctx, `UPDATE companies SET timezone = NULL WHERE id = $1 AND tenant_id = $2`, companyID, tenantID); err != nil {
		t.Fatalf("clear company timezone: %v", err)
	}
	expect("node zone does not need a company zone", withNodeZone, "Asia/Riyadh")
	expect("neither zone set", withoutZone, "")
}
