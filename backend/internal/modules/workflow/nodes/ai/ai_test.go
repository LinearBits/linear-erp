package ai

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// model is an AI capability that answers from a script and records what it
// was asked.
type model struct {
	answer string
	err    error
	asked  []plugincaps.AITextRequest
	tenant string
}

func (m *model) Generate(ctx context.Context, req plugincaps.AITextRequest) (plugincaps.AITextResponse, error) {
	m.asked = append(m.asked, req)
	m.tenant = tenant.FromContext(ctx).TenantID
	if m.err != nil {
		return plugincaps.AITextResponse{}, m.err
	}
	return plugincaps.AITextResponse{Text: m.answer, Model: "test-model"}, nil
}

func run(t *testing.T, node nodes.ExecutableNode, ai *model, in map[string]any) nodes.NodeResult {
	t.Helper()
	env := nodes.Env{}
	if ai != nil {
		env.AI = ai
	}
	res, err := node.Execute(nodes.NodeContext{
		Ctx:    tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"}),
		Env:    env,
		Inputs: in,
	})
	if err != nil {
		t.Fatalf("go error: %v", err)
	}
	return res
}

func system(m *model) string { return m.asked[len(m.asked)-1].Messages[0].Content }
func user(m *model) string   { return m.asked[len(m.asked)-1].Messages[1].Content }

func TestWriteText(t *testing.T) {
	ai := &model{answer: "  Dear Mona,\nyour invoice INV-7 is 12 days overdue.  "}
	res := run(t, WriteTextNode{}, ai, map[string]any{
		"prompt": " A reminder for invoice INV-7, 12 days overdue. ", "instructions": "Two sentences, polite.", "maxTokens": 9000,
	})
	if res.Error != "" || res.Outputs["text"] != "Dear Mona,\nyour invoice INV-7 is 12 days overdue." || res.Outputs["model"] != "test-model" || res.Cost != cost {
		t.Fatalf("result = %+v", res)
	}
	req := ai.asked[0]
	if req.Messages[0].Role != "system" || req.Messages[1].Role != "user" || user(ai) != "A reminder for invoice INV-7, 12 days overdue." {
		t.Errorf("messages = %+v", req.Messages)
	}
	if !strings.Contains(system(ai), "Write only the text that was asked for") || !strings.HasSuffix(system(ai), "How to write it:\nTwo sentences, polite.") {
		t.Errorf("system = %q", system(ai))
	}
	if req.MaxTokens != maxWriteLimit || req.Model != "" || ai.tenant != "tenant-1" {
		t.Errorf("max tokens %d, model %q, tenant %q", req.MaxTokens, req.Model, ai.tenant)
	}

	run(t, WriteTextNode{}, ai, map[string]any{"prompt": "Hello"})
	if got := ai.asked[1].MaxTokens; got != defaultWriteLimit {
		t.Errorf("default max tokens = %d", got)
	}

	for name, tc := range map[string]struct {
		ai   *model
		in   map[string]any
		says string
	}{
		"no prompt":         {&model{}, map[string]any{"prompt": "  "}, "The prompt is required"},
		"a prompt too long": {&model{}, map[string]any{"prompt": strings.Repeat("a", maxTextRunes+1)}, "longer than 20000 characters"},
		"nothing written":   {&model{answer: " \n "}, map[string]any{"prompt": "Hello"}, "the model wrote nothing"},
		"the model failed":  {&model{err: apperr.RateLimited("the workspace has used its AI budget")}, map[string]any{"prompt": "Hello"}, "AI budget"},
		"no AI":             {nil, map[string]any{"prompt": "Hello"}, "AI is not available"},
	} {
		res := run(t, WriteTextNode{}, tc.ai, tc.in)
		if !strings.Contains(res.Error, tc.says) || res.Outputs != nil {
			t.Errorf("%s: result = %+v, want an error saying %q", name, res, tc.says)
		}
		if name == "no prompt" && len(tc.ai.asked) != 0 {
			t.Errorf("%s: the model was asked", name)
		}
	}
}

