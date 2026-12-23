package service

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// The SDK runs lookups on goroutines of its own, where a panic would end the
// server: it must come back as the lookup failing.
func TestERPAccess_APanickingFunctionIsAFailedLookup(t *testing.T) {
	erp := newERPFixture()
	functions.RegisterMapFunc(erp.registry, "getTaxSummary", func(context.Context, map[string]any) (any, error) {
		var missing map[string]int
		missing["boom"] = 1
		return nil, nil
	}, functions.WithPermission("invoice", plugincaps.ActionView), functions.WithReadOnly())

	result, err := erp.access(everything).Call(tenantCtx(), "getTaxSummary", nil)
	if result != nil || apperr.HTTPStatus(err) != http.StatusInternalServerError {
		t.Fatalf("result %v, err %v; want an internal error and no panic", result, err)
	}
}

func TestLookupBudget(t *testing.T) {
	budget := newLookupBudget(3, 1)
	release, err := budget.take(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// One at a time: a second call waits for the first to finish.
	entered := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		second, err := budget.take(context.Background())
		if err == nil {
			close(entered)
			second()
		}
	}()
	select {
	case <-entered:
		t.Fatal("two lookups ran at once")
	case <-time.After(20 * time.Millisecond):
	}
	release()
	wg.Wait()

	if last, err := budget.take(context.Background()); err != nil {
		t.Fatalf("the third of three lookups was refused: %v", err)
	} else {
		last()
	}
	if _, err := budget.take(context.Background()); err == nil || !strings.Contains(err.Error(), "used all its lookups") {
		t.Fatalf("a fourth lookup: err = %v, want the question's budget spent", err)
	}

	// A lookup that cannot start before the deadline says so instead of hanging.
	waiting := newLookupBudget(5, 1)
	hold, _ := waiting.take(context.Background())
	defer hold()
	expired, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := waiting.take(expired); err == nil {
		t.Fatal("a lookup started after its deadline")
	}
	if release, err := (*lookupBudget)(nil).take(context.Background()); err != nil {
		t.Fatalf("no budget means no limit: %v", err)
	} else {
		release()
	}
}

// "Today" in the prompt is the day on the company's calendar, as the ERP's
// own reports reckon it: not the server's.
func TestAssist_TellsTheModelTheCompanysDay(t *testing.T) {
	erp := newERPFixture()
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no time zone data")
	}
	svc, _, calls := assistant(t, erp, everything, turn(answers("Nothing was sold yet today.")))
	svc.zone = func(context.Context) *time.Location { return newYork }
	// 02:00 UTC on the 2nd is still the evening of the 1st in New York.
	svc.now = func() time.Time { return time.Date(2026, 12, 2, 2, 0, 0, 0, time.UTC) }

	if _, err := svc.Assist(tenantCtx(), question("What did we sell today?")); err != nil {
		t.Fatal(err)
	}
	system := (*calls)[0].body["system"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(system, "Today is Tuesday, 1 December 2026.") {
		t.Errorf("the prompt does not give the company's day:\n%s", system[:200])
	}
}

// silentProbe is a caller with no grants that records whether each check was
// made silently.
type silentProbe struct {
	mu     sync.Mutex
	silent []bool
}

func (p *silentProbe) CheckPermission(ctx context.Context, _, _ string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.silent = append(p.silent, plugincaps.IsSilentPermissionCheck(ctx))
	return apperr.Forbidden("no")
}

// Asking what the assistant can read must not log a refusal per topic.
func TestAssistantStatus_AsksWhatIsOnOfferQuietly(t *testing.T) {
	erp := newERPFixture()
	probe := &silentProbe{}
	access := erp.access(nil)
	access.Authz = probe
	svc := NewService(config.Config{AnthropicAPIKey: "k"}, &fakeQuota{}, WithERPAccess(access)).(*defaultService)

	if status := svc.AssistantStatus(tenantCtx()); status.Available || status.Reason != "no_access" {
		t.Fatalf("status = %+v", status)
	}
	if len(probe.silent) == 0 {
		t.Fatal("no permission was checked")
	}
	for i, silent := range probe.silent {
		if !silent {
			t.Fatalf("check %d would be audited as a denied request", i)
		}
	}
	// A lookup that is actually run is checked aloud.
	probe.silent = nil
	_, _ = access.Call(tenantCtx(), "getARAgingReport", nil)
	if len(probe.silent) != 1 || probe.silent[0] {
		t.Errorf("a real call was checked silently: %v", probe.silent)
	}
}

// A deployment set to a cheaper model is not moved to the dearer built-in
// default by a request that names it.
func TestAnthropicModelStaysTheConfiguredOne(t *testing.T) {
	cheap := anthropicClient{service: NewService(config.Config{AnthropicAPIKey: "k", AnthropicModel: "claude-haiku-5-5"}, &fakeQuota{}).(*defaultService)}
	for requested, want := range map[string]string{
		"":                 "claude-haiku-5-5",
		"claude-opus-5-5":  "claude-haiku-5-5",
		"claude-haiku-5-5": "claude-haiku-5-5",
		"gpt-4o":           "claude-haiku-5-5",
	} {
		if got := cheap.resolveModel(requested); got != want {
			t.Errorf("configured haiku, requested %q: got %q, want %q", requested, got, want)
		}
	}
	unset := anthropicClient{service: NewService(config.Config{AnthropicAPIKey: "k"}, &fakeQuota{}).(*defaultService)}
	if got := unset.resolveModel("claude-opus-5-5"); got != "claude-opus-5-5" {
		t.Errorf("no model configured: got %q", got)
	}
	t.Setenv("AI_ALLOWED_MODELS", "claude-opus-5-5")
	if got := cheap.resolveModel("claude-opus-5-5"); got != "claude-opus-5-5" {
		t.Errorf("a model the operator allowed was refused: got %q", got)
	}
}

