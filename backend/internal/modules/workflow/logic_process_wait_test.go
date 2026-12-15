package workflow

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// recoveryRows serves recovery rows (tenant, company, started_by, id, status,
// updated_at) one per Next.
type recoveryRows struct {
	rows []workflowrepo.ProcessRunScope
	next int
}

func (r *recoveryRows) Close()                                       {}
func (r *recoveryRows) Err() error                                   { return nil }
func (r *recoveryRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *recoveryRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *recoveryRows) Values() ([]any, error)                       { return nil, nil }
func (r *recoveryRows) RawValues() [][]byte                          { return nil }
func (r *recoveryRows) Conn() *pgx.Conn                              { return nil }
func (r *recoveryRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }
func (r *recoveryRows) Next() bool {
	r.next++
	return r.next <= len(r.rows)
}

func (r *recoveryRows) Scan(dest ...any) error {
	row := r.rows[r.next-1]
	*(dest[0].(*string)), *(dest[1].(*string)), *(dest[2].(*string)) = row.TenantID, row.CompanyID, row.StartedBy
	*(dest[3].(*string)), *(dest[4].(*string)), *(dest[5].(*time.Time)) = row.ID, row.Status, row.UpdatedAt
	return nil
}

// recoveryPool answers the two recovery queries: the runs in flight and the
// waits that timed out.
type recoveryPool struct {
	emptyPool
	active, expired []workflowrepo.ProcessRunScope
}

func (p recoveryPool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "status = 'waiting'") {
		return &recoveryRows{rows: p.expired}, nil
	}
	return &recoveryRows{rows: p.active}, nil
}

func recoveryRow(id, status string) workflowrepo.ProcessRunScope {
	row := workflowrepo.ProcessRunScope{TenantID: "tenant-1", CompanyID: "company-1"}
	row.ID, row.Status, row.StartedBy = id, status, "user-7"
	return row
}

// The recovery pass pages through one list. Runs in flight and waits that
// timed out come from two queries; the pass must see them as the single
// id-ordered page a query over both would return, or its cursor would skip runs.
func TestListActiveProcessRuns_AddsTimedOutWaitsInIDOrder(t *testing.T) {
	svc := &Service{repo: NewRepository(recoveryPool{
		active:  []workflowrepo.ProcessRunScope{recoveryRow("run-b", "pending"), recoveryRow("run-d", "running"), recoveryRow("run-e", "pending")},
		expired: []workflowrepo.ProcessRunScope{recoveryRow("run-a", "waiting"), recoveryRow("run-c", "waiting")},
	})}

	runs, err := svc.ListActiveProcessRuns(context.Background(), 4, "")
	if err != nil {
		t.Fatalf("ListActiveProcessRuns: %v", err)
	}

	var got []string
	for _, run := range runs {
		got = append(got, run.ID+":"+run.Status)
	}
	want := []string{"run-a:waiting", "run-b:pending", "run-c:waiting", "run-d:running"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("recovery page = %v, want the first four runs of both sets in id order: %v", got, want)
	}
	if first := runs[0]; first != (orchestration.PendingProcessRun{
		ID: "run-a", TenantID: "tenant-1", CompanyID: "company-1", StartedBy: "user-7", Status: "waiting",
	}) {
		t.Fatalf("a timed-out wait must carry the scope its advance runs in: %+v", first)
	}
}

func TestMergeRecoveryPages(t *testing.T) {
	ids := func(rows []workflowrepo.ProcessRunScope) []string {
		out := make([]string, len(rows))
		for i, row := range rows {
			out[i] = row.ID + ":" + row.Status
		}
		return out
	}
	page := func(pairs ...string) []workflowrepo.ProcessRunScope {
		var rows []workflowrepo.ProcessRunScope
		for i := 0; i < len(pairs); i += 2 {
			rows = append(rows, recoveryRow(pairs[i], pairs[i+1]))
		}
		return rows
	}
	for _, tc := range []struct {
		name          string
		first, second []workflowrepo.ProcessRunScope
		limit         int
		want          []string
	}{
		{name: "nothing to recover", limit: 10, want: []string{}},
		{name: "only runs in flight", second: page("r1", "pending", "r2", "running"), limit: 10, want: []string{"r1:pending", "r2:running"}},
		{name: "only timed-out waits", first: page("r1", "waiting"), limit: 10, want: []string{"r1:waiting"}},
		{
			name: "the page is cut at the limit, not each set", first: page("r2", "waiting", "r4", "waiting"),
			second: page("r1", "pending", "r3", "pending"), limit: 3, want: []string{"r1:pending", "r2:waiting", "r3:pending"},
		},
		{
			name: "a run read in both states is listed once, as the first read has it", first: page("r1", "waiting"),
			second: page("r1", "running", "r2", "pending"), limit: 10, want: []string{"r1:waiting", "r2:pending"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ids(mergeRecoveryPages(tc.first, tc.second, tc.limit)); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("merged = %v, want %v", got, tc.want)
			}
		})
	}
}

// deadlineRunRepo serves one run that waits with a time limit.
type deadlineRunRepo struct {
	logicsvc.Repository
	run logicsvc.ProcessRunRecord
}

func (r deadlineRunRepo) GetLogicProcessRun(context.Context, string) (*logicsvc.ProcessRunRecord, error) {
	run := r.run
	return &run, nil
}

// The deadline of a waiting run is part of what the API returns for it. Between
// the logic service and the HTTP handler the run passes the root delegates,
// which once rebuilt it field by field and so dropped every field added later.
func TestLogicProcessRun_ReachesTheHandlerWithItsWaitDeadline(t *testing.T) {
	deadline := time.Date(2026, 10, 5, 12, 30, 0, 0, time.UTC)
	repo := deadlineRunRepo{run: logicsvc.ProcessRunRecord{
		ID: "run-1", LogicKey: "approval.route", Status: "waiting", WaitNodeID: "wait", WaitSignalName: "approval.decision",
		Checkpoint: wftypes.ProcessRunCheckpoint{WaitDeadline: &deadline},
	}}
	svc := &Service{logic: logicsvc.NewService(repo, logicsvc.Hooks{})}

	run, err := (&logicServiceAdapter{svc: svc}).GetLogicProcessRun(context.Background(), "run-1")
	if err != nil {
		t.Fatalf("GetLogicProcessRun: %v", err)
	}
	body, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(body, &wire); err != nil {
		t.Fatal(err)
	}
	if wire["waitDeadline"] != "2026-10-05T12:30:00Z" || wire["waitNodeId"] != "wait" {
		t.Fatalf("the run reached the handler without its wait deadline: %s", body)
	}
}
