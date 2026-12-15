package repository

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// processRunPool records the statements the process-run store issues.
type processRunPool struct {
	sql  string
	args []any
}

func (p *processRunPool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.sql, p.args = sql, args
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (p *processRunPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.sql, p.args = sql, args
	return noProcessRunRows{}, nil
}

func (p *processRunPool) QueryRow(context.Context, string, ...any) pgx.Row {
	return processRunRow{err: errors.New("unexpected QueryRow")}
}

func (p *processRunPool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("unexpected Begin")
}

func (p *processRunPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("unexpected BeginTx")
}

type noProcessRunRows struct{}

func (noProcessRunRows) Close()                                       {}
func (noProcessRunRows) Err() error                                   { return nil }
func (noProcessRunRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (noProcessRunRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (noProcessRunRows) Next() bool                                   { return false }
func (noProcessRunRows) Scan(...any) error                            { return errors.New("no rows") }
func (noProcessRunRows) Values() ([]any, error)                       { return nil, nil }
func (noProcessRunRows) RawValues() [][]byte                          { return nil }
func (noProcessRunRows) Conn() *pgx.Conn                              { return nil }
func (noProcessRunRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }

// processRunRow serves one logic_process_runs row in logicProcessRunColumns
// order.
type processRunRow struct {
	values []any
	err    error
}

func (r processRunRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != len(r.values) {
		return errors.New("column count does not match the scan destinations")
	}
	for i, value := range r.values {
		reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(value))
	}
	return nil
}

func processRunScope() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "user-7"})
}

func pinnedCheckpoint() wftypes.ProcessRunCheckpoint {
	return wftypes.ProcessRunCheckpoint{
		Nodes: []wftypes.Node{
			{ID: "wait", Type: "logic-wait-signal", Metadata: map[string]string{"signalName": "approval.decision"}},
			{ID: "out", Type: "logic-output"},
		},
		Edges:       []wftypes.Edge{{Source: "wait", SourceOutput: "result", Target: "out", TargetInput: "result"}},
		WorkflowID:  "wf-1",
		Skipped:     []string{"A"},
		Reclaims:    2,
		WaitContext: map[string]any{"amount": float64(900)},
	}
}

// The checkpoint is stored in two parts, the pinned graph in its own column
// and the progress in the trace column, and put together again on read: the
// visible trace never contains either.
func TestLogicProcessRun_CheckpointRoundTripsThroughTheTraceColumn(t *testing.T) {
	now := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	stored := &ProcessRunRecord{
		ID:          "run-1",
		Trace:       map[string]any{"mode": "process", "steps": []any{map[string]any{"node_id": "wait", "status": "waiting"}}},
		NodeOutputs: map[string]map[string]any{},
		Checkpoint:  pinnedCheckpoint(),
	}
	_, traceJSON, nodeOutputs, err := marshalLogicProcessState(stored)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(traceJSON), "logic-wait-signal") || strings.Contains(string(traceJSON), "wf-1") {
		t.Fatalf("the trace column carries the pinned graph: %s", traceJSON)
	}
	pinned, _, err := splitProcessCheckpoint(stored.Checkpoint)
	if err != nil {
		t.Fatal(err)
	}

	var completedAt *time.Time
	read, err := scanLogicProcessRun(processRunRow{values: []any{
		"run-1", "approval.route", "waiting", "", []byte(`{}`), []byte(nil), "",
		traceJSON, []byte(pinned), "wait", "approval.decision", 1, nodeOutputs,
		now, now, completedAt, "user-7",
	}})
	if err != nil {
		t.Fatalf("scanLogicProcessRun: %v", err)
	}
	if !reflect.DeepEqual(read.Trace, stored.Trace) {
		t.Fatalf("visible trace = %v, want %v", read.Trace, stored.Trace)
	}
	if !reflect.DeepEqual(read.Checkpoint, stored.Checkpoint) {
		t.Fatalf("checkpoint = %+v, want %+v", read.Checkpoint, stored.Checkpoint)
	}
	if read.StartedBy != "user-7" || read.WaitSignalName != "approval.decision" {
		t.Fatalf("scanned run = %+v", read)
	}
}

// A NULL trace column scans to no trace and an empty checkpoint.
func TestLogicProcessRun_TraceWithoutCheckpointScansToAnEmptyCheckpoint(t *testing.T) {
	now := time.Now()
	var completedAt *time.Time
	read, err := scanLogicProcessRun(processRunRow{values: []any{
		"run-1", "approval.route", "pending", "", []byte(`{}`), []byte(nil), "",
		[]byte(nil), []byte(nil), "", "", 0, []byte(`{}`),
		now, now, completedAt, "",
	}})
	if err != nil {
		t.Fatalf("scanLogicProcessRun: %v", err)
	}
	if len(read.Checkpoint.Nodes) != 0 || read.Trace != nil {
		t.Fatalf("empty trace column scanned to trace=%v checkpoint=%+v", read.Trace, read.Checkpoint)
	}
}

