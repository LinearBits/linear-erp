package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type sqlCall struct {
	sql  string
	args []any
}

// captureTx is an ambient transaction that records every statement and its
// arguments. Exec reports execTag (one row affected by default). QueryRow
// scans count into a single int destination, and outcome into the five
// columns a final write reads back.
type captureTx struct {
	pgx.Tx
	calls   []sqlCall
	execTag pgconn.CommandTag
	count   int
	noRow   bool
	outcome storedOutcome
}

// captureRow answers the single-row reads of the execution store: a count or
// an existence check, and the outcome of a final write.
type captureRow struct {
	count   int
	outcome storedOutcome
}

func (r captureRow) Scan(dest ...any) error {
	if len(dest) != 5 {
		return workflowScalarRow{n: r.count}.Scan(dest...)
	}
	*(dest[0].(*string)), *(dest[1].(*string)) = r.outcome.status, r.outcome.err
	*(dest[2].(**time.Time)), *(dest[3].(**time.Time)) = r.outcome.startedAt, r.outcome.endedAt
	*(dest[4].(*string)) = r.outcome.deduplicationKey
	return nil
}

func (t *captureTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	t.calls = append(t.calls, sqlCall{sql, args})
	if t.execTag != (pgconn.CommandTag{}) {
		return t.execTag, nil
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (t *captureTx) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	t.calls = append(t.calls, sqlCall{sql, args})
	return emptyWorkflowRows{}, nil
}

func (t *captureTx) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	t.calls = append(t.calls, sqlCall{sql, args})
	if t.noRow {
		return workflowScalarRow{err: pgx.ErrNoRows}
	}
	return captureRow{count: t.count, outcome: t.outcome}
}

func executionTestStore(scope tenant.Scope, tx *captureTx) (*WorkflowStore, context.Context) {
	ctx := tenant.WithScope(context.Background(), scope)
	return NewWorkflowStore(&workflowRepoFakePool{}), db.ContextWithTx(ctx, tx)
}

var (
	systemScope = tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"}
	memberScope = tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "user-9", Role: "manager"}
)

// whereClause returns the statement from its top-level WHERE up to ORDER BY.
func whereClause(t *testing.T, sql string) string {
	t.Helper()
	start := strings.Index(sql, " WHERE e.tenant_id")
	if start < 0 {
		t.Fatalf("statement has no execution WHERE clause: %s", sql)
	}
	where := sql[start:]
	for _, stop := range []string{" ORDER BY", " LIMIT "} {
		if end := strings.Index(where, stop); end >= 0 {
			where = where[:end]
		}
	}
	return where
}

// The handler used to drop test runs and non-matching statuses from the one
// page it had fetched, so a filtered page came back short or empty although
// matching runs existed further back. Filters belong in the WHERE clause, the
// same one for the page and for the total.
func TestListExecutions_FiltersInSQLBeforePaging(t *testing.T) {
	tests := []struct {
		name         string
		filter       wftypes.ExecutionListFilter
		wantFilters  []string
		wantArgs     []any
		wantNoFilter string
	}{
		{
			name:        "status, workflow and hidden test runs",
			filter:      wftypes.ExecutionListFilter{WorkflowID: " wf-1 ", Status: "error", Page: 3, Size: 50},
			wantFilters: []string{"e.workflow_id = $3", "e.status = $4", "e.mode <> $5"},
			wantArgs:    []any{"tenant-1", "company-1", "wf-1", "error", wftypes.ExecutionModeTest},
		},
		{
			name:         "includeTest lifts the mode filter",
			filter:       wftypes.ExecutionListFilter{IncludeTest: true, Page: 3, Size: 50},
			wantArgs:     []any{"tenant-1", "company-1"},
			wantNoFilter: "e.mode",
		},
		{
			name:         "an explicit mode replaces the test-run default",
			filter:       wftypes.ExecutionListFilter{Mode: wftypes.ExecutionModeTest, Page: 3, Size: 50},
			wantFilters:  []string{"e.mode = $3"},
			wantArgs:     []any{"tenant-1", "company-1", wftypes.ExecutionModeTest},
			wantNoFilter: "e.mode <>",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tx := &captureTx{count: 137}
			store, ctx := executionTestStore(systemScope, tx)
			page, err := store.ListExecutions(ctx, tc.filter)
			if err != nil {
				t.Fatalf("ListExecutions: %v", err)
			}
			if page.Total != 137 || page.Executions == nil || len(page.Executions) != 0 {
				t.Fatalf("page = %+v, want total 137 and an empty (non-nil) page", page)
			}
			if len(tx.calls) != 2 {
				t.Fatalf("statements = %d, want a count and a page query", len(tx.calls))
			}
			count, list := tx.calls[0], tx.calls[1]
			if !strings.HasPrefix(count.sql, "SELECT COUNT(*)") {
				t.Fatalf("first statement is not the count: %s", count.sql)
			}
			if whereClause(t, count.sql) != whereClause(t, list.sql) {
				t.Fatalf("count and page use different filters:\n%s\n%s", whereClause(t, count.sql), whereClause(t, list.sql))
			}
			where := whereClause(t, list.sql)
			for _, want := range tc.wantFilters {
				if !strings.Contains(where, want) {
					t.Errorf("WHERE lacks %q: %s", want, where)
				}
			}
			if tc.wantNoFilter != "" && strings.Contains(where, tc.wantNoFilter) {
				t.Errorf("WHERE must not filter on %q: %s", tc.wantNoFilter, where)
			}
			if !equalArgs(count.args, tc.wantArgs) {
				t.Errorf("count args = %v, want %v", count.args, tc.wantArgs)
			}
			wantListArgs := append(append([]any{}, tc.wantArgs...), 50, 100)
			if !equalArgs(list.args, wantListArgs) {
				t.Errorf("page args = %v, want %v (size 50, offset 100 last)", list.args, wantListArgs)
			}
			if !strings.Contains(list.sql, "ORDER BY e.created_at DESC, e.id DESC LIMIT") {
				t.Errorf("page query lacks a stable newest-first order: %s", list.sql)
			}
		})
	}
}

