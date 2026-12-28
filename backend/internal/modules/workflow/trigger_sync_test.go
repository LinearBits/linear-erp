package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSyncTriggersFromWorkflow_QueueWithoutTriggerRow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	ctx = tenant.WithScope(ctx, tenant.Scope{
		TenantID:  "3fe04af4-c111-55e1-950d-90b8d9fd3534",
		CompanyID: "d555dc6c-1fc7-5e80-ac79-b12a803b12dd",
		Role:      "platform_admin",
	})

	pool := testutil.OpenIntegrationPool(t, ctx)
	repo := NewRepository(pool)
	svc := &Service{repo: repo}

	wf := &wftypes.Workflow{
		ID:        "d6f4d4ea-be7d-46bc-89c1-cae21a4445c5",
		Trigger:   wftypes.TriggerHTTPHook,
		TenantID:  "3fe04af4-c111-55e1-950d-90b8d9fd3534",
		CompanyID: "d555dc6c-1fc7-5e80-ac79-b12a803b12dd",
	}
	if err := svc.SyncTriggersFromWorkflow(ctx, wf); err != nil {
		t.Fatalf("SyncTriggersFromWorkflow: %v", err)
	}
}

func TestTriggerRowIDsUseRegisteredNodeTypes(t *testing.T) {
	node := func(nodeType, input, value string) wftypes.Node {
		return wftypes.Node{Type: nodeType, Inputs: []wftypes.Parameter{{Name: input, Value: value}}}
	}

	cases := []struct {
		name  string
		nodes []wftypes.Node
		hook  string
	}{
		{name: "webhook node", nodes: []wftypes.Node{node("http-webhook", "endpointId", "ep-1")}, hook: "ep-1"},
		{name: "webhook without endpoint", nodes: []wftypes.Node{node("http-webhook", "endpointId", "")}},
		{name: "unrelated node", nodes: []wftypes.Node{node("erp-condition", "endpointId", "ep-x")}},
		// Node types the registry does not know cannot be saved, so they bind nothing.
		{name: "unregistered http request node", nodes: []wftypes.Node{node("receive-http-request", "endpointId", "ep-2")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := triggerEndpointID(tc.nodes); got != tc.hook {
				t.Fatalf("triggerEndpointID = %q, want %q", got, tc.hook)
			}
		})
	}
}

// triggerRowPool records the statements trigger sync runs and answers the
// upserts with the row they wrote.
type triggerRowPool struct {
	emptyPool
	statements []triggerStatement
}

type triggerStatement struct {
	sql  string
	args []any
}

