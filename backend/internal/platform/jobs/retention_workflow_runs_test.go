package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A company that keeps 30 days of run history loses its finished runs older
// than that; its newer runs, its waiting runs and another company's runs stay.
func TestPurgeWorkflowRunHistory_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)

	tenantID := uuid.NewString()
	keep30 := "wf-ret-a-" + uuid.NewString()
	keepAll := "wf-ret-b-" + uuid.NewString()
	t.Cleanup(func() {
		c, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_, _ = db.Exec(c, `DELETE FROM workflow_executions WHERE tenant_id = $1`, tenantID)
		_, _ = db.Exec(c, `DELETE FROM workflows WHERE tenant_id = $1`, tenantID)
		_, _ = db.Exec(c, `DELETE FROM system_settings WHERE tenant_id = $1`, tenantID)
		_, _ = db.Exec(c, `DELETE FROM companies WHERE tenant_id = $1`, tenantID)
		_, _ = db.Exec(c, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	if _, err := db.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Run retention tenant')`, tenantID); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	for _, company := range []string{keep30, keepAll} {
		if _, err := db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Run retention company', 'EGP')`, company, tenantID); err != nil {
			t.Fatalf("insert company: %v", err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO workflows (id, tenant_id, company_id, name, created_by) VALUES ($1, $2, $3, 'Retention flow', 'test')`, "wf-"+company, tenantID, company); err != nil {
			t.Fatalf("insert workflow: %v", err)
		}
	}
	// The settings page saves the value as JSON text.
	if _, err := db.Exec(ctx, `INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value, data_type)
		VALUES ($1, $2, $3, 'workflow', 'run_history_retention_days', '30'::jsonb, 'number')`, uuid.NewString(), tenantID, keep30); err != nil {
		t.Fatalf("insert retention setting: %v", err)
	}

	now := time.Now().UTC()
	old := now.AddDate(0, 0, -45)
	recent := now.AddDate(0, 0, -5)
	run := func(id, company, status string, ended time.Time) {
		t.Helper()
		if _, err := db.Exec(ctx, `INSERT INTO workflow_executions (id, tenant_id, company_id, workflow_id, status, created_at, updated_at, ended_at)
			VALUES ($1, $2, $3, $4, $5, $6, $6, $6)`, id, tenantID, company, "wf-"+company, status, ended); err != nil {
			t.Fatalf("insert run %s: %v", id, err)
		}
	}
	run("run-old-done-"+tenantID, keep30, "completed", old)
	run("run-old-failed-"+tenantID, keep30, "error", old)
	run("run-old-waiting-"+tenantID, keep30, "paused", old)
	run("run-recent-"+tenantID, keep30, "completed", recent)
	run("run-other-company-"+tenantID, keepAll, "completed", old)

	if err := purgeWorkflowRunHistory(ctx, db, now); err != nil {
		t.Fatalf("purge: %v", err)
	}
	remaining := map[string]bool{}
	rows, err := db.Query(ctx, `SELECT id FROM workflow_executions WHERE tenant_id = $1`, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		remaining[id] = true
	}
	for _, gone := range []string{"run-old-done-", "run-old-failed-"} {
		if remaining[gone+tenantID] {
			t.Errorf("%s kept past the 30-day window", gone)
		}
	}
	for _, kept := range []string{"run-old-waiting-", "run-recent-", "run-other-company-"} {
		if !remaining[kept+tenantID] {
			t.Errorf("%s was deleted", kept)
		}
	}
}