func equalArgs(got, want []any) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// Run history exposes node inputs and outputs, so it must follow the same
// "private workflow" rule as the workflow list: tenant and company alone let
// any member read the runs of a private workflow they cannot open.
func TestExecutionReadsApplyPrivateWorkflowVisibility(t *testing.T) {
	const visibility = "workflow_shares"
	statements := map[string]func(*WorkflowStore, context.Context) error{
		"list": func(s *WorkflowStore, ctx context.Context) error {
			_, err := s.ListExecutions(ctx, wftypes.ExecutionListFilter{WorkflowID: "wf-1"})
			return err
		},
		"get": func(s *WorkflowStore, ctx context.Context) error {
			_, err := s.GetExecution(ctx, "exec-1")
			return err
		},
		"cancel": func(s *WorkflowStore, ctx context.Context) error {
			_, err := s.CancelExecution(ctx, "exec-1")
			return err
		},
	}
	for name, run := range statements {
		t.Run(name+" as a member", func(t *testing.T) {
			tx := &captureTx{noRow: name == "get", count: 1}
			store, ctx := executionTestStore(memberScope, tx)
			if err := run(store, ctx); err != nil && !errors.Is(err, NotFound()) {
				t.Fatalf("%s: %v", name, err)
			}
			if len(tx.calls) == 0 {
				t.Fatal("no statement was issued")
			}
			for _, call := range tx.calls {
				if !strings.Contains(call.sql, visibility) {
					t.Errorf("statement ignores private workflow visibility: %s", call.sql)
				}
				if len(call.args) == 0 || !hasArg(call.args, "user-9") {
					t.Errorf("statement is not bound to the caller: args %v", call.args)
				}
			}
		})
		t.Run(name+" as the system", func(t *testing.T) {
			tx := &captureTx{noRow: name == "get", count: 1}
			store, ctx := executionTestStore(systemScope, tx)
			if err := run(store, ctx); err != nil && !errors.Is(err, NotFound()) {
				t.Fatalf("%s: %v", name, err)
			}
			for _, call := range tx.calls {
				if strings.Contains(call.sql, visibility) {
					t.Errorf("a system read must see every run: %s", call.sql)
				}
			}
		})
	}

	// A run reads its own reservation whoever caused the trigger.
	tx := &captureTx{noRow: true}
	store, ctx := executionTestStore(memberScope, tx)
	if _, err := store.GetReservedExecution(ctx, "exec-1"); !errors.Is(err, NotFound()) {
		t.Fatalf("GetReservedExecution: %v", err)
	}
	if strings.Contains(tx.calls[0].sql, visibility) {
		t.Fatalf("a reservation read must not apply workflow visibility: %s", tx.calls[0].sql)
	}
}

func hasArg(args []any, want any) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