func (p *triggerRowPool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.statements = append(p.statements, triggerStatement{sql, args})
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (p *triggerRowPool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.statements = append(p.statements, triggerStatement{sql, args})
	return mockRow{scanFunc: func(dest ...any) error {
		*(dest[0].(*string)) = args[0].(string)
		*(dest[1].(*string)) = args[3].(string)
		*(dest[2].(*bool)) = args[4].(bool)
		return nil
	}}
}

// find returns the single statement that writes to table with the given verb.
func (p *triggerRowPool) find(t *testing.T, verb, table string) triggerStatement {
	t.Helper()
	var found []triggerStatement
	for _, st := range p.statements {
		if strings.Contains(st.sql, verb+" "+table) {
			found = append(found, st)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s %s ran %d times, want once; statements: %+v", verb, table, len(found), p.statements)
	}
	return found[0]
}

func syncTestWorkflow(trigger string, enabled bool, nodes ...wftypes.Node) *wftypes.Workflow {
	return &wftypes.Workflow{
		ID: "wf-1", Trigger: trigger, Enabled: enabled, Nodes: nodes,
		TenantID: "3fe04af4-c111-55e1-950d-90b8d9fd3534", CompanyID: "company-1",
	}
}

func triggerNode(nodeType, input, value string) wftypes.Node {
	return wftypes.Node{ID: "t", Type: nodeType, Inputs: []wftypes.Parameter{{Name: input, Value: value}}}
}

// The trigger row carries the workflow's enabled flag: that row, not the
// workflows table, is what the scheduler claims a tick against.
func TestSyncTriggers_ScheduleRowFollowsTheEnabledFlag(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		pool := &triggerRowPool{}
		svc := &Service{repo: NewRepository(pool)}
		wf := syncTestWorkflow(wftypes.TriggerScheduled, enabled, triggerNode("receive-scheduled-trigger", "scheduleExpression", "0 2 * * *"))

		if err := svc.SyncTriggersFromWorkflow(context.Background(), wf); err != nil {
			t.Fatalf("SyncTriggersFromWorkflow(enabled=%v): %v", enabled, err)
		}
		upsert := pool.find(t, "INSERT INTO", "workflow_scheduled_triggers")
		if upsert.args[0] != "wf-1" || upsert.args[3] != "0 2 * * *" || upsert.args[4] != enabled {
			t.Fatalf("schedule row for enabled=%v = %v, want the cron expression with active=%v", enabled, upsert.args, enabled)
		}
	}
}

// A workflow whose trigger type changed must lose the rows of its old type;
// a schedule row left behind keeps firing a workflow that is no longer scheduled.
func TestSyncTriggers_RemovesRowsOfOtherTriggerKinds(t *testing.T) {
	cases := []struct {
		name    string
		wf      *wftypes.Workflow
		upserts []string
		deletes []string
	}{
		{
			name:    "schedule changed to manual",
			wf:      syncTestWorkflow(wftypes.TriggerManual, true, triggerNode("receive-scheduled-trigger", "scheduleExpression", "manual-execution")),
			deletes: []string{"workflow_scheduled_triggers", "workflow_endpoint_triggers"},
		},
		{
			name:    "webhook",
			wf:      syncTestWorkflow(wftypes.TriggerHTTPHook, true, triggerNode("http-webhook", "endpointId", "ep-1")),
			upserts: []string{"workflow_endpoint_triggers"},
			deletes: []string{"workflow_scheduled_triggers"},
		},
		{
			name:    "webhook trigger without an endpoint",
			wf:      syncTestWorkflow(wftypes.TriggerHTTPHook, true),
			deletes: []string{"workflow_scheduled_triggers", "workflow_endpoint_triggers"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := &triggerRowPool{}
			svc := &Service{repo: NewRepository(pool)}
			if err := svc.SyncTriggersFromWorkflow(context.Background(), tc.wf); err != nil {
				t.Fatalf("SyncTriggersFromWorkflow: %v", err)
			}
			for _, table := range tc.upserts {
				pool.find(t, "INSERT INTO", table)
			}
			for _, table := range tc.deletes {
				del := pool.find(t, "DELETE FROM", table)
				if del.args[0] != "wf-1" || del.args[1] != tc.wf.TenantID || del.args[2] != tc.wf.CompanyID {
					t.Fatalf("delete from %s bound %v, want the workflow's own scope", table, del.args)
				}
			}
			if got, want := len(pool.statements), len(tc.upserts)+len(tc.deletes); got != want {
				t.Fatalf("statements = %d, want %d: %+v", got, want, pool.statements)
			}
		})
	}
}

func TestIgnoreTriggerNotFound(t *testing.T) {
	t.Run("not found is no-op", func(t *testing.T) {
		if err := ignoreTriggerNotFound(errNotFound); err != nil {
			t.Fatalf("expected nil, got %v", err)
		}
	})
	t.Run("nil stays nil", func(t *testing.T) {
		if err := ignoreTriggerNotFound(nil); err != nil {
			t.Fatalf("expected nil, got %v", err)
		}
	})
	t.Run("other errors pass through", func(t *testing.T) {
		other := context.Canceled
		if err := ignoreTriggerNotFound(other); !errors.Is(err, other) {
			t.Fatalf("expected original error, got %v", err)
		}
	})
}