func TestCreateLogicProcessRun_PersistsThePinnedGraphAndTheStarter(t *testing.T) {
	pool := &processRunPool{}
	now := time.Now()
	run := &ProcessRunRecord{
		ID: "run-1", LogicKey: "approval.route", Status: "pending", StartedBy: "user-7",
		Input: map[string]any{"amount": 900}, Trace: map[string]any{"mode": "process"},
		NodeOutputs: map[string]map[string]any{}, Checkpoint: pinnedCheckpoint(),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := NewLogicStore(pool).CreateLogicProcessRun(processRunScope(), run); err != nil {
		t.Fatalf("CreateLogicProcessRun: %v", err)
	}
	if len(pool.args) != 15 || pool.args[1] != "tenant-1" || pool.args[2] != "company-1" || pool.args[13] != "user-7" {
		t.Fatalf("insert args = %v", pool.args)
	}
	if deadline, _ := pool.args[14].(*time.Time); deadline != nil {
		t.Fatalf("a pending run stores wait_deadline %v", deadline)
	}
	var trace struct {
		Mode       string                       `json:"mode"`
		Checkpoint wftypes.ProcessRunCheckpoint `json:"checkpoint"`
	}
	if err := json.Unmarshal(pool.args[7].([]byte), &trace); err != nil {
		t.Fatal(err)
	}
	var pinned wftypes.ProcessRunCheckpoint
	if err := json.Unmarshal(pool.args[8].(json.RawMessage), &pinned); err != nil {
		t.Fatal(err)
	}
	progress := run.Checkpoint
	progress.Nodes, progress.Edges, progress.WorkflowID = nil, nil, ""
	if trace.Mode != "process" || !reflect.DeepEqual(trace.Checkpoint, progress) {
		t.Fatalf("stored trace = %s", pool.args[7])
	}
	if !reflect.DeepEqual(pinned.Nodes, run.Checkpoint.Nodes) || !reflect.DeepEqual(pinned.Edges, run.Checkpoint.Edges) ||
		pinned.WorkflowID != "wf-1" || len(pinned.Skipped) != 0 {
		t.Fatalf("stored pinned graph = %s", pool.args[8])
	}
}

// A step's checkpoint writes that step, not the run: the output is merged
// into node_outputs and the step appended to the trace in SQL, and neither the
// pinned graph nor the earlier outputs are sent.
func TestCheckpointLogicProcessRun_WritesOnlyTheCompletedStep(t *testing.T) {
	pool := &processRunPool{}
	now := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	rec := &ProcessRunRecord{
		ID: "run-1", Status: "running", StepIndex: 4, UpdatedAt: now.Add(time.Second),
		NodeOutputs: map[string]map[string]any{"earlier": {"big": strings.Repeat("x", 512)}, "n4": {"ok": true}},
		Checkpoint:  pinnedCheckpoint(),
	}
	step := wftypes.ProcessRunStep{NodeID: "n4", Outputs: map[string]any{"ok": true}, Trace: map[string]any{"node_id": "n4", "status": "completed"}}
	if _, err := NewLogicStore(pool).CheckpointLogicProcessRun(processRunScope(), rec, now, step); err != nil {
		t.Fatalf("CheckpointLogicProcessRun: %v", err)
	}
	for _, want := range []string{"node_outputs = node_outputs || $5::jsonb", "COALESCE(trace->'steps', '[]'::jsonb) || $6::jsonb", "'{checkpoint}', $7::jsonb", "updated_at = $9"} {
		if !strings.Contains(pool.sql, want) {
			t.Errorf("checkpoint statement lacks %q:\n%s", want, pool.sql)
		}
	}
	if pool.args[3] != 4 {
		t.Errorf("step_index = %v, want 4", pool.args[3])
	}
	if got := string(pool.args[4].([]byte)); got != `{"n4":{"ok":true}}` {
		t.Errorf("node output delta = %s", got)
	}
	if got := string(pool.args[5].([]byte)); got != `[{"node_id":"n4","status":"completed"}]` {
		t.Errorf("trace step delta = %s", got)
	}
	if progress := string(pool.args[6].(json.RawMessage)); strings.Contains(progress, "logic-wait-signal") || !strings.Contains(progress, `"reclaims":2`) {
		t.Errorf("progress = %s, want the progress without the pinned graph", progress)
	}
}

func TestListLogicProcessRuns_QueryIsScopedBoundedAndKeyset(t *testing.T) {
	before := wftypes.ProcessRunPosition{CreatedAt: time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC), ID: "run-9"}
	for _, tc := range []struct {
		name     string
		filter   wftypes.ProcessRunFilter
		wantSQL  []string
		wantArgs []any
	}{
		{
			name:     "first page, no filters",
			filter:   wftypes.ProcessRunFilter{Limit: 51},
			wantSQL:  []string{"WHERE tenant_id = $1 AND company_id = $2 ORDER BY created_at DESC, id DESC LIMIT $3"},
			wantArgs: []any{"tenant-1", "company-1", 51},
		},
		{
			name:   "filtered page after a cursor",
			filter: wftypes.ProcessRunFilter{LogicKey: "approval.route", Status: "waiting", Before: &before, Limit: 201},
			wantSQL: []string{
				"WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND status = $4",
				"AND (created_at, id) < ($5, $6) ORDER BY created_at DESC, id DESC LIMIT $7",
			},
			wantArgs: []any{"tenant-1", "company-1", "approval.route", "waiting", before.CreatedAt, "run-9", 201},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := &processRunPool{}
			if _, err := NewLogicStore(pool).ListLogicProcessRuns(processRunScope(), tc.filter); err != nil {
				t.Fatalf("ListLogicProcessRuns: %v", err)
			}
			sql := strings.Join(strings.Fields(pool.sql), " ")
			for _, want := range tc.wantSQL {
				if !strings.Contains(sql, want) {
					t.Fatalf("query %q does not contain %q", sql, want)
				}
			}
			// List rows carry neither the checkpoint nor the node outputs.
			if !strings.Contains(sql, "trace - 'checkpoint'") || !strings.Contains(sql, "'{}'::jsonb") || strings.Contains(sql, " node_outputs,") {
				t.Fatalf("list query reads the resume state: %q", sql)
			}
			if !reflect.DeepEqual(pool.args, tc.wantArgs) {
				t.Fatalf("args = %v, want %v", pool.args, tc.wantArgs)
			}
		})
	}
}