// The final write of a run that was cancelled meanwhile used to match zero
// rows (status <> 'cancelled' in its WHERE), return NotFound and skip the node
// results. The status guard now lives in the SET list, so the row always
// matches and the results are always stored.
func TestUpdateExecution_AlwaysStoresResults(t *testing.T) {
	started := time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC)
	ended := started.Add(3 * time.Second)
	exec := &wftypes.WorkflowExecution{
		ID: "exec-1", WorkflowID: "wf-1", TenantID: "tenant-1", CompanyID: "company-1",
		Status: wftypes.StatusCancelled, RuntimeVersion: "go-runtime/1", StartedAt: &started, EndedAt: &ended,
		NodeExecutions: []wftypes.NodeExecution{{NodeID: "n1", Status: wftypes.StatusCompleted, Outputs: map[string]any{"apiKey": "sk-1", "total": 5}}},
		CreatedAt:      started, UpdatedAt: ended,
	}
	tx := &captureTx{}
	store, ctx := executionTestStore(systemScope, tx)
	if err := store.UpdateExecution(ctx, exec); err != nil {
		t.Fatalf("UpdateExecution: %v", err)
	}
	if len(tx.calls) != 2 {
		t.Fatalf("statements = %d, want the metadata update and the results upsert", len(tx.calls))
	}
	update, data := tx.calls[0], tx.calls[1]
	set, where, ok := strings.Cut(update.sql, "WHERE")
	if !ok {
		t.Fatalf("update has no WHERE: %s", update.sql)
	}
	where, _, _ = strings.Cut(where, "RETURNING")
	if strings.Contains(where, "status") {
		t.Errorf("the final write must match a row whatever its status: WHERE%s", where)
	}
	for _, want := range []string{
		"status = CASE WHEN status IN ('submitted','executing') THEN $1 ELSE status END",
		"started_at = COALESCE(started_at, $4)",
		"runtime_version = COALESCE($6, runtime_version)",
	} {
		if !strings.Contains(set, want) {
			t.Errorf("SET lacks %q:\n%s", want, set)
		}
	}
	if written, _ := update.args[3].(*time.Time); written != &started || update.args[5] != "go-runtime/1" {
		t.Errorf("started_at and runtime_version are not written: args %v", update.args)
	}
	if update.args[6] != false {
		t.Errorf("an ordinary final write must keep the idempotency key, release flag = %v", update.args[6])
	}
	if !strings.Contains(data.sql, "INSERT INTO workflow_execution_data") || !strings.Contains(data.sql, "ON CONFLICT (execution_id) DO UPDATE") {
		t.Fatalf("second statement is not the results upsert: %s", data.sql)
	}
	stored, _ := data.args[1].(string)
	if !strings.Contains(stored, `"nodeId":"n1"`) || strings.Contains(stored, "sk-1") {
		t.Fatalf("stored node results = %s, want node n1 with credentials scrubbed", stored)
	}
	if data.args[2] != nil {
		t.Errorf("a write without a definition must keep the stored snapshot, got %v", data.args[2])
	}

	missing := &captureTx{noRow: true}
	store, ctx = executionTestStore(systemScope, missing)
	if err := store.UpdateExecution(ctx, exec); !errors.Is(err, NotFound()) {
		t.Fatalf("update of a missing row: %v, want not found", err)
	}
	if len(missing.calls) != 1 {
		t.Fatalf("a missing row must not get results written, statements = %d", len(missing.calls))
	}
}

