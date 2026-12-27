package workflowsvc

import (
	"slices"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestValidateGraph_NamesASettingThatAnotherOneAsksFor(t *testing.T) {
	svc, ctx := validationService(t)
	const approval, action = "workflow-request-approval", "erp-record-action"
	on := func(entity, verb string, more ...wftypes.Parameter) []wftypes.Parameter {
		return append([]wftypes.Parameter{param("entityType", entity), param("action", verb), param("entityId", "{{entity.id}}")}, more...)
	}
	for name, tc := range map[string]struct {
		step   string
		inputs []wftypes.Parameter
		wire   string
		want   []string
	}{
		"nobody is asked":                         {approval, []wftypes.Parameter{param("title", "Pay it?")}, "", []string{"approverRole"}},
		"a role":                                  {approval, []wftypes.Parameter{param("title", "Pay it?"), param("approverRole", "manager")}, "", nil},
		"a role that is blank":                    {approval, []wftypes.Parameter{param("title", "Pay it?"), param("approverType", "role"), param("approverRole", " ")}, "", []string{"approverRole"}},
		"one person, nobody named":                {approval, []wftypes.Parameter{param("title", "Pay it?"), param("approverType", "user"), param("approverRole", "manager")}, "", []string{"approverUserId"}},
		"one person, read from the record":        {approval, []wftypes.Parameter{param("title", "Pay it?"), param("approverType", "user"), param("approverUserId", "{{entity.owner_id}}")}, "", nil},
		"the kind is only known in the run":       {approval, []wftypes.Parameter{param("title", "Pay it?"), param("approverType", "{{entity.kind}}")}, "", nil},
		"the role comes over a connection":        {approval, []wftypes.Parameter{param("title", "Pay it?")}, "approverRole", nil},
		"late, and nobody to go to":               {approval, []wftypes.Parameter{param("title", "Pay it?"), param("approverRole", "manager"), param("escalateAfterHours", 24.0)}, "", []string{"escalateToRole"}},
		"late, and nobody to go to, as a text":    {approval, []wftypes.Parameter{param("title", "Pay it?"), param("approverRole", "manager"), param("escalateAfterHours", "24")}, "", []string{"escalateToRole"}},
		"never late":                              {approval, []wftypes.Parameter{param("title", "Pay it?"), param("approverRole", "manager"), param("escalateAfterHours", 0.0)}, "", nil},
		"rejecting says why":                      {action, on("Expense", "reject"), "", []string{"reason"}},
		"rejecting says why, by any spelling":     {action, on("expense", " Reject "), "", []string{"reason"}},
		"rejecting with a reason from the record": {action, on("Expense", "reject", param("reason", "{{entity.notes}}")), "", nil},
		"approving needs none":                    {action, on("Expense", "approve"), "", nil},
		"an action nobody knows":                  {action, on("Expense", "polish"), "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			steps := []wftypes.Node{{ID: "t", Type: "receive-vt-event"}, {ID: "s", Type: tc.step, Inputs: tc.inputs}}
			wire := wftypes.Edge{ID: "e", Source: "t", Target: "s"}
			if tc.wire != "" {
				wire.SourceOutput, wire.TargetInput = "payload", tc.wire
			}
			issues, err := svc.ValidateGraph(ctx, steps, []wftypes.Edge{wire})
			if err != nil {
				t.Fatal(err)
			}
			var missing []string
			for _, issue := range issues {
				if issue.Code == wftypes.IssueMissingRequiredInput && issue.NodeID == "s" && issue.Severity == wftypes.IssueSeverityWarning {
					missing = append(missing, issue.Field)
				}
			}
			if !slices.Equal(missing, tc.want) {
				t.Fatalf("missing %q, want %q (%v)", missing, tc.want, issueKeys(issues))
			}
			if err := svc.CheckGraph(ctx, steps, []wftypes.Edge{wire}); err != nil {
				t.Fatalf("a draft can be saved half done: %v", err)
			}
		})
	}
}
