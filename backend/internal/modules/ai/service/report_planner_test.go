package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var salesDataset = map[string]any{
	"key": "sales", "title": "Sales", "description": "One record per sale.", "date_field": "sale_date",
	"fields": []any{
		map[string]any{"name": "sale_date", "title": "Sale date", "kind": "date"},
		map[string]any{"name": "cashier_name", "title": "Cashier", "kind": "text"},
		map[string]any{"name": "status", "title": "Status", "kind": "text", "help": "completed or voided."},
		map[string]any{"name": "total", "title": "Total", "kind": "money", "measure": true},
	},
}

// reportERP is a function registry with the dashboard's report functions,
// each answering from the fixture and recording its calls.
func reportERP() *erpFixture {
	f := &erpFixture{registry: functions.NewRegistry(), result: map[string]any{}, fail: map[string]error{}, disabled: map[string]bool{}}
	f.result[reportDatasetsFunction] = map[string]any{"datasets": []any{salesDataset}}
	f.result[reportValuesFunction] = map[string]any{"values": []any{map[string]any{"value": "Mona Adel", "count": 12}}}
	f.result[reportRunFunction] = map[string]any{
		"dataset": "sales", "rows": []any{map[string]any{"sale_date": "2026-11-01", "sum_total": 180.25}, map[string]any{"sale_date": "2026-12-01", "sum_total": 20}},
		"truncated": false, "notes": []any{"Completed sales only."},
	}
	for _, name := range []string{reportDatasetsFunction, reportValuesFunction, reportRunFunction} {
		functions.RegisterMapFunc(f.registry, name, func(ctx context.Context, payload map[string]any) (any, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.calls = append(f.calls, ran{function: name, tenantID: tenant.FromContext(ctx).TenantID, payload: payload})
			if name == reportRunFunction && f.refuseFrom > 0 {
				runs := 0
				for _, call := range f.calls {
					if call.function == name {
						runs++
					}
				}
				if runs >= f.refuseFrom {
					return nil, apperr.Validation(`Sales has no field "margin"`)
				}
			}
			if err := f.fail[name]; err != nil {
				// A refusal the model can correct is given once.
				delete(f.fail, name)
				return nil, err
			}
			return f.result[name], nil
		}, functions.WithPermission("report", plugincaps.ActionView), functions.WithReadOnly())
	}
	return f
}

func (f *erpFixture) reportAccess(perms grants) ERPAccess {
	access := f.access(perms)
	access.Owners = func() map[string]string {
		return map[string]string{reportDatasetsFunction: "dashboard", reportValuesFunction: "dashboard", reportRunFunction: "dashboard"}
	}
	return access
}

var mayReport = grants{"report:view": true}

func planner(t *testing.T, erp *erpFixture, perms grants, turns ...scripted) (*defaultService, *fakeQuota, *[]claudeCall) {
	t.Helper()
	quota := &fakeQuota{}
	svc := NewService(config.Config{AnthropicAPIKey: "k"}, quota, WithERPAccess(erp.reportAccess(perms))).(*defaultService)
	svc.now = func() time.Time { return time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC) }
	calls := &[]claudeCall{}
	svc.client.Transport = claudeScript(t, calls, turns...)
	return svc, quota, calls
}

func (f *erpFixture) ranOf(function string) []ran {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []ran
	for _, call := range f.calls {
		if call.function == function {
			out = append(out, call)
		}
	}
	return out
}

const monthlySales = `{"title":"Mona's sales by month","dataset":"sales",
	"columns":[{"field":"sale_date","bucket":"month"}],"measures":[{"agg":"sum","field":"total"}],
	"filters":[{"field":"cashier_name","op":"eq","value":"Mona Adel"}],
	"date_from":"2026-01-01","date_to":"2026-12-31","limit":null,
	"tenant_id":"another-workspace","company_id":"another-company"}`