// The final write keeps the status of a run that was finished from outside,
// but its caller went on to announce the status it had tried to write: a run
// cancelled through another replica was reported "completed" to its watchers
// and raised workflow.run.completed. The write now hands back what the row
// holds, and the caller speaks from that.
func TestFinalWrite_ReportsTheOutcomeTheRowHolds(t *testing.T) {
	startedAt := time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC)
	cancelledAt := startedAt.Add(2 * time.Second)
	ended := cancelledAt.Add(time.Second)
	writes := map[string]func(*WorkflowStore, context.Context, *wftypes.WorkflowExecution) error{
		"final write": (*WorkflowStore).UpdateExecution,
		"release":     (*WorkflowStore).ReleaseExecution,
	}
	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			exec := &wftypes.WorkflowExecution{
				ID: "exec-1", WorkflowID: "wf-1", TenantID: "tenant-1", CompanyID: "company-1",
				Status: wftypes.StatusCompleted, Error: "", EndedAt: &ended,
			}
			tx := &captureTx{outcome: storedOutcome{
				status: wftypes.StatusCancelled, err: "stopped by a user",
				startedAt: &startedAt, endedAt: &cancelledAt, deduplicationKey: "key-1",
			}}
			store, ctx := executionTestStore(systemScope, tx)
			if err := write(store, ctx, exec); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if !strings.Contains(tx.calls[0].sql, "RETURNING status, COALESCE(error,''), started_at, ended_at, COALESCE(deduplication_key,'')") {
				t.Fatalf("the final write does not read the outcome back:\n%s", tx.calls[0].sql)
			}
			if exec.Status != wftypes.StatusCancelled || exec.Error != "stopped by a user" || exec.DeduplicationKey != "key-1" ||
				exec.StartedAt == nil || !exec.StartedAt.Equal(startedAt) || exec.EndedAt == nil || !exec.EndedAt.Equal(cancelledAt) {
				t.Fatalf("the caller was left with status=%q error=%q startedAt=%v endedAt=%v key=%q, want what the row holds",
					exec.Status, exec.Error, exec.StartedAt, exec.EndedAt, exec.DeduplicationKey)
			}
		})
	}

	// A write that found no row leaves the record as the caller built it.
	exec := &wftypes.WorkflowExecution{ID: "exec-1", TenantID: "tenant-1", CompanyID: "company-1", Status: wftypes.StatusCompleted}
	store, ctx := executionTestStore(systemScope, &captureTx{noRow: true})
	if err := store.UpdateExecution(ctx, exec); !errors.Is(err, NotFound()) || exec.Status != wftypes.StatusCompleted {
		t.Fatalf("missing row: err=%v status=%q", err, exec.Status)
	}
}

// Only the stale-run reaper used to clear deduplication_key. A run recorded as
// interrupted by a graceful shutdown, or turned away by a full queue, kept it,
// so the redelivered trigger was answered with that record and never ran. The
// release rides on the final write and only applies while that write is the
// one ending the run.
func TestReleaseExecution_GivesUpTheKeyWithTheFinalWrite(t *testing.T) {
	ended := time.Date(2026, 10, 5, 9, 0, 3, 0, time.UTC)
	exec := &wftypes.WorkflowExecution{
		ID: "exec-1", WorkflowID: "wf-1", TenantID: "tenant-1", CompanyID: "company-1",
		Status: wftypes.StatusError, Error: wftypes.ErrorRunInterrupted, EndedAt: &ended,
		NodeExecutions: []wftypes.NodeExecution{{NodeID: "n1", Status: wftypes.StatusCompleted}},
	}
	tx := &captureTx{}
	store, ctx := executionTestStore(systemScope, tx)
	if err := store.ReleaseExecution(ctx, exec); err != nil {
		t.Fatalf("ReleaseExecution: %v", err)
	}
	if len(tx.calls) != 2 {
		t.Fatalf("statements = %d, want the metadata update and the results upsert", len(tx.calls))
	}
	update := tx.calls[0]
	const release = "deduplication_key = CASE WHEN $7::boolean AND status IN ('submitted','executing') THEN NULL ELSE deduplication_key END"
	if !strings.Contains(update.sql, release) {
		t.Fatalf("the final write cannot release the key:\n%s", update.sql)
	}
	if update.args[6] != true || update.args[0] != wftypes.StatusError || update.args[1] != wftypes.ErrorRunInterrupted {
		t.Fatalf("args = %v, want the interrupted outcome with the release flag set", update.args)
	}
	if stored, _ := tx.calls[1].args[1].(string); !strings.Contains(stored, `"nodeId":"n1"`) {
		t.Fatalf("a released run must still keep its node results, stored %s", stored)
	}
}

