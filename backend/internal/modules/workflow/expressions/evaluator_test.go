package expressions

import (
	"testing"
	"time"
)

func TestNormalizeExpression(t *testing.T) {
	got := NormalizeExpression(`$json.amount + $node['n1'].outputs.qty`)
	want := `json.amount + node['n1'].outputs.qty`
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestEvaluatorPreservesDollarNamesInsideStrings(t *testing.T) {
	eval, err := NewEvaluator()
	if err != nil {
		t.Fatal(err)
	}
	ctx := EvalContext{Node: map[string]any{
		"n1":    map[string]any{"outputs": map[string]any{"label": "ready"}},
		"$json": map[string]any{"outputs": map[string]any{"label": "literal key"}},
	}}
	if got, _, err := eval.EvalLenient(`node['n1'].outputs.label`, ctx); err != nil || got != "ready" {
		t.Fatalf("single-quoted node key = %v, %v", got, err)
	}
	for _, expr := range []string{
		`"$json " + node['n1'].outputs.label`,
		`"$json " + $node['n1'].outputs.label`,
		`'$json ' + $node["n1"].outputs.label`,
	} {
		got, _, err := eval.EvalLenient(expr, ctx)
		if err != nil || got != "$json ready" {
			t.Fatalf("expression %q = %v, %v; want literal dollar name", expr, got, err)
		}
	}
	if got, _, err := eval.EvalLenient(`$node['$json'].outputs.label`, ctx); err != nil || got != "literal key" {
		t.Fatalf("node key containing dollar name = %v, %v", got, err)
	}
}

func TestEvaluatorJSONAndNode(t *testing.T) {
	eval, err := NewEvaluator()
	if err != nil {
		t.Fatal(err)
	}
	ctx := EvalContext{
		JSON: map[string]any{"price": 10},
		Node: map[string]any{
			"n1": map[string]any{"outputs": map[string]any{"qty": 3}},
		},
		Now: time.Date(2026, 6, 17, 12, 0, 0, 0, time.UTC),
	}
	result, _, err := eval.EvalLenient(`json.price * node["n1"].outputs.qty`, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if result != int64(30) {
		t.Fatalf("got %v want 30", result)
	}
}

func TestPreviewNowAndEnv(t *testing.T) {
	ctx := EvalContext{
		JSON: map[string]any{},
		Env:  map[string]any{"region": "us-east"},
		Now:  time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}
	result, _, err := Preview(`{{ env.region }}`, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if result != "us-east" {
		t.Fatalf("got %v", result)
	}
	nowResult, _, err := Preview(`{{ now }}`, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if nowResult != "2026-01-02T03:04:05Z" {
		t.Fatalf("got %v", nowResult)
	}
}

func TestPreviewMultipleTemplatesAtStringBoundaries(t *testing.T) {
	ctx := BuildEvalContext(map[string]any{"first": "one", "second": "two"}, nil, nil)
	got, _, err := Preview(`{{ json.first }} then {{ json.second }}`, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != "one then two" {
		t.Fatalf("got %v, want one then two", got)
	}
}

func TestPreviewSyntaxError(t *testing.T) {
	ctx := EvalContext{JSON: map[string]any{}}
	_, _, err := Preview(`{{ 1 + }}`, ctx)
	if err == nil {
		t.Fatal("expected syntax error")
	}
}