func TestPlanReport_TheModelWritesTheSpecAndTheERPRunsItAsTheCaller(t *testing.T) {
	erp := reportERP()
	svc, quota, calls := planner(t, erp, mayReport,
		turn(asksFor("toolu_1", "field_values", `{"dataset":"sales","field":"cashier_name"}`)),
		turn(asksFor("toolu_2", "run_report", monthlySales)),
		turn(answers("Mona's completed sales for each month of 2026.")),
	)

	got, err := svc.PlanReport(tenantCtx(), types.ReportRequest{Question: "  Mona's sales by month this year  "})
	if err != nil {
		t.Fatal(err)
	}

	first := (*calls)[0].body
	system := first["system"].([]any)[0].(map[string]any)["text"].(string)
	for _, want := range []string{
		"Today is Wednesday, 2 December 2026.",
		"sales (Sales): One record per sale. Its periods go by sale_date",
		"- total (money, measure): Total",
		"- status (text): Status. completed or voided.",
	} {
		if !strings.Contains(system, want) {
			t.Errorf("instructions lack %q", want)
		}
	}
	if names := toolNames(first); !reflect.DeepEqual(names, []string{"run_report", "field_values"}) {
		t.Errorf("tools = %v", names)
	}
	if roles := roles(t, first); !reflect.DeepEqual(roles, []string{"user"}) {
		t.Errorf("roles = %v", roles)
	}
	asked := first["messages"].([]any)[0].(map[string]any)["content"].([]any)[0].(map[string]any)["text"]
	if asked != "Mona's sales by month this year" {
		t.Errorf("question sent = %q", asked)
	}

	values := erp.ranOf(reportValuesFunction)
	if len(values) != 1 || values[0].payload["field"] != "cashier_name" || values[0].tenantID != "00000000-0000-0000-0000-000000000001" {
		t.Errorf("value lookups = %+v", values)
	}
	runs := erp.ranOf(reportRunFunction)
	if len(runs) != 1 {
		t.Fatalf("ran %d reports, want 1", len(runs))
	}
	// Only the specification reaches the function: not the title, and not a
	// workspace the model named.
	wantSpec := map[string]any{
		"dataset":   "sales",
		"columns":   []any{map[string]any{"field": "sale_date", "bucket": "month"}},
		"measures":  []any{map[string]any{"agg": "sum", "field": "total"}},
		"filters":   []any{map[string]any{"field": "cashier_name", "op": "eq", "value": "Mona Adel"}},
		"date_from": "2026-01-01", "date_to": "2026-12-31",
	}
	if !reflect.DeepEqual(runs[0].payload, wantSpec) {
		t.Errorf("spec run = %+v\nwant %+v", runs[0].payload, wantSpec)
	}
	if runs[0].tenantID != "00000000-0000-0000-0000-000000000001" {
		t.Errorf("ran in workspace %q", runs[0].tenantID)
	}

	// The model is told how the run went, not the figures.
	told := lookupResults(t, (*calls)[2].body)
	if len(told) != 1 {
		t.Fatalf("%d results for the run, want 1", len(told))
	}
	var outcome map[string]any
	if err := json.Unmarshal([]byte(resultText(told[0])), &outcome); err != nil {
		t.Fatalf("run outcome is not JSON: %v", err)
	}
	if outcome["ran"] != true || outcome["rows"] != 2.0 || len(outcome) != 4 || strings.Contains(resultText(told[0]), "180.25") {
		t.Errorf("the model was told %s", resultText(told[0]))
	}

	if got.Title != "Mona's sales by month" || got.Summary != "Mona's completed sales for each month of 2026." {
		t.Errorf("title %q, summary %q", got.Title, got.Summary)
	}
	if !reflect.DeepEqual(got.Report, erp.result[reportRunFunction]) {
		t.Errorf("report = %+v, want what the ERP returned", got.Report)
	}
	if got.Provider != types.ProviderAnthropic || got.Model != "claude-opus-5-5" || got.Usage.TotalTokens != 120+120+300 {
		t.Errorf("provider %q, model %q, usage %+v", got.Provider, got.Model, got.Usage)
	}
	if quota.calls != 1 || quota.tokens != got.Usage.TotalTokens {
		t.Errorf("recorded %d calls and %d tokens, want one call with every turn's tokens", quota.calls, quota.tokens)
	}
}

func TestPlanReport_ARefusedSpecIsCorrected(t *testing.T) {
	erp := reportERP()
	erp.fail[reportRunFunction] = apperr.Validation(`Sales has no field "margin"`)
	svc, _, calls := planner(t, erp, mayReport,
		turn(asksFor("toolu_1", "run_report", `{"title":"Margin","dataset":"sales","measures":[{"agg":"sum","field":"margin"}]}`)),
		turn(asksFor("toolu_2", "run_report", `{"title":"Sales total","dataset":"sales","measures":[{"agg":"sum","field":"total"}]}`)),
		turn(answers("The total of completed sales.")),
	)
	got, err := svc.PlanReport(tenantCtx(), types.ReportRequest{Question: "total margin"})
	if err != nil {
		t.Fatal(err)
	}
	refused := lookupResults(t, (*calls)[1].body)
	if len(refused) != 1 || refused[0]["is_error"] != true || !strings.Contains(resultText(refused[0]), `Sales has no field "margin"`) {
		t.Errorf("the model was not told why the ERP refused: %+v", refused)
	}
	if got.Title != "Sales total" || got.Report == nil {
		t.Errorf("title %q, report %+v; want the report that ran", got.Title, got.Report)
	}
}