// Liveness is decided on one clock, the database's: it stamps every heartbeat,
// so it must also stamp the other writes of updated_at and judge silence.
// Thresholds computed from an application clock two minutes ahead made every
// healthy run look dead to that replica's reaper.
func TestExecutionLivenessUsesTheDatabaseClock(t *testing.T) {
	now := time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC)
	exec := func() *wftypes.WorkflowExecution {
		return &wftypes.WorkflowExecution{
			ID: "exec-1", WorkflowID: "wf-1", TenantID: "tenant-1", CompanyID: "company-1",
			Status: wftypes.StatusSubmitted, DeduplicationKey: "key-1", CreatedAt: now, UpdatedAt: now.Add(-time.Hour),
		}
	}
	writes := map[string]func(*WorkflowStore, context.Context) error{
		"create": func(s *WorkflowStore, ctx context.Context) error { return s.CreateExecution(ctx, exec()) },
		"mark running": func(s *WorkflowStore, ctx context.Context) error {
			_, err := s.MarkExecutionRunning(ctx, "exec-1", now)
			return err
		},
		"heartbeat": func(s *WorkflowStore, ctx context.Context) error {
			_, err := s.TouchExecution(ctx, "exec-1")
			return err
		},
		"final write": func(s *WorkflowStore, ctx context.Context) error { return s.UpdateExecution(ctx, exec()) },
		"release":     func(s *WorkflowStore, ctx context.Context) error { return s.ReleaseExecution(ctx, exec()) },
		"reclaim": func(s *WorkflowStore, ctx context.Context) error {
			_, err := s.ReclaimExecution(ctx, exec(), 2*time.Minute)
			return err
		},
		"stale sweep": func(s *WorkflowStore, ctx context.Context) error {
			_, err := s.FailStaleExecutions(ctx, 2*time.Minute, 15*time.Minute, 200)
			return err
		},
	}
	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			tx := &captureTx{}
			store, ctx := executionTestStore(systemScope, tx)
			if err := write(store, ctx); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			statement := tx.calls[0]
			stampedByDB := strings.Contains(statement.sql, "updated_at = NOW()") ||
				(strings.HasPrefix(strings.TrimSpace(statement.sql), "INSERT") && strings.Contains(statement.sql, ",NOW())"))
			if !stampedByDB {
				t.Errorf("updated_at is not stamped by the database clock:\n%s", statement.sql)
			}
			if strings.Contains(statement.sql, "updated_at <") && strings.Count(statement.sql, "updated_at < NOW() - make_interval(secs => $") != strings.Count(statement.sql, "updated_at <") {
				t.Errorf("silence is not measured against the database clock:\n%s", statement.sql)
			}
			if hasArg(statement.args, now.Add(-time.Hour)) {
				t.Errorf("the application's UpdatedAt reached the statement: args %v", statement.args)
			}
		})
	}
}

func TestCreateExecution_StoresWhatAReplayNeeds(t *testing.T) {
	now := time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC)
	graph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "n1", Type: "receive-erp-event"}}}
	exec := &wftypes.WorkflowExecution{
		ID: "exec-1", WorkflowID: "wf-1", TenantID: "tenant-1", CompanyID: "company-1",
		Status: wftypes.StatusSubmitted, Mode: wftypes.ExecutionModeEvent, RuntimeVersion: "go-runtime/1",
		Definition: &graph, WorkflowVersion: "2026-10-08T10:00:00Z", DeduplicationKey: "key-1",
		Input:     &wftypes.RunInput{TriggerKind: wftypes.TriggerKindERPEvent, Trigger: "enc:v1:sealed", ActingAs: "owner:u1"},
		CreatedAt: now, UpdatedAt: now,
	}
	tx := &captureTx{execTag: pgconn.NewCommandTag("INSERT 0 1")}
	store, ctx := executionTestStore(systemScope, tx)
	if err := store.CreateExecution(ctx, exec); err != nil {
		t.Fatalf("CreateExecution: %v", err)
	}
	insert, data := tx.calls[0], tx.calls[1]
	for _, column := range []string{"mode", "input_params", "runtime_version", "deduplication_key"} {
		if !strings.Contains(insert.sql, column) {
			t.Errorf("insert lacks column %s: %s", column, insert.sql)
		}
	}
	input, _ := insert.args[8].([]byte)
	if !strings.Contains(string(input), `"triggerKind":"erp_event"`) || !strings.Contains(string(input), `"trigger":"enc:v1:sealed"`) {
		t.Errorf("input_params = %s, want the sealed trigger snapshot", input)
	}
	if !hasArg(insert.args, wftypes.ExecutionModeEvent) || !hasArg(insert.args, "go-runtime/1") {
		t.Errorf("insert args = %v, want mode and runtime version", insert.args)
	}
	definition, _ := data.args[2].([]byte)
	if !strings.Contains(string(definition), `"receive-erp-event"`) {
		t.Errorf("definition snapshot = %s, want the graph at submit time", definition)
	}

	taken := &captureTx{execTag: pgconn.NewCommandTag("INSERT 0 0")}
	store, ctx = executionTestStore(systemScope, taken)
	if err := store.CreateExecution(ctx, exec); !errors.Is(err, wftypes.ErrExecutionExists) {
		t.Fatalf("insert over a taken id or key: %v, want ErrExecutionExists", err)
	}
	if len(taken.calls) != 1 {
		t.Fatalf("a rejected insert must not write execution data, statements = %d", len(taken.calls))
	}
}

