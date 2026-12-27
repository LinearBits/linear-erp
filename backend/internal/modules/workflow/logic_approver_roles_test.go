package workflow

import (
	"errors"
	"slices"
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
)

func approverWarnings(t *testing.T, table []byte, roles ...map[string]any) []decisiontable.LintIssue {
	t.Helper()
	svc := newUnitService()
	svc.people = people{crud: &recordShelf{rows: map[string][]map[string]any{"Role": roles}}}
	return svc.lintApprovers(deskCtx("company_admin"), &workflowbundle.Bundle{
		Key: "approval.route", Tables: []decisiontable.DecisionTable{{ID: "t", Content: table}},
	})
}

func TestApproverRoles_TheStandardRuleNamesOnlyRolesThatCanDecide(t *testing.T) {
	strict, err := newUnitService().resolveLogicTemplateBundle(t.Context(), "variant:approval.route.purchase_order_strict")
	if err != nil {
		t.Fatal(err)
	}
	for name, table := range map[string][]byte{"the standard one": logicdefaults.ApprovalRouteJDM, "the strict one": strict.Tables[0].Content} {
		if issues := approverWarnings(t, table); len(issues) != 0 {
			t.Errorf("%s: %+v", name, issues)
		}
	}
}

func TestApproverRoles_ARoleThatMayNotOpenTheRecordIsReported(t *testing.T) {
	asks, answers := []string{"entity_type", "amount"}, []string{"auto_approve", "primary_approver_role", "secondary_approver_role"}
	const closed = "“Supervisor” may not open a payroll run or a budget, so whoever has that role cannot look at what they approve. Name another role, or let this one see it"
	payroll := []string{`"payroll_run"`, "", "false", `"company_admin"`, ""}
	for name, tc := range map[string]struct {
		rows [][]string
		want []string
	}{
		"two kinds in one row": {
			[][]string{{`"budget", "payroll_run"`, "", "false", `"supervisor"`, ""}},
			[]string{"1 " + closed},
		},
		"the second approver": {
			[][]string{{`"budget"`, "", "false", `"manager"`, `"supervisor"`}},
			[]string{"1 " + strings.Replace(closed, "a payroll run or ", "", 1)},
		},
		"a row that decides itself": {
			[][]string{{`"budget"`, "< 100", "true", `"supervisor"`, ""}},
			nil,
		},
		"a manager": {
			[][]string{{`"budget"`, "", "false", `"manager"`, ""}},
			nil,
		},
		"the rest once the kind has gone to somebody else": {
			[][]string{payroll, {`"budget"`, "", "false", `"manager"`, ""}, {"", "", "false", `"supervisor"`, ""}},
			nil,
		},
		"the rest while small ones only have gone to somebody else": {
			[][]string{payroll, {`"budget"`, "< 100", "false", `"manager"`, ""}, {"", "", "false", `"supervisor"`, ""}},
			[]string{"3 " + strings.Replace(closed, "a payroll run or ", "", 1)},
		},
		"everything but": {
			[][]string{payroll, {`!= "budget"`, "", "false", `"supervisor"`, ""}, {`"budget"`, "", "false", `"manager"`, ""}},
			nil,
		},
		"a role that approves nothing": {
			[][]string{{`"purchase_order"`, "", "false", `"cashier"`, ""}},
			[]string{`1 "cashier" is not a role of this company that can approve: choose company admin, manager, supervisor, or a custom role based on one of them`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, issue := range approverWarnings(t, ruleTable(t, asks, answers, tc.rows...)) {
				if issue.Code != decisiontable.LintApproverRole || issue.Severity != decisiontable.SeverityWarning {
					t.Errorf("issue = %+v, want a warning about the approver", issue)
				}
				got = append(got, string(rune('0'+issue.Row))+" "+issue.Message)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("warnings = %q\nwant %q", got, tc.want)
			}
		})
	}
}

// A role of the company's own counts with the rights of the role it is based
// on, and by its name in the message.
func TestApproverRoles_ARoleOfTheCompanysOwn(t *testing.T) {
	table := ruleTable(t, []string{"entity_type"}, []string{"primary_approver_role"}, []string{`"budget"`, `"Shift lead"`})
	lead := map[string]any{"id": "0b0f6a3c-1c1f-4c58-9a6f-1d2f3a4b5c6d", "name": "Shift lead", "base_role_type": "supervisor", "is_active": true}
	issues := approverWarnings(t, table, lead)
	if len(issues) != 1 || !strings.HasPrefix(issues[0].Message, "“Shift lead” may not open a budget") {
		t.Errorf("issues = %+v, want the company's role by its name", issues)
	}
	if issues := approverWarnings(t, table); len(issues) != 1 || !strings.Contains(issues[0].Message, "is not a role of this company") {
		t.Errorf("issues = %+v, want a role nobody has reported", issues)
	}
}

func TestApproverRoles_ARuleThatCouldNotBeCheckedCanBePublished(t *testing.T) {
	svc := newUnitService()
	svc.people = people{crud: &recordShelf{err: errors.New("no connection")}}
	issues, err := svc.lintLogicTables(deskCtx("company_admin"), workflowcatalog.EntryByKey("approval.route"), &workflowbundle.Bundle{
		Key: "approval.route", Tables: []decisiontable.DecisionTable{{ID: "t", Content: logicdefaults.ApprovalRouteJDM}},
	})
	if err != nil || len(issues) != 1 || issues[0].Severity != decisiontable.SeverityWarning || !strings.Contains(issues[0].Message, "were not checked") {
		t.Errorf("issues = %+v (%v), want a warning that nobody looked at the approvers", issues, err)
	}
}

func TestApproverRoles_ARowBehindAnotherStepIsNotGuessedAt(t *testing.T) {
	behind := decisiontable.Row{Table: "Rest", Number: 1, AfterStep: true}
	if kinds := kindsSentBy(behind, approvalchain.RecordTypes); len(kinds) != 0 {
		t.Errorf("kinds = %v, want none: another step may have sent them elsewhere", kinds)
	}
	behind.Conditions = map[string]string{approvalRuleKind: `"budget"`}
	if kinds := kindsSentBy(behind, approvalchain.RecordTypes); !slices.Equal(kinds, []string{"budget"}) {
		t.Errorf("kinds = %v, want the one it names", kinds)
	}
}
