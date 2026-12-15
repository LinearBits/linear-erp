package service

import (
	"fmt"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
)

// asksForMany is one turn of the model asking for several tool calls at once.
func asksForMany(name string, inputs ...string) string {
	blocks := make([]string, len(inputs))
	for i, input := range inputs {
		blocks[i] = fmt.Sprintf(`{"type":"tool_use","id":"toolu_%d","name":%q,"input":%s}`, i+1, name, input)
	}
	return `{"id":"msg_many","type":"message","role":"assistant","model":"claude-opus-5-5",
		"content":[` + strings.Join(blocks, ",") + `],
		"stop_reason":"tool_use","stop_sequence":null,
		"usage":{"input_tokens":100,"output_tokens":20,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}`
}

// The model may ask for any number of report runs in one turn, a prompt in
// the company's own data included: each is a query against the ERP, so one
// question runs at most reportPlannerMaxLookups of them.
func TestPlanReport_RunsABoundedNumberOfReports(t *testing.T) {
	asked := reportPlannerMaxLookups + 5
	inputs := make([]string, asked)
	for i := range inputs {
		inputs[i] = fmt.Sprintf(`{"title":"Top %d","dataset":"sales","measures":[{"agg":"count"}],"limit":%d}`, i+1, i+1)
	}
	erp := reportERP()
	svc, _, calls := planner(t, erp, mayReport,
		turn(asksForMany("run_report", inputs...)),
		turn(answers("Sales counted.")),
	)

	if _, err := svc.PlanReport(tenantCtx(), types.ReportRequest{Question: "count sales every way"}); err != nil {
		t.Fatal(err)
	}
	if runs := len(erp.ranOf(reportRunFunction)); runs != reportPlannerMaxLookups {
		t.Fatalf("ran %d reports for one question, want %d", runs, reportPlannerMaxLookups)
	}
	results := lookupResults(t, (*calls)[1].body)
	if len(results) != asked {
		t.Fatalf("%d tool results, want one per call (%d)", len(results), asked)
	}
	refused := 0
	for _, result := range results {
		if strings.Contains(resultText(result), "used all its lookups") {
			refused++
		}
	}
	if refused != asked-reportPlannerMaxLookups {
		t.Fatalf("%d calls were told the budget is spent, want %d", refused, asked-reportPlannerMaxLookups)
	}
}
