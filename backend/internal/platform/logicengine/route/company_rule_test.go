package route

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type ruleRunner struct {
	runner.Executor
	texts  []string
	output map[string]any
	err    error
	input  map[string]any
	// decides is false when somebody only asked what the rule would say.
	decides bool
}

func (r *ruleRunner) OwnTexts(context.Context, string) ([]string, error) { return r.texts, nil }

func (r *ruleRunner) Execute(ctx context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	r.input = input
	_, r.decides = runner.SubjectOf(ctx)
	return &runner.Result{Output: r.output, Trace: map[string]any{"source": "company"}}, r.err
}

type roleRows struct{ plugincaps.CRUDPort }

func (roleRows) ListData(context.Context, string, map[string]any, int32, int32) ([]map[string]any, error) {
	return []map[string]any{{"id": "role-7", "name": "Head of stores", "base_role_type": "manager"}}, nil
}

func approverTokens(chain *approvalchain.Chain) []string {
	if chain == nil {
		return nil
	}
	stage := chain.Stages[0]
	out := []string{stage.Approver.Token()}
	for _, other := range stage.Others {
		out = append(out, other.Token())
	}
	return out
}

func TestTheCompanysRuleAnswersAsAChain(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "accountant"})
	for name, tc := range map[string]struct {
		rule ruleRunner
		want []string
	}{
		"both roles decide":              {ruleRunner{output: map[string]any{"primary_approver_role": "supervisor", "secondary_approver_role": "company_admin"}}, []string{"supervisor", "company_admin"}},
		"a role of the company's own":    {ruleRunner{output: map[string]any{"primary_approver_role": "Head of stores"}}, []string{"role-7"}},
		"nobody needs to":                {ruleRunner{output: map[string]any{"auto_approve": true, "primary_approver_role": "supervisor"}}, nil},
		"a role that cannot decide":      {ruleRunner{output: map[string]any{"primary_approver_role": "cashier"}}, []string{"supervisor", "company_admin"}},
		"a rule that cannot be followed": {ruleRunner{err: errors.New("broken")}, []string{"supervisor", "company_admin"}},
	} {
		t.Run(name, func(t *testing.T) {
			rule := tc.rule
			runner.Register(&rule)
			t.Cleanup(func() { runner.Register(nil) })
			chain, err := CompanyRule{}.Route(ctx, roleRows{}, approvalchain.RecordSupplierBill, 750)
			if err != nil {
				t.Fatal(err)
			}
			if got := approverTokens(chain); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("the bill goes to %v, want %v", got, tc.want)
			}
			if rule.input["entity_type"] != approvalchain.RecordSupplierBill || rule.input["amount"] != 750.0 || rule.input["requester_role"] != "accountant" {
				t.Fatalf("the rule was asked with %v", rule.input)
			}
		})
	}
}

func TestTheRuleSpeaksForTheRecordsItNames(t *testing.T) {
	runner.Register(&ruleRunner{texts: []string{"purchase_order", "Supplier_Bill", "supervisor"}})
	t.Cleanup(func() { runner.Register(nil) })
	for recordType, want := range map[string]bool{approvalchain.RecordSupplierBill: true, approvalchain.RecordTimesheet: false} {
		if got, err := (CompanyRule{}).Names(t.Context(), recordType); got != want || err != nil {
			t.Errorf("names %s = %v, %v", recordType, got, err)
		}
	}
}

// The rule is told which record it routes, and decides about it. A preview
// asks the same and decides nothing.
func TestTheRuleIsToldWhichRecordItRoutes(t *testing.T) {
	ctx := approvalchain.ForRecord(tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}), "inv-1")
	rule := &ruleRunner{output: map[string]any{"primary_approver_role": "supervisor"}}
	runner.Register(rule)
	t.Cleanup(func() { runner.Register(nil) })
	if _, err := (CompanyRule{}).Route(ctx, roleRows{}, approvalchain.RecordSupplierBill, 750); err != nil {
		t.Fatal(err)
	}
	if rule.input["entity_id"] != "inv-1" || !rule.decides {
		t.Errorf("the rule was asked with %v, deciding = %v", rule.input, rule.decides)
	}
	if PreviewApprovalRoute(ctx, approvalchain.RecordSupplierBill, "inv-1", 750, ""); rule.decides {
		t.Error("a preview decides about the record")
	}
}
