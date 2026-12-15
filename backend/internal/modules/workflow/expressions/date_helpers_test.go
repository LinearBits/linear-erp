package expressions

import (
	"testing"
	"time"
)

func TestPreviewWorkflowContext(t *testing.T) {
	ctx := EvalContext{
		JSON: map[string]any{"amount": 1500},
		Workflow: map[string]any{
			"id":     "wf-1",
			"name":   "Credit approval",
			"active": true,
		},
		Now: time.Date(2026, 6, 26, 12, 0, 0, 0, time.UTC),
	}
	result, _, err := Preview(`{{ workflow.name }}`, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if result != "Credit approval" {
		t.Fatalf("got %v", result)
	}
	normalized := NormalizeExpression(`$workflow.id == "wf-1" && json.amount > 1000`)
	if normalized != `workflow.id == "wf-1" && json.amount > 1000` {
		t.Fatalf("normalize workflow: %q", normalized)
	}
	got, _, err := Preview(normalized, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != true {
		t.Fatalf("expected true got %#v", got)
	}
}

func TestDateHelpers(t *testing.T) {
	ctx := EvalContext{
		JSON: map[string]any{},
		Now:  time.Date(2026, 6, 26, 12, 0, 0, 0, time.UTC),
	}
	added, _, err := Preview(`dateAdd(now, 2, "days")`, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if added != "2026-06-28T12:00:00Z" {
		t.Fatalf("dateAdd got %v", added)
	}
	formatted, _, err := Preview(`formatDate(now, "2006-01-02")`, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if formatted != "2026-06-26" {
		t.Fatalf("formatDate got %v", formatted)
	}
	diff, _, err := Preview(`dateDiff(dateAdd(now, 1, "hours"), now, "hours")`, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if diff != int64(1) {
		t.Fatalf("dateDiff got %v", diff)
	}
}

func TestToDateTimeHelper(t *testing.T) {
	ctx := EvalContext{JSON: map[string]any{"createdAt": "2026-06-26T12:00:00Z", "epoch": 1719403200}}
	got, _, err := Preview(`toDateTime(json.createdAt)`, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got == "" {
		t.Fatalf("toDateTime string=%v", got)
	}
	got, _, err = Preview(`toDateTime(json.epoch)`, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("toDateTime epoch")
	}
	if _, _, err := Preview(`toDateTime(true)`, ctx); err == nil {
		t.Fatal("expected unsupported type")
	}
}

func TestFunctionCatalog(t *testing.T) {
	fns := FunctionCatalog()
	if len(fns) < 4 {
		t.Fatalf("expected date helpers, got %d", len(fns))
	}
	vars := ContextVariables()
	foundWorkflow := false
	for _, v := range vars {
		if v.Name == "workflow" {
			foundWorkflow = true
		}
	}
	if !foundWorkflow {
		t.Fatal("workflow variable missing from catalog")
	}
}

func TestDateAddRejectsDurationOverflow(t *testing.T) {
	ctx := EvalContext{JSON: map[string]any{}, Now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	got, _, err := Preview(`dateAdd(now, 2562048, "hours")`, ctx)
	if err == nil {
		t.Fatalf("expected an overflow error, got %v", got)
	}
}

func TestDateDiffBeyondDurationRange(t *testing.T) {
	ctx := EvalContext{JSON: map[string]any{}}
	got, _, err := Preview(`dateDiff("2400-01-01T00:00:00Z", "2000-01-01T00:00:00Z", "days")`, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != int64(146097) {
		t.Fatalf("dateDiff got %v, want 146097", got)
	}
	got, _, err = Preview(`dateDiff("2000-01-01T00:00:00Z", "2000-01-01T00:00:01.5Z", "seconds")`, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != int64(-1) {
		t.Fatalf("dateDiff got %v, want -1", got)
	}
}