func TestPlanReport_ReturnsTheReportOfTheLastRun(t *testing.T) {
	first := `{"title":"Sales total","dataset":"sales","measures":[{"agg":"sum","field":"total"}]}`
	second := `{"title":"Sales by margin","dataset":"sales","measures":[{"agg":"sum","field":"margin"}]}`

	t.Run("a later run the ERP refused leaves no report to show", func(t *testing.T) {
		erp := reportERP()
		svc, _, _ := planner(t, erp, mayReport,
			turn(asksFor("toolu_1", "run_report", first)),
			turn(asksFor("toolu_2", "run_report", second)),
			turn(answers("Sales have no margin, so that report could not be made.")),
		)
		erp.refuseFrom = 2

		got, err := svc.PlanReport(tenantCtx(), types.ReportRequest{Question: "sales, then by margin"})
		if err != nil {
			t.Fatal(err)
		}
		if got.Report != nil || got.Title != "" || !strings.Contains(got.Summary, "could not be made") {
			t.Errorf("got %+v: the words describe a failure, so no earlier report may ride along", got)
		}
	})

	t.Run("a report a refused run superseded is not handed back when the question then fails", func(t *testing.T) {
		erp := reportERP()
		erp.refuseFrom = 2
		svc, _, _ := planner(t, erp, mayReport,
			turn(asksFor("toolu_1", "run_report", first)),
			turn(asksFor("toolu_2", "run_report", second)),
			scripted{status: http.StatusInternalServerError, body: `{"type":"error","error":{"type":"api_error","message":"m"}}`},
		)
		got, err := svc.PlanReport(tenantCtx(), types.ReportRequest{Question: "sales, then by margin"})
		if err == nil {
			t.Fatalf("got %+v: the first report is not what was last asked for", got)
		}
	})

	t.Run("a report that ran is kept when only its description failed", func(t *testing.T) {
		erp := reportERP()
		svc, quota, _ := planner(t, erp, mayReport,
			turn(asksFor("toolu_1", "run_report", first)),
			scripted{status: http.StatusInternalServerError, body: `{"type":"error","error":{"type":"api_error","message":"m"}}`},
		)
		got, err := svc.PlanReport(tenantCtx(), types.ReportRequest{Question: "sales total"})
		if err != nil {
			t.Fatalf("the report ran but the request failed: %v", err)
		}
		if got.Report == nil || got.Title != "Sales total" || !strings.Contains(got.Summary, "description could not be written") {
			t.Errorf("got %+v", got)
		}
		if quota.calls != 1 || quota.tokens == 0 {
			t.Errorf("recorded %d calls, %d tokens", quota.calls, quota.tokens)
		}
	})
}

func TestCheckBill_SaysWhatItCouldNotVerify(t *testing.T) {
	bill := types.ExtractedBill{
		IsBill: true, SupplierName: "Nile Paper", BillNumber: "INV-1", BillDate: "2026-11-20",
		Lines: []types.ExtractedBillLine{
			{Description: "Paper", Quantity: num(10), UnitPrice: num(5), Amount: num(50)},
			{Description: "Ink", Quantity: num(2), Amount: num(30)},
			{Description: "Toner"},
			{Description: "Delivery", Amount: num(9)},
		},
		Total: num(120), Uncertain: []string{},
	}
	var unverified string
	codes := map[string]bool{}
	for _, check := range checkBill(bill) {
		codes[check.Code] = check.OK
		if check.Code == "unverified" {
			unverified = check.Message
		}
	}
	// Line 2 has a quantity without a price, line 3 no figures at all; the
	// delivery line, an amount alone, is whole.
	if !strings.Contains(unverified, "line 2, line 3") || strings.Contains(unverified, "line 4") {
		t.Errorf("unverified = %q", unverified)
	}
	if ok, checked := codes["line_amounts"]; checked && ok {
		t.Error("the lines were called consistent although two could not be checked")
	}
}

func TestExtractBill_AStoreThatIsDownIsNotAMissingFile(t *testing.T) {
	files := &memoryFiles{files: map[string][]byte{billKey: pdfBytes}, down: true}
	svc, _, calls := billReader(t, files, http.StatusOK, reads(t, paperBill))
	_, err := svc.ExtractBill(billCtx(), types.BillExtractRequest{FileKey: billKey})
	if apperr.HTTPStatus(err) < 500 || len(*calls) != 0 {
		t.Errorf("err = %v after %d model calls, want a server failure", err, len(*calls))
	}
}

func TestExtractBill_ALongDocumentSaysItIsTooLong(t *testing.T) {
	cut := `{"id":"msg_cut","type":"message","role":"assistant","model":"claude-opus-5-5",
		"content":[{"type":"text","text":"{\"is_bill\": true, \"lines\": [{\"description\": \"Pap"}],
		"stop_reason":"max_tokens","stop_sequence":null,
		"usage":{"input_tokens":900,"output_tokens":16000,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}`
	files := &memoryFiles{files: map[string][]byte{billKey: pdfBytes}}
	svc, quota, _ := billReader(t, files, http.StatusOK, cut)
	_, err := svc.ExtractBill(billCtx(), types.BillExtractRequest{FileKey: billKey})
	if apperr.HTTPStatus(err) != http.StatusUnprocessableEntity || !strings.Contains(err.Error(), "too long to read in one go") {
		t.Errorf("err = %v, want a 422 saying the document is too long", err)
	}
	if quota.tokens != 16900 {
		t.Errorf("recorded %d tokens, want what the reading cost", quota.tokens)
	}
}
