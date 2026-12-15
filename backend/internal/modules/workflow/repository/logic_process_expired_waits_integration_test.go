//go:build integration

package repository

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestExpiredLogicProcessWaits_Integration runs the expired-waits query
// against PostgreSQL: it reads the wait_deadline column the store writes when
// a run parks, so only a database can prove the two agree.
func TestExpiredLogicProcessWaits_Integration(t *testing.T) {
	base, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	bypass := tenant.BypassContext(base)
	pool := testutil.OpenIntegrationPool(t, bypass)
	var tenantID, companyID string
	if err := pool.QueryRow(bypass, `SELECT tenant_id::text, id FROM companies LIMIT 1`).Scan(&tenantID, &companyID); err != nil {
		t.Skipf("no company in integration DB: %v", err)
	}
	scoped := tenant.WithScope(bypass, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: uuid.NewString()})
	store := NewLogicStore(pool)
	logicKey := "it.process." + uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(tenant.BypassContext(context.Background()), `DELETE FROM logic_process_runs WHERE logic_key = $1`, logicKey)
	})

	now := time.Now().UTC().Truncate(time.Microsecond)
	past, future := now.Add(-time.Minute), now.Add(time.Hour)
	seed := func(status string, deadline *time.Time) string {
		t.Helper()
		run := &ProcessRunRecord{
			ID: uuid.NewString(), LogicKey: logicKey, Status: "pending",
			Input: map[string]any{}, NodeOutputs: map[string]map[string]any{}, Trace: map[string]any{"mode": "process"},
			CreatedAt: now, UpdatedAt: now,
		}
		if err := store.CreateLogicProcessRun(scoped, run); err != nil {
			t.Fatalf("create run: %v", err)
		}
		run.Status = status
		run.WaitNodeID, run.WaitSignalName = "wait", "approval.decision"
		run.Checkpoint = wftypes.ProcessRunCheckpoint{WorkflowID: "wf-it", WaitDeadline: deadline}
		if err := store.UpdateLogicProcessRun(scoped, run); err != nil {
			t.Fatalf("park run as %s: %v", status, err)
		}
		return run.ID
	}
	expired := []string{seed("waiting", &past), seed("waiting", &now)}
	slices.Sort(expired)
	inTime := seed("waiting", &future)
	unlimited := seed("waiting", nil)
	notWaiting := seed("pending", &past)

	// listed returns this test's runs among the expired waits after cursor.
	listed := func(cursor string) []string {
		t.Helper()
		rows, err := store.ListExpiredLogicProcessWaits(bypass, now, 1000, cursor)
		if err != nil {
			t.Fatalf("ListExpiredLogicProcessWaits: %v", err)
		}
		var ids []string
		for _, row := range rows {
			if !slices.Contains([]string{expired[0], expired[1], inTime, unlimited, notWaiting}, row.ID) {
				continue
			}
			if row.TenantID != tenantID || row.CompanyID != companyID || row.Status != "waiting" {
				t.Fatalf("recovery row of %s: %+v", row.ID, row)
			}
			ids = append(ids, row.ID)
		}
		return ids
	}

	if got := listed(""); !slices.Equal(got, expired) {
		t.Fatalf("expired waits = %v, want only the runs whose deadline has passed, ordered by id: %v", got, expired)
	}
	if got := listed(expired[0]); !slices.Equal(got, expired[1:]) {
		t.Fatalf("after the first run the page must continue with %v, got %v", expired[1:], got)
	}
	if got := listed(expired[1]); len(got) != 0 {
		t.Fatalf("nothing is left after the last expired run, got %v", got)
	}
}
