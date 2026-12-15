//go:build live

package service

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// The live smoke tests call the real Claude API, so they cost money and need
// the network. They are out of every normal run: build them with the "live"
// tag and give them a key.
//
//	ANTHROPIC_API_KEY=... go test -tags=live ./erp/internal/modules/ai/service/ -run TestLive -v
//
// They hold the request shapes to what the API accepts (authentication, the
// fallback beta, effort, tool definitions, the bill reader's output schema,
// a PDF document) and check that the model does the job each feature gives
// it. The ERP side is a fixture: no database and no company data are involved.

func liveConfig(t *testing.T) config.Config {
	t.Helper()
	key := strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY"))
	if key == "" {
		t.Skip("ANTHROPIC_API_KEY is not set")
	}
	return config.Config{
		AnthropicAPIKey: key, AnthropicModel: os.Getenv("ANTHROPIC_MODEL"),
		AIProvider: types.ProviderAnthropic, AITimeoutSeconds: 180,
	}
}

func TestLive_ChatAnswers(t *testing.T) {
	svc := NewService(liveConfig(t), &fakeQuota{}).(*defaultService)
	resp, err := svc.Chat(tenantCtx(), types.ChatRequest{
		Messages:  []types.ChatMessage{{Role: "system", Content: "Answer in one word."}, {Role: "user", Content: "What is the capital of Egypt?"}},
		MaxTokens: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("model %s answered %q with %d tokens", resp.Model, resp.Text, resp.Usage.TotalTokens)
	if !strings.Contains(resp.Text, "Cairo") || resp.Provider != types.ProviderAnthropic || resp.Usage.TotalTokens == 0 {
		t.Errorf("response = %+v", resp)
	}

	// The call other modules (workflow steps) make.
	text, err := svc.Generate(tenantCtx(), plugincaps.AITextRequest{
		Messages:  []plugincaps.AIMessage{{Role: "user", Content: "Reply with the single word: pong"}},
		MaxTokens: 20,
	})
	if err != nil || !strings.Contains(strings.ToLower(text.Text), "pong") {
		t.Errorf("Generate = %+v, %v", text, err)
	}
}

func TestLive_AssistantLooksFiguresUp(t *testing.T) {
	erp := newERPFixture()
	erp.result["getARAgingReport"] = map[string]any{
		"as_of": "2026-12-02", "total_outstanding": 18250.75,
		"customers": []any{
			map[string]any{"name": "Nile Trading", "current": 4000, "days_1_30": 2250.75, "over_90": 12000},
		},
	}
	svc := NewService(liveConfig(t), &fakeQuota{}, WithERPAccess(erp.access(everything))).(*defaultService)

	got, err := svc.Assist(tenantCtx(), question("How much do customers owe us in total, and who owes the most?"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("model %s, %d tokens, steps %+v\n%s", got.Model, got.Usage.TotalTokens, got.Steps, got.Text)
	if len(got.Steps) == 0 || !got.Steps[0].OK {
		t.Errorf("no successful lookup: %+v", got.Steps)
	}
	if !strings.Contains(strings.ReplaceAll(got.Text, ",", ""), "18250.75") || !strings.Contains(got.Text, "Nile Trading") {
		t.Errorf("the answer does not carry the figures that were looked up:\n%s", got.Text)
	}
	for _, call := range erp.calls {
		if call.tenantID != "00000000-0000-0000-0000-000000000001" {
			t.Errorf("%s ran in workspace %q", call.function, call.tenantID)
		}
	}
}

func TestLive_ReportPlannerWritesASpec(t *testing.T) {
	erp := reportERP()
	svc := NewService(liveConfig(t), &fakeQuota{}, WithERPAccess(erp.reportAccess(mayReport))).(*defaultService)

	got, err := svc.PlanReport(tenantCtx(), types.ReportRequest{Question: "Total sales by month this year for the cashier Mona"})
	if err != nil {
		t.Fatal(err)
	}
	runs := erp.ranOf(reportRunFunction)
	t.Logf("model %s, %d tokens, title %q\nsummary: %s\nvalue lookups: %+v\nspecs run: %+v",
		got.Model, got.Usage.TotalTokens, got.Title, got.Summary, erp.ranOf(reportValuesFunction), runs)
	if got.Report == nil || got.Title == "" || got.Summary == "" || len(runs) == 0 {
		t.Fatalf("no report was made: %+v", got)
	}
	spec := runs[len(runs)-1].payload
	if spec["dataset"] != "sales" {
		t.Errorf("dataset = %v", spec["dataset"])
	}
	encoded := fmt.Sprint(spec)
	for _, want := range []string{"sale_date", "month", "sum", "total", "cashier_name", "Mona Adel"} {
		if !strings.Contains(encoded, want) {
			t.Errorf("the specification lacks %q: %s", want, encoded)
		}
	}
	// The cashier's name was looked up before it was filtered on.
	if len(erp.ranOf(reportValuesFunction)) == 0 {
		t.Errorf("the planner filtered on a name without looking the field's values up")
	}
}

// textPDF is a one-page PDF of lines of text in Helvetica.
func textPDF(lines []string) []byte {
	var content strings.Builder
	content.WriteString("BT /F1 11 Tf 16 TL 50 790 Td\n")
	escape := strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`)
	for _, line := range lines {
		content.WriteString("(" + escape.Replace(line) + ") Tj T*\n")
	}
	content.WriteString("ET")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", content.Len(), content.String()),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>",
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return buf.Bytes()
}

func TestLive_BillReaderReadsAPDF(t *testing.T) {
	bill := textPDF([]string{
		"NILE PAPER CO.",
		"Tax registration no. 123-456-789",
		"",
		"TAX INVOICE",
		"Invoice no:    INV-2041",
		"Invoice date:  20 November 2026",
		"Due date:      20 December 2026",
		"Your order:    PO-77",
		"Bill to:       Acme Trading LLC",
		"All amounts in EGP",
		"",
		"Description              Qty    Unit price      Amount",
		"A4 paper, 80 gsm          10        120.50     1205.00",
		"Delivery                   1         95.00       95.00",
		"",
		"Subtotal                                       1300.00",
		"VAT 14%                                         182.00",
		"Total due                                      1482.00",
	})
	files := &memoryFiles{files: map[string][]byte{billKey: bill}}
	svc := NewService(liveConfig(t), &fakeQuota{}, WithFiles(files)).(*defaultService)

	got, err := svc.ExtractBill(billCtx(), types.BillExtractRequest{FileKey: billKey})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("model %s, %d tokens\nbill: %+v\nchecks: %+v", got.Model, got.Usage.TotalTokens, got.Bill, got.Checks)
	b := got.Bill
	if !b.IsBill || !strings.Contains(strings.ToUpper(b.SupplierName), "NILE PAPER") || b.BillNumber != "INV-2041" ||
		b.BillDate != "2026-11-20" || b.DueDate != "2026-12-20" || b.Currency != "EGP" {
		t.Errorf("header = %+v", b)
	}
	if b.Total == nil || *b.Total != 1482 || b.Tax == nil || *b.Tax != 182 || b.Subtotal == nil || *b.Subtotal != 1300 {
		t.Errorf("totals = subtotal %v, tax %v, total %v", b.Subtotal, b.Tax, b.Total)
	}
	if len(b.Lines) != 2 || b.Lines[0].Quantity == nil || *b.Lines[0].Quantity != 10 || b.Lines[0].Amount == nil || *b.Lines[0].Amount != 1205 {
		t.Errorf("lines = %+v", b.Lines)
	}
	for _, check := range got.Checks {
		if !check.OK {
			t.Errorf("check %s failed on a bill that adds up: %s", check.Code, check.Message)
		}
	}
}