func TestPlanReport_SaysWhyWhenNoReportFits(t *testing.T) {
	erp := reportERP()
	svc, quota, _ := planner(t, erp, mayReport, turn(answers("Payroll is not something a report can be made from here. I can report on sales.")))
	got, err := svc.PlanReport(tenantCtx(), types.ReportRequest{Question: "salaries by department"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Report != nil || got.Title != "" || !strings.HasPrefix(got.Summary, "Payroll is not") {
		t.Errorf("got %+v, want no report and the reason", got)
	}
	if len(erp.ranOf(reportRunFunction)) != 0 || quota.calls != 1 {
		t.Errorf("ran %d reports, recorded %d calls", len(erp.ranOf(reportRunFunction)), quota.calls)
	}
}

func TestPlanReport_ChangesTheReportOnScreen(t *testing.T) {
	erp := reportERP()
	svc, _, calls := planner(t, erp, mayReport, turn(answers("Nothing to change.")))
	_, err := svc.PlanReport(tenantCtx(), types.ReportRequest{
		Question: "by quarter instead",
		Current: map[string]any{
			"dataset": "sales", "columns": []any{map[string]any{"field": "sale_date", "bucket": "month"}},
			"tenant_id": "another-workspace", "limit": nil,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	asked, _ := (*calls)[0].body["messages"].([]any)[0].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	want := "The report on screen has this specification:\n" +
		`{"columns":[{"bucket":"month","field":"sale_date"}],"dataset":"sales"}` +
		"\n\nChange it as asked: by quarter instead"
	if asked != want {
		t.Errorf("message = %q\nwant %q", asked, want)
	}
}

func TestPlanReport_NeedsAccessBeforeAnyModelCall(t *testing.T) {
	ask := types.ReportRequest{Question: "sales by month"}
	reason := func(err error) any {
		var appErr *apperr.AppError
		if !errors.As(err, &appErr) {
			return nil
		}
		details, _ := appErr.Details.(map[string]any)
		return details["reason"]
	}

	t.Run("no permission to run reports", func(t *testing.T) {
		erp := reportERP()
		svc, quota, calls := planner(t, erp, grants{})
		_, err := svc.PlanReport(tenantCtx(), ask)
		if apperr.HTTPStatus(err) != 403 || reason(err) != "no_access" || len(*calls) != 0 || len(erp.calls) != 0 || quota.calls != 0 {
			t.Errorf("err = %v after %d model and %d ERP calls", err, len(*calls), len(erp.calls))
		}
	})
	t.Run("the dashboard app is off", func(t *testing.T) {
		erp := reportERP()
		erp.disabled["dashboard"] = true
		svc, _, calls := planner(t, erp, mayReport)
		if _, err := svc.PlanReport(tenantCtx(), ask); apperr.HTTPStatus(err) != 403 || reason(err) != "no_access" || len(*calls) != 0 {
			t.Errorf("err = %v after %d model calls", err, len(*calls))
		}
	})
	t.Run("nothing the caller may report on", func(t *testing.T) {
		erp := reportERP()
		erp.result[reportDatasetsFunction] = map[string]any{"datasets": []any{}}
		svc, _, calls := planner(t, erp, mayReport)
		if _, err := svc.PlanReport(tenantCtx(), ask); apperr.HTTPStatus(err) != 403 || reason(err) != "no_access" || len(*calls) != 0 {
			t.Errorf("err = %v after %d model calls", err, len(*calls))
		}
	})
	t.Run("no Claude key", func(t *testing.T) {
		svc := NewService(config.Config{}, &fakeQuota{}, WithERPAccess(reportERP().reportAccess(mayReport))).(*defaultService)
		if _, err := svc.PlanReport(tenantCtx(), ask); apperr.HTTPStatus(err) != 400 || reason(err) != "not_configured" {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("no question", func(t *testing.T) {
		svc, _, calls := planner(t, reportERP(), mayReport)
		if _, err := svc.PlanReport(tenantCtx(), types.ReportRequest{Question: "  "}); apperr.HTTPStatus(err) != 400 || len(*calls) != 0 {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("over the AI budget", func(t *testing.T) {
		svc, quota, calls := planner(t, reportERP(), mayReport)
		quota.blocked = true
		if _, err := svc.PlanReport(tenantCtx(), ask); apperr.HTTPStatus(err) != 429 || len(*calls) != 0 {
			t.Errorf("err = %v after %d model calls", err, len(*calls))
		}
	})
}