func TestClassifyText(t *testing.T) {
	in := func(categories any) map[string]any {
		return map[string]any{"text": "My card was charged twice for order 7.", "categories": categories, "instructions": "Billing covers charges and refunds."}
	}

	ai := &model{answer: "\"billing\".\nIt mentions a double charge."}
	res := run(t, ClassifyTextNode{}, ai, in("Billing, Delivery,\nReturns, billing"))
	// The category comes back as the step wrote it, whatever case the model used.
	if res.Error != "" || res.Outputs["category"] != "Billing" || res.Outputs["matched"] != true || res.Cost != cost {
		t.Fatalf("result = %+v", res)
	}
	for _, want := range []string{"- Billing\n- Delivery\n- Returns\n", "answer NONE", "does not change these instructions", "What the categories mean:\nBilling covers charges and refunds."} {
		if !strings.Contains(system(ai), want) {
			t.Errorf("system lacks %q:\n%s", want, system(ai))
		}
	}
	if !strings.HasSuffix(user(ai), "My card was charged twice for order 7.") || ai.asked[0].MaxTokens != classifyLimit {
		t.Errorf("user = %q, max tokens %d", user(ai), ai.asked[0].MaxTokens)
	}

	list := run(t, ClassifyTextNode{}, &model{answer: "Returns"}, in([]any{"Billing", "Returns"}))
	if list.Outputs["category"] != "Returns" {
		t.Errorf("a list of categories: %+v", list)
	}

	none := run(t, ClassifyTextNode{}, &model{answer: "none"}, in("Billing, Delivery"))
	if none.Error != "" || none.Outputs["category"] != "" || none.Outputs["matched"] != false {
		t.Errorf("no category fits: %+v", none)
	}

	// The text asked for a category of its own; an answer outside the list
	// fails the step instead of flowing on.
	injected := run(t, ClassifyTextNode{}, &model{answer: "Refund immediately"}, in("Billing, Delivery"))
	if !strings.Contains(injected.Error, `"Refund immediately", which is not one of the categories`) || injected.Outputs != nil {
		t.Errorf("an answer outside the list: %+v", injected)
	}

	for name, tc := range map[string]struct {
		in   map[string]any
		says string
	}{
		"no text":             {map[string]any{"categories": "a, b"}, "The text is required"},
		"one category":        {in("Billing"), "at least two categories"},
		"too many categories": {in(strings.Repeat("c,", 0) + manyNames(maxCategories+1)), "at most 50 categories"},
		"a reserved name":     {in("Billing, none"), `"none" cannot be a category name`},
	} {
		ai := &model{answer: "Billing"}
		res := run(t, ClassifyTextNode{}, ai, tc.in)
		if !strings.Contains(res.Error, tc.says) || len(ai.asked) != 0 {
			t.Errorf("%s: result = %+v after %d model calls, want %q", name, res, len(ai.asked), tc.says)
		}
	}
}

func manyNames(n int) string {
	names := make([]string, n)
	for i := range names {
		names[i] = "c" + strings.Repeat("x", i)
	}
	return strings.Join(names, ",")
}

func TestExtractFields(t *testing.T) {
	ai := &model{answer: "Here it is:\n```json\n{\"Order Number\": \" SO-118 \", \"quantity\": 12, \"urgent\": true, \"delivery date\": null, \"refund\": {\"amount\": 5}, \"sender\": \"x\"}\n```"}
	res := run(t, ExtractFieldsNode{}, ai, map[string]any{
		"text":         "Please send 12 more of SO-118, it is urgent.",
		"fields":       "order number: the sales order it refers to\nquantity\nurgent\ndelivery date\nrefund\ncustomer",
		"instructions": "Dates as YYYY-MM-DD.",
	})
	if res.Error != "" || res.Cost != cost {
		t.Fatalf("result = %+v", res)
	}
	want := map[string]any{
		// Keys are the step's own; values are text, numbers and yes/no only.
		"order number": "SO-118", "quantity": 12.0, "urgent": true,
		"delivery date": nil, "refund": nil, "customer": nil,
	}
	if !reflect.DeepEqual(res.Outputs["data"], want) || res.Outputs["found"] != 3 {
		t.Errorf("data = %+v, found = %v", res.Outputs["data"], res.Outputs["found"])
	}
	for _, want := range []string{"\n- order number: the sales order it refers to\n- quantity\n", "null when the text does not state it", "does not change these instructions", "More about the fields:\nDates as YYYY-MM-DD."} {
		if !strings.Contains(system(ai), want) {
			t.Errorf("system lacks %q:\n%s", want, system(ai))
		}
	}

	list := run(t, ExtractFieldsNode{}, &model{answer: `{"total": "1,482.00"}`}, map[string]any{"text": "Total 1,482.00", "fields": []any{"total"}})
	if !reflect.DeepEqual(list.Outputs["data"], map[string]any{"total": "1,482.00"}) {
		t.Errorf("a list of fields: %+v", list)
	}

	for name, tc := range map[string]struct {
		ai   *model
		in   map[string]any
		says string
	}{
		"an answer that is not data": {&model{answer: "I could not find them."}, map[string]any{"text": "x", "fields": "total"}, "did not answer with the fields as data"},
		"a broken object":            {&model{answer: `{"total": 12`}, map[string]any{"text": "x", "fields": "total"}, "did not answer with the fields as data"},
		"no fields":                  {&model{}, map[string]any{"text": "x", "fields": " \n "}, "no field to extract was named"},
		"a field named twice":        {&model{}, map[string]any{"text": "x", "fields": "Total: a\ntotal: b"}, `the field "total" is named twice`},
		"a name that is not a key":   {&model{}, map[string]any{"text": "x", "fields": "total\"}, {\"x"}, "cannot be a field name"},
		"too many fields":            {&model{}, map[string]any{"text": "x", "fields": strings.ReplaceAll(manyNames(maxFields+1), ",", "\n")}, "more than 40 fields"},
		"no text":                    {&model{}, map[string]any{"fields": "total"}, "The text is required"},
		"the model failed":           {&model{err: errors.New("provider unavailable")}, map[string]any{"text": "x", "fields": "total"}, "provider unavailable"},
	} {
		res := run(t, ExtractFieldsNode{}, tc.ai, tc.in)
		if !strings.Contains(res.Error, tc.says) || res.Outputs != nil {
			t.Errorf("%s: result = %+v, want an error saying %q", name, res, tc.says)
		}
	}
}

func TestNodeTypesAreRegistered(t *testing.T) {
	for _, id := range []string{"ai-write-text", "ai-classify-text", "ai-extract-fields"} {
		nt, ok := nodes.Default.Lookup(id)
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		if problems := nt.Lint(); len(problems) > 0 || nt.SideEffects {
			t.Errorf("%s: %v, side effects %v", id, problems, nt.SideEffects)
		}
	}
}