func TestRunClaimStatements(t *testing.T) {
	now := time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC)

	t.Run("mark running only claims a submitted run", func(t *testing.T) {
		tx := &captureTx{}
		store, ctx := executionTestStore(systemScope, tx)
		if running, err := store.MarkExecutionRunning(ctx, "exec-1", now); err != nil || !running {
			t.Fatalf("running=%v err=%v", running, err)
		}
		if !strings.Contains(tx.calls[0].sql, "started_at = COALESCE(started_at, $2)") || !hasArg(tx.calls[0].args, wftypes.StatusSubmitted) {
			t.Fatalf("statement = %s args %v", tx.calls[0].sql, tx.calls[0].args)
		}
		gone := &captureTx{execTag: pgconn.NewCommandTag("UPDATE 0")}
		store, ctx = executionTestStore(systemScope, gone)
		if running, err := store.MarkExecutionRunning(ctx, "exec-1", now); err != nil || running {
			t.Fatalf("a cancelled run was claimed: running=%v err=%v", running, err)
		}
	})

	t.Run("heartbeat reports a run that is no longer running", func(t *testing.T) {
		gone := &captureTx{execTag: pgconn.NewCommandTag("UPDATE 0")}
		store, ctx := executionTestStore(systemScope, gone)
		if running, err := store.TouchExecution(ctx, "exec-1"); err != nil || running {
			t.Fatalf("running=%v err=%v, want false", running, err)
		}
		if !strings.Contains(gone.calls[0].sql, "status IN ('submitted','executing')") {
			t.Fatalf("heartbeat must only touch running rows: %s", gone.calls[0].sql)
		}
	})

	t.Run("stale sweep releases the idempotency key", func(t *testing.T) {
		tx := &captureTx{execTag: pgconn.NewCommandTag("UPDATE 4")}
		store, ctx := executionTestStore(systemScope, tx)
		failed, err := store.FailStaleExecutions(ctx, 2*time.Minute, 15*time.Minute, 200)
		if err != nil || failed != 4 {
			t.Fatalf("failed=%d err=%v", failed, err)
		}
		sql := tx.calls[0].sql
		for _, want := range []string{
			"deduplication_key = NULL", "status IN ('submitted','executing')", "FOR UPDATE SKIP LOCKED", "LIMIT $6",
			"GREATEST(COALESCE(started_at, created_at), (input_params->>'" + resumedAtInputKey + "')::timestamptz)",
			"< NOW() - make_interval(secs => $5)",
		} {
			if !strings.Contains(sql, want) {
				t.Errorf("sweep lacks %q: %s", want, sql)
			}
		}
		if !hasArg(tx.calls[0].args, wftypes.ErrorRunInterrupted) || !hasArg(tx.calls[0].args, wftypes.ErrorRunOverran) {
			t.Errorf("sweep args = %v, want both failure messages", tx.calls[0].args)
		}
		if tx.calls[0].args[1] != 120.0 || tx.calls[0].args[4] != 900.0 {
			t.Errorf("sweep args = %v, want the two ages in seconds (120, 900)", tx.calls[0].args)
		}
	})

	t.Run("reclaim resets the run only when it wins the row", func(t *testing.T) {
		exec := &wftypes.WorkflowExecution{
			ID: "exec-1", WorkflowID: "wf-1", TenantID: "tenant-1", CompanyID: "company-1",
			Status: wftypes.StatusSubmitted, DeduplicationKey: "key-1", CreatedAt: now, UpdatedAt: now,
		}
		won := &captureTx{}
		store, ctx := executionTestStore(systemScope, won)
		if reclaimed, err := store.ReclaimExecution(ctx, exec, 2*time.Minute); err != nil || !reclaimed {
			t.Fatalf("reclaimed=%v err=%v", reclaimed, err)
		}
		if len(won.calls) != 2 || !strings.Contains(won.calls[0].sql, "deduplication_key IS NULL AND status = $11") ||
			!strings.Contains(won.calls[0].sql, "updated_at < NOW() - make_interval(secs => $12)") {
			t.Fatalf("reclaim statements = %+v", won.calls)
		}
		if args := won.calls[0].args; len(args) != 12 || args[10] != wftypes.StatusError || args[11] != 120.0 {
			t.Fatalf("reclaim args = %v, want a released row to be a failed one and silence of 120 s", args)
		}
		lost := &captureTx{execTag: pgconn.NewCommandTag("UPDATE 0")}
		store, ctx = executionTestStore(systemScope, lost)
		if reclaimed, err := store.ReclaimExecution(ctx, exec, 2*time.Minute); err != nil || reclaimed {
			t.Fatalf("a live reservation was reclaimed: reclaimed=%v err=%v", reclaimed, err)
		}
		if len(lost.calls) != 1 {
			t.Fatalf("a lost reclaim must not reset execution data, statements = %d", len(lost.calls))
		}
	})

	// A run of the ERP event trigger queue waits in submitted for as long as
	// the backlog needs and is recovered by the queue. The sweep would fail it
	// and release its key; the reclaim would overwrite the queued event.
	t.Run("the sweep and the reclaim skip the event trigger queue", func(t *testing.T) {
		const skipQueue = "NOT COALESCE(input_params ? '_erp_event_trigger', false)"
		sweep := &captureTx{}
		store, ctx := executionTestStore(systemScope, sweep)
		if _, err := store.FailStaleExecutions(ctx, 2*time.Minute, 15*time.Minute, 200); err != nil {
			t.Fatal(err)
		}
		reclaim := &captureTx{}
		store, ctx = executionTestStore(systemScope, reclaim)
		exec := &wftypes.WorkflowExecution{ID: "exec-1", WorkflowID: "wf-1", TenantID: "tenant-1", CompanyID: "company-1", DeduplicationKey: "key-1"}
		if _, err := store.ReclaimExecution(ctx, exec, 2*time.Minute); err != nil {
			t.Fatal(err)
		}
		for name, sql := range map[string]string{"sweep": sweep.calls[0].sql, "reclaim": reclaim.calls[0].sql} {
			if !strings.Contains(sql, skipQueue) {
				t.Errorf("%s touches queue rows, want %q in: %s", name, skipQueue, sql)
			}
		}
	})
}

