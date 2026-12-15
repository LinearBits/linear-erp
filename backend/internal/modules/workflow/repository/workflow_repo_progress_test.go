package repository

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// A run's node results are stored while it executes, so it can be read step
// by step. The write is scoped to the run's tenant and company, touches only a
// run that is still running (a snapshot must never land on a finished or
// cancelled run, whose record is final), and scrubs credentials like every
// other write of node results.
func TestSaveExecutionProgress(t *testing.T) {
	nodeExecutions := []wftypes.NodeExecution{
		{NodeID: "fetch", Status: wftypes.StatusCompleted, Inputs: map[string]any{"apiKey": "sk-live-123"}, Outputs: map[string]any{"total": 3}},
		{NodeID: "mail", Status: wftypes.StatusExecuting},
		{NodeID: "after", Status: wftypes.StatusPending},
	}

	tx := &captureTx{}
	store, ctx := executionTestStore(systemScope, tx)
	saved, err := store.SaveExecutionProgress(ctx, "exec-1", nodeExecutions)
	if err != nil || !saved {
		t.Fatalf("saved=%v err=%v", saved, err)
	}
	if len(tx.calls) != 1 {
		t.Fatalf("progress is one statement, got %d", len(tx.calls))
	}
	sql, args := tx.calls[0].sql, tx.calls[0].args
	for _, want := range []string{
		"UPDATE workflow_execution_data d SET data = $1",
		"d.execution_id = e.id", "e.id = $2", "e.tenant_id = $3", "e.company_id = $4",
		"e.deleted_at IS NULL", "e.status IN ('submitted','executing')",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("statement lacks %q: %s", want, sql)
		}
	}
	if strings.Contains(sql, "workflow_data") || strings.Contains(sql, "SET status") {
		t.Errorf("progress must change the node results only: %s", sql)
	}
	if args[1] != "exec-1" || args[2] != "tenant-1" || args[3] != "company-1" {
		t.Fatalf("args = %v", args[1:])
	}
	data, _ := args[0].(string)
	for _, want := range []string{`"nodeId":"fetch"`, `"status":"executing"`, `"status":"pending"`, redact.Placeholder} {
		if !strings.Contains(data, want) {
			t.Errorf("stored node results lack %s: %s", want, data)
		}
	}
	if strings.Contains(data, "sk-live-123") {
		t.Fatalf("a credential was stored: %s", data)
	}

	// A run that is no longer running is left as it is, and the caller is told.
	ended := &captureTx{execTag: pgconn.NewCommandTag("UPDATE 0")}
	store, ctx = executionTestStore(systemScope, ended)
	if saved, err := store.SaveExecutionProgress(ctx, "exec-1", nodeExecutions); err != nil || saved {
		t.Fatalf("a finished run: saved=%v err=%v, want false", saved, err)
	}
}
