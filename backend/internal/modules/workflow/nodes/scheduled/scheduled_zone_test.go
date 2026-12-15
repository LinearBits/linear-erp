package scheduled

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// A run started by hand reports its tick in the company's timezone, as the
// timezone input describes, not in UTC.
func TestManualRunUsesTheCompanyTimezone(t *testing.T) {
	res, _ := ReceiveScheduledTriggerNode{}.Execute(nodes.NodeContext{Env: nodes.Env{Timezone: "Africa/Cairo"}, Inputs: map[string]any{}})
	if res.Outputs["timezone"] != "Africa/Cairo" || res.Outputs["scheduleExpression"] != manualExpression {
		t.Fatalf("outputs = %#v", res.Outputs)
	}
}
