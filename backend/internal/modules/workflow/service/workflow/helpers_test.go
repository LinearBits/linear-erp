package workflowsvc

import (
	"context"
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestNormalizeWorkflowTags_DedupesAndTrims(t *testing.T) {
	got := wftypes.NormalizeTags([]string{" sale ", "sale", "", "pos"})
	want := []string{"sale", "pos"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

// Save validation must reject exactly what the scheduler cannot run: these
// expressions used to be saved without error and then never fired.
func TestValidateScheduleExpression(t *testing.T) {
	tests := []struct {
		expr      string
		wantInErr string // empty: valid
	}{
		{"", ""},
		{"0 9 * * 1", ""},
		{"0 9 * * MON-FRI", ""},
		{"0 9 * * 7", ""},
		{"5/15 * * * *", ""},
		{"@daily", ""},
		{"0 9 * *", "5 fields"},
		{"0 9 * * 1 extra", "5 fields"},
		{"61 * * * *", "minute"},
		{"61 25 * * *", "minute"},
		{"0 25 * * *", "hour"},
		{"0 9 * * 8", "day-of-week"},
		{"0 0 31 2 *", "never runs"},
	}
	for _, tc := range tests {
		err := validateScheduleExpression(tc.expr)
		if tc.wantInErr == "" {
			if err != nil {
				t.Errorf("expr=%q err=%v, want valid", tc.expr, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("expr=%q accepted, want an error mentioning %q", tc.expr, tc.wantInErr)
			continue
		}
		if !strings.Contains(err.Error(), tc.wantInErr) || !strings.Contains(err.Error(), tc.expr) {
			t.Errorf("expr=%q err=%q, want it to name the expression and %q", tc.expr, err, tc.wantInErr)
		}
	}
}

func TestValidateScheduleTimezone(t *testing.T) {
	for _, zone := range []string{"", "UTC", "Asia/Riyadh", "America/New_York"} {
		if err := validateScheduleTimezone(zone); err != nil {
			t.Errorf("zone=%q err=%v, want valid", zone, err)
		}
	}
	for _, zone := range []string{"Riyadh", "GMT+3 (Arabia)", "Mars/Olympus_Mons"} {
		if err := validateScheduleTimezone(zone); err == nil || !strings.Contains(err.Error(), zone) {
			t.Errorf("zone=%q err=%v, want an error naming the zone", zone, err)
		}
	}
}

// A scheduled workflow with a schedule or timezone the scheduler cannot run is
// refused at save with a validation error, not stored to fail silently.
func TestScheduledWorkflowIsValidatedAtSave(t *testing.T) {
	trigger := func(expr, zone string) []wftypes.Node {
		return []wftypes.Node{{ID: "t1", Type: "receive-scheduled-trigger", Inputs: []wftypes.Parameter{
			{Name: "scheduleExpression", Type: "string", Value: expr},
			{Name: "timezone", Type: "string", Value: zone},
		}}}
	}
	svc := New(Config{Repo: newMemoryRepo(), Exec: stubGraphExecutor{}})
	tests := []struct {
		name      string
		nodes     []wftypes.Node
		wantInErr string // empty: valid
	}{
		{"valid schedule and zone", trigger("0 9 * * MON-FRI", "Asia/Riyadh"), ""},
		{"valid schedule, company zone", trigger("*/5 * * * *", ""), ""},
		{"out-of-range minute", trigger("61 * * * *", ""), "minute"},
		{"unknown timezone", trigger("0 9 * * *", "Riyadh"), "Riyadh"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "00000000-0000-0000-0000-000000000001", CompanyID: "c", UserID: "u1", Role: "manager",
			})
			err := svc.ValidateWorkflowDefinition(ctx, &wftypes.Workflow{
				ID: "wf-1", Trigger: wftypes.TriggerScheduled, Nodes: tc.nodes,
			})
			if tc.wantInErr == "" {
				if err != nil {
					t.Fatalf("err = %v, want valid", err)
				}
				return
			}
			if err == nil {
				t.Fatal("definition accepted, want a validation error")
			}
			if status := apperr.HTTPStatus(err); status != 422 {
				t.Fatalf("status = %d (%v), want 422", status, err)
			}
			if !strings.Contains(err.Error(), tc.wantInErr) {
				t.Fatalf("err = %q, want it to mention %q", err, tc.wantInErr)
			}
		})
	}
}

func TestExtractScheduleExpression(t *testing.T) {
	nodes := []wftypes.Node{{
		Type:   "receive-scheduled-trigger",
		Inputs: []wftypes.Parameter{{Name: "scheduleExpression", Value: "0 8 * * *"}},
	}}
	if got := wftypes.ScheduleExpression(nodes); got != "0 8 * * *" {
		t.Fatalf("got %q", got)
	}
}

func TestTopoSort_DetectsCycle(t *testing.T) {
	nodes := []wftypes.Node{
		{ID: "a"}, {ID: "b"},
	}
	edges := []wftypes.Edge{
		{Source: "a", Target: "b"},
		{Source: "b", Target: "a"},
	}
	if _, err := wftypes.TopoSort(nodes, edges); err == nil {
		t.Fatal("expected cycle error")
	}
}

func TestTopoSort_LinearOrder(t *testing.T) {
	nodes := []wftypes.Node{
		{ID: "a"}, {ID: "b"}, {ID: "c"},
	}
	edges := []wftypes.Edge{
		{Source: "a", Target: "b"},
		{Source: "b", Target: "c"},
	}
	order, err := wftypes.TopoSort(nodes, edges)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(order, ",") != "a,b,c" {
		t.Fatalf("order=%v", order)
	}
}
