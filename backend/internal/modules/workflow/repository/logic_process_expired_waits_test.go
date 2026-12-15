package repository

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// The recovery pass must only be handed runs it has to act on: a waiting run
// inside its time limit, or without one, is not its business.
func TestListExpiredLogicProcessWaits_AsksOnlyForWaitingRunsPastTheirDeadline(t *testing.T) {
	pool := &processRunPool{}
	now := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)

	if _, err := NewLogicStore(pool).ListExpiredLogicProcessWaits(context.Background(), now, 25, "run-0042"); err != nil {
		t.Fatalf("ListExpiredLogicProcessWaits: %v", err)
	}

	for _, want := range []string{
		"status = 'waiting'",
		"id > $1",
		"wait_deadline <= $2",
		"ORDER BY id ASC",
		"LIMIT $3",
	} {
		if !strings.Contains(pool.sql, want) {
			t.Errorf("statement lacks %q:\n%s", want, pool.sql)
		}
	}
	if want := []any{"run-0042", now, 25}; !reflect.DeepEqual(pool.args, want) {
		t.Fatalf("arguments = %v, want %v", pool.args, want)
	}
}

// What a run is pinned to and when its wait ends travel in the checkpoint:
// the pins in the pinned column, the deadline as RFC 3339 text at
// checkpoint.waitDeadline in the trace (the wait_deadline column the
// expired-waits query reads is written beside it).
func TestLogicProcessRun_CheckpointCarriesPinsAndWaitDeadline(t *testing.T) {
	deadline := time.Date(2026, 10, 5, 12, 30, 0, 250000000, time.UTC)
	checkpoint := pinnedCheckpoint()
	checkpoint.Tier = wftypes.TemplateScopeCompany
	checkpoint.RevisionID = "rev-7"
	checkpoint.Tables = map[string]json.RawMessage{"tpl:approval.route": json.RawMessage(`{"nodes":[]}`)}
	checkpoint.UnavailableTables = map[string]string{"dt-draft": `decision table "dt-draft" is not published`}
	checkpoint.WaitDeadline = &deadline
	stored := &ProcessRunRecord{ID: "run-1", Trace: map[string]any{"mode": "process"}, NodeOutputs: map[string]map[string]any{}, Checkpoint: checkpoint}

	_, traceJSON, nodeOutputs, err := marshalLogicProcessState(stored)
	if err != nil {
		t.Fatal(err)
	}
	var column struct {
		Checkpoint struct {
			WaitDeadline string `json:"waitDeadline"`
		} `json:"checkpoint"`
	}
	if err := json.Unmarshal(traceJSON, &column); err != nil {
		t.Fatal(err)
	}
	if column.Checkpoint.WaitDeadline != "2026-10-05T12:30:00.25Z" {
		t.Fatalf("stored deadline = %q, want RFC 3339 text the database can compare", column.Checkpoint.WaitDeadline)
	}
	pinned, _, err := splitProcessCheckpoint(checkpoint)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	var completedAt *time.Time
	read, err := scanLogicProcessRun(processRunRow{values: []any{
		"run-1", "approval.route", "waiting", "", []byte(`{}`), []byte(nil), "",
		traceJSON, []byte(pinned), "wait", "approval.decision", 1, nodeOutputs,
		now, now, completedAt, "user-7",
	}})
	if err != nil {
		t.Fatalf("scanLogicProcessRun: %v", err)
	}
	if !reflect.DeepEqual(read.Checkpoint, checkpoint) {
		t.Fatalf("checkpoint = %+v, want %+v", read.Checkpoint, checkpoint)
	}
	if read.Checkpoint.WaitDeadline == nil || !read.Checkpoint.WaitDeadline.Equal(deadline) {
		t.Fatalf("deadline = %v, want %v", read.Checkpoint.WaitDeadline, deadline)
	}
}

// A run that waits without a time limit stores no deadline at all.
func TestLogicProcessRun_CheckpointWithoutATimeLimitStoresNoDeadline(t *testing.T) {
	stored := &ProcessRunRecord{ID: "run-1", NodeOutputs: map[string]map[string]any{}, Checkpoint: wftypes.ProcessRunCheckpoint{WorkflowID: "wf-1"}}
	_, traceJSON, _, err := marshalLogicProcessState(stored)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(traceJSON), "waitDeadline") {
		t.Fatalf("no time limit must store no deadline: %s", traceJSON)
	}
}

// The wait_deadline column holds the deadline of a waiting run and nothing
// for a run in any other state, whatever its checkpoint still remembers.
func TestUpdateLogicProcessRun_WritesTheWaitDeadlineColumnWhileWaiting(t *testing.T) {
	deadline := time.Date(2026, 10, 5, 12, 30, 0, 0, time.UTC)
	for _, tc := range []struct {
		status string
		want   *time.Time
	}{{"waiting", &deadline}, {"pending", nil}, {"error", nil}} {
		pool := &processRunPool{}
		rec := &ProcessRunRecord{ID: "run-1", Status: tc.status, NodeOutputs: map[string]map[string]any{},
			Checkpoint: wftypes.ProcessRunCheckpoint{WaitDeadline: &deadline}}
		if err := NewLogicStore(pool).UpdateLogicProcessRun(processRunScope(), rec); err != nil {
			t.Fatalf("UpdateLogicProcessRun: %v", err)
		}
		if !strings.Contains(pool.sql, "wait_deadline = $14") || strings.Contains(pool.sql, "pinned") {
			t.Fatalf("update statement: %s", pool.sql)
		}
		got, _ := pool.args[13].(*time.Time)
		if (got == nil) != (tc.want == nil) || (got != nil && !got.Equal(*tc.want)) {
			t.Errorf("%s: wait_deadline = %v, want %v", tc.status, got, tc.want)
		}
	}
}