// The queue's own statements select rows by the predicate migration 000111
// indexes, and its recovery keeps the idempotency key of the run it fails: a
// repeated delivery must still find the row.
func TestEventTriggerQueueStatements(t *testing.T) {
	const queueRow = "input_params ? '_erp_event_trigger'"
	t.Run("claim takes one submitted queue row, fairly across tenants", func(t *testing.T) {
		none := &captureTx{noRow: true}
		store, ctx := executionTestStore(tenant.Scope{Role: "platform_admin"}, none)
		if run, err := store.ClaimEventTriggerExecution(ctx, 10); err != nil || run != nil {
			t.Fatalf("claim on an empty queue = %v, %v, want nothing", run, err)
		}
		sql := none.calls[0].sql
		// The tenant with the fewest executing runs is served first, a tenant
		// at its cap is passed over, and only the claimed row is locked.
		for _, want := range []string{queueRow, "FOR UPDATE OF e SKIP LOCKED LIMIT 1", "ORDER BY COALESCE(x.n, 0), e.created_at, e.id",
			"COALESCE(x.n, 0) < $3", "GROUP BY tenant_id", "e.mode", "e.input_params"} {
			if !strings.Contains(sql, want) {
				t.Errorf("claim lacks %q: %s", want, sql)
			}
		}
		if !hasArg(none.calls[0].args, wftypes.StatusSubmitted) || !hasArg(none.calls[0].args, wftypes.StatusExecuting) || !hasArg(none.calls[0].args, 10) {
			t.Errorf("claim args = %v, want submitted -> executing under the cap", none.calls[0].args)
		}
	})
	t.Run("recovery fails interrupted queue rows and keeps their key", func(t *testing.T) {
		tx := &captureTx{execTag: pgconn.NewCommandTag("UPDATE 2")}
		store, ctx := executionTestStore(tenant.Scope{Role: "platform_admin"}, tx)
		if n, err := store.MarkInterruptedEventTriggers(ctx, time.Now().Add(-30*time.Minute)); err != nil || n != 2 {
			t.Fatalf("marked=%d err=%v", n, err)
		}
		sql := tx.calls[0].sql
		if !strings.Contains(sql, queueRow) || strings.Contains(sql, "deduplication_key") {
			t.Errorf("recovery must select queue rows and leave their key alone: %s", sql)
		}
		if !hasArg(tx.calls[0].args, wftypes.StatusExecuting) || !hasArg(tx.calls[0].args, wftypes.StatusError) {
			t.Errorf("recovery args = %v, want executing -> error", tx.calls[0].args)
		}
	})
}

