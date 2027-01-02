package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	budgetingtypes "github.com/LinearBits/linear-erp/internal/modules/budgeting/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterFunctions_budgetLifecycle(t *testing.T) {
	cases := []struct {
		fn, from, want string
		wantErr        bool
	}{
		{fn: "approveBudget", from: "draft", want: "approved"},
		{fn: "approveBudget", from: "approved", want: "approved"},
		{fn: "approveBudget", from: "closed", wantErr: true},
		{fn: "closeBudget", from: "approved", want: "closed"},
		{fn: "closeBudget", from: "draft", wantErr: true},
		{fn: "closeBudget", from: "closed", wantErr: true},
		{fn: "approveBudgetLine", from: "draft", want: "approved"},
		{fn: "approveBudgetLine", from: "approved", wantErr: true},
		{fn: "approveBudgetLine", from: "locked", wantErr: true},
		{fn: "lockBudgetLine", from: "approved", want: "locked"},
		{fn: "lockBudgetLine", from: "draft", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.fn+"/"+tc.from, func(t *testing.T) {
			entity := "Budget"
			if strings.HasSuffix(tc.fn, "Line") {
				entity = "BudgetLine"
			}
			deps, _ := depstest.Stored(t, entity, map[string]any{"id": "b-1", "name": "FY", "status": tc.from})
			reg := functions.NewRegistry()
			RegisterFunctions(reg, New(deps))
			out, err := reg.Dispatch(context.Background(), tc.fn, json.RawMessage(`{"id":"b-1"}`))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("%s from %s: expected an error", tc.fn, tc.from)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if m, _ := out.(map[string]any); m["status"] != tc.want {
				t.Fatalf("status = %v, want %s", m["status"], tc.want)
			}
		})
	}
}

// Budget and budget line approvals need the approve action, not edit.
func TestRegisterFunctions_requireApprovePermission(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	want := map[string]string{
		"approveBudget": "budget", "closeBudget": "budget",
		"approveBudgetLine": "budgetline", "lockBudgetLine": "budgetline",
	}
	for fn, resource := range want {
		perm, ok := reg.GetPermission(fn)
		if !ok || perm.Resource != resource || perm.Action != plugincaps.ActionApprove {
			t.Fatalf("%s permission = %+v (%v), want %s:approve", fn, perm, ok, resource)
		}
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := budgetingtypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}

func TestRegisterFunctions_rejectsArchivedRecordsAndArchivedParentBudget(t *testing.T) {
	deps, repo := depstest.Stored(t, "Budget",
		map[string]any{"id": "b-arch", "name": "Old", "status": "approved", "archived": true},
	)
	repo.Seed("BudgetLine",
		map[string]any{"id": "bl-arch", "budget_id": "b-arch", "name": "Line Arch", "status": "draft", "archived": true},
		map[string]any{"id": "bl-under-arch", "budget_id": "b-arch", "name": "Line Child", "status": "draft"},
	)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))

	for fn, id := range map[string]string{
		"closeBudget":       "b-arch",
		"approveBudgetLine": "bl-arch",
		"lockBudgetLine":    "bl-arch",
	} {
		if _, err := reg.Dispatch(context.Background(), fn, json.RawMessage(`{"id":"`+id+`"}`)); err == nil {
			t.Fatalf("%s on archived %s must fail", fn, id)
		}
	}
	if _, err := reg.Dispatch(context.Background(), "approveBudgetLine", json.RawMessage(`{"id":"bl-under-arch"}`)); err == nil {
		t.Fatal("approving line under an archived parent budget must fail")
	}
}
