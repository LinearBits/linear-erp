package workflow

import (
	"context"
	"fmt"
	"strings"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A run's record keeps what its steps received and produced. The run acted as
// the workflow's owner, so that data is what the owner may read, and whoever
// reads the run may hold less: the workflow view permission alone opens a run.
// A run is therefore shown to its reader through the reader's own rights:
//
//   - a run about a record type the reader may not view (a payslip, a payroll
//     run, any other) shows which steps ran and how they ended, without what
//     they carried;
//   - a reader without the pay permissions (employeecompensation:view,
//     payslip:view, payrollrun:view) reads step data without pay, bank and
//     tax fields, wherever a step put them
//     (entitypolicy.OutboundEventPayload, the rule events leave the server by).
//
// Text a step composed (a notification's message) is not taken apart: the
// first rule keeps the runs of pay events closed, and a workflow that writes a
// salary into a message has published it to that message's readers already.

const (
	runDataHiddenRecord = "record"
	runDataHiddenPay    = "pay"
)

// payPermissions are the grants that open pay figures; a reader holding all
// of them reads step data as stored.
var payPermissions = []string{"employeecompensation", "payslip", "payrollrun"}

func readerMayReadPay(ctx context.Context) bool {
	authz := authorizationPort()
	for _, resource := range payPermissions {
		if authz.CheckPermission(ctx, resource, plugincaps.ActionView) != nil {
			return false
		}
	}
	return true
}

// eventOf is the event a run was started by, nil for a run without one.
func eventOf(run *wftypes.WorkflowExecution) map[string]any {
	for _, step := range run.NodeExecutions {
		if payload, ok := step.Outputs["payload"].(map[string]any); ok {
			return payload
		}
	}
	return nil
}

// showRunToReader rewrites a run that was read for the caller of ctx so it
// holds only what that caller may read. A context without a user or a role is
// the server itself and reads the run as stored.
func showRunToReader(ctx context.Context, run *wftypes.WorkflowExecution) {
	if run == nil {
		return
	}
	scope := tenant.FromContext(ctx)
	if scope.UserID == "" && scope.Role == "" {
		return
	}
	if right := viewRightOf(run.EntityType, run.EntityID, eventOf(run)); !right.none() && !right.heldBy(ctx) {
		for i := range run.NodeExecutions {
			step := &run.NodeExecutions[i]
			step.Inputs, step.Outputs, step.Items = nil, nil, nil
		}
		run.Parameters = nil
		run.EntityName = ""
		run.DataHidden = runDataHiddenRecord
		run.DataHiddenReason = fmt.Sprintf("You are not allowed to view %s records, so what the steps of this run received and produced is not shown.", right.on(run.EntityType))
		return
	}
	if readerMayReadPay(ctx) {
		return
	}
	hints := stepRecordHints(run)
	changed := false
	for i := range run.NodeExecutions {
		step := &run.NodeExecutions[i]
		hint := hints[step.NodeID]
		if t, _ := step.Inputs["entityType"].(string); t != "" {
			hint = recordEventHint(t)
		}
		var c bool
		if step.Inputs, c = withoutPay(hint, step.Inputs); c {
			changed = true
		}
		if step.Outputs, c = withoutPay(hint, step.Outputs); c {
			changed = true
		}
		for j := range step.Items {
			if step.Items[j].JSON, c = withoutPay(hint, step.Items[j].JSON); c {
				changed = true
			}
		}
	}
	var c bool
	if run.Parameters, c = withoutPay("", run.Parameters); c {
		changed = true
	}
	if changed {
		run.DataHidden = runDataHiddenPay
		run.DataHiddenReason = "Pay, bank and tax fields are left out of this run's step data: you do not hold the permissions to view them."
	}
}

// nameRunsForReader leaves out the names of records that the caller of ctx may
// not view. A context without a user or a role is the server itself.
func nameRunsForReader(ctx context.Context, runs []wftypes.WorkflowExecution) {
	scope := tenant.FromContext(ctx)
	if scope.UserID == "" && scope.Role == "" {
		return
	}
	hidden := map[string]bool{}
	for i := range runs {
		run := &runs[i]
		if run.EntityName == "" {
			continue
		}
		hide, asked := hidden[run.EntityType]
		if !asked {
			right := viewRightOf(run.EntityType, run.EntityID, nil)
			hide = !right.none() && !right.heldBy(ctx)
			if _, announced := recordfields.AnnouncedFields(run.EntityType); announced && right.none() {
				// Seen by whoever sees the record it hangs on, which a list does not know.
				hide = true
			}
			hidden[run.EntityType] = hide
		}
		if hide {
			run.EntityName = ""
		}
	}
}

// withoutPay returns m without the fields a reader lacking the pay
// permissions may not see, and whether anything was removed.
func withoutPay(eventHint string, m map[string]any) (map[string]any, bool) {
	if len(m) == 0 {
		return m, false
	}
	clean := entitypolicy.OutboundEventPayload(eventHint, m)
	return clean, countFields(clean) != countFields(m)
}

func countFields(v any) int {
	switch t := v.(type) {
	case map[string]any:
		n := len(t)
		for _, item := range t {
			n += countFields(item)
		}
		return n
	case []any:
		n := 0
		for _, item := range t {
			n += countFields(item)
		}
		return n
	case []map[string]any:
		n := 0
		for _, item := range t {
			n += countFields(item)
		}
		return n
	}
	return 0
}

// recordEventHint names a record type the way OutboundEventPayload reads an
// event name, so the fields of that record are judged as the record's own.
func recordEventHint(entityType string) string {
	switch entitypolicy.NormalizeEntity(entityType) {
	case "employee", "employeechange":
		return "employee.record"
	case "payslip", "payslipline", "salarycomponent", "employeesalarycomponent":
		return "payslip.record"
	case "payrollrun", "payrollliability", "payrollremittance", "payrollpayment", "employeeloan", "employeeloanentry", "payrollleaveday", "payrollpaidday", "payrolltaxbracket", "payrollpayitem",
		"finalsettlement", "finalsettlementline":
		return "payroll_run.record"
	}
	return ""
}

// stepRecordHints tells, per step of the run's definition, which kind of
// record its data is: the event of the trigger step, or the record type a
// step is set to read or write.
func stepRecordHints(run *wftypes.WorkflowExecution) map[string]string {
	hints := map[string]string{}
	if run.Definition == nil {
		return hints
	}
	for _, node := range run.Definition.Nodes {
		for _, input := range node.Inputs {
			value, _ := input.Value.(string)
			switch input.Name {
			case "eventName":
				if hints[node.ID] == "" {
					hints[node.ID] = strings.ToLower(strings.TrimSpace(value))
				}
			case "entityType":
				if hint := recordEventHint(value); hint != "" {
					hints[node.ID] = hint
				}
			}
		}
	}
	return hints
}