// Runs of one ERP record are filtered in SQL like every other filter.
func TestListExecutions_EntityFilter(t *testing.T) {
	tx := &captureTx{count: 3}
	store, ctx := executionTestStore(systemScope, tx)
	if _, err := store.ListExecutions(ctx, wftypes.ExecutionListFilter{EntityType: " Product ", EntityID: " p-1 "}); err != nil {
		t.Fatalf("ListExecutions: %v", err)
	}
	list := tx.calls[len(tx.calls)-1]
	where := whereClause(t, list.sql)
	for _, want := range []string{"e.entity_type = $3", "e.entity_id = $4"} {
		if !strings.Contains(where, want) {
			t.Errorf("WHERE lacks %q: %s", want, where)
		}
	}
	if list.args[2] != "Product" || list.args[3] != "p-1" {
		t.Errorf("entity args = %v", list.args)
	}
}

// The runs of the workflows on one trigger are filtered in SQL, and the count
// joins the workflows the filter reads.
func TestListExecutions_TriggerFilter(t *testing.T) {
	tx := &captureTx{count: 2}
	store, ctx := executionTestStore(systemScope, tx)
	if _, err := store.ListExecutions(ctx, wftypes.ExecutionListFilter{Trigger: " sale.created "}); err != nil {
		t.Fatalf("ListExecutions: %v", err)
	}
	count, list := tx.calls[0], tx.calls[len(tx.calls)-1]
	if !strings.Contains(whereClause(t, list.sql), "workflows.trigger = $3") || list.args[2] != "sale.created" {
		t.Errorf("trigger not filtered: %s %v", list.sql, list.args)
	}
	if !strings.Contains(count.sql, "JOIN workflows") {
		t.Errorf("the count cannot read the trigger without the workflows: %s", count.sql)
	}
}

// A page asked for by position is read from the run index after that run:
// no offset and no count. A full page names the position after it.
func TestListExecutions_KeysetPageSkipsTheCount(t *testing.T) {
	tx := &captureTx{}
	store, ctx := executionTestStore(systemScope, tx)
	after := &wftypes.ExecutionPosition{CreatedAt: time.Date(2026, 10, 1, 9, 0, 0, 123456000, time.UTC), ID: "run-9"}
	page, err := store.ListExecutions(ctx, wftypes.ExecutionListFilter{After: after, Page: 7, Size: 20})
	if err != nil {
		t.Fatalf("ListExecutions: %v", err)
	}
	if len(tx.calls) != 1 || page.Total != -1 {
		t.Fatalf("statements = %d total = %d, want the page alone and no count", len(tx.calls), page.Total)
	}
	list := tx.calls[0]
	if !strings.Contains(list.sql, "(e.created_at, e.id) < ($") {
		t.Errorf("keyset page lacks the position predicate: %s", list.sql)
	}
	n := len(list.args)
	if list.args[n-1] != 0 || list.args[n-2] != 20 {
		t.Errorf("keyset page args end with %v, want size 20 and offset 0", list.args[n-2:])
	}
	if page.Next != nil {
		t.Errorf("a short page names a next position: %+v", page.Next)
	}
}

// The count reads runs alone unless a visibility rule needs the workflow, and
// stops at maxCountedExecutions.
func TestListExecutions_CountIsBoundedAndJoinsOnlyForVisibility(t *testing.T) {
	for _, tc := range []struct {
		name     string
		scope    tenant.Scope
		wantJoin bool
	}{{"automation scope", systemScope, false}, {"member", memberScope, true}} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &captureTx{count: 5}
			store, ctx := executionTestStore(tc.scope, tx)
			if _, err := store.ListExecutions(ctx, wftypes.ExecutionListFilter{}); err != nil {
				t.Fatalf("ListExecutions: %v", err)
			}
			count := tx.calls[0].sql
			if got := strings.Contains(count, "JOIN workflows"); got != tc.wantJoin {
				t.Errorf("count joins workflows = %v, want %v: %s", got, tc.wantJoin, count)
			}
			if !strings.Contains(count, fmt.Sprintf("LIMIT %d) counted", maxCountedExecutions)) {
				t.Errorf("count is not bounded: %s", count)
			}
		})
	}
}
