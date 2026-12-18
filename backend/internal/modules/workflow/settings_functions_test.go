package workflow

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

type recordedFlags struct{ patches []map[string]bool }

func (r *recordedFlags) SetCompanyFlags(_ context.Context, flags map[string]bool) error {
	r.patches = append(r.patches, flags)
	return nil
}

// The rule switches patch only the flags the page sent, and the engine
// limits shown are the ones runs use.
func TestWorkflowSettingsFunctions(t *testing.T) {
	reg := functions.NewRegistry()
	flags := &recordedFlags{}
	registerSettingsFunctions(reg, flags)

	out, err := reg.Dispatch(context.Background(), "setWorkflowRuleSwitches", json.RawMessage(`{"promotion_rules":false,"loyalty_rules":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(flags.patches, []map[string]bool{{"advanced_promotions": false, "pos_loyalty_program": true}}) {
		t.Fatalf("patches = %v", flags.patches)
	}
	info := out.(*WorkflowSettingsInfo)
	if info.Limits.RunTimeoutSeconds != 600 || info.Limits.StepTimeoutSeconds != 120 ||
		info.Limits.MaxStepsPerRun != 500 || info.Limits.MaxEventChainDepth != 3 || info.Limits.MaxItemsPerStep != 10_000 {
		t.Fatalf("limits = %+v", info.Limits)
	}
	if _, err := reg.Dispatch(context.Background(), "setWorkflowRuleSwitches", json.RawMessage(`{"pos_returns":true}`)); err == nil {
		t.Fatal("an unknown switch was accepted")
	}
	perm, _ := reg.GetPermission("setWorkflowRuleSwitches")
	if perm.Resource != "workflow" || perm.Action != "configure" {
		t.Fatalf("setWorkflowRuleSwitches permission = %+v", perm)
	}
}
