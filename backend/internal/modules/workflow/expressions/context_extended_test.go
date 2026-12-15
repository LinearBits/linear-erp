package expressions

import (
	"reflect"
	"testing"
	"time"
)

func TestBuildEvalContext_ItemAndEnv(t *testing.T) {
	ctx := BuildEvalContext(
		map[string]any{"item": map[string]any{"sku": "A1"}, "total": 10},
		map[string]map[string]any{"n1": {"qty": 3}},
		map[string]any{"region": "eu"},
	)
	if ctx.Item["sku"] != "A1" {
		t.Fatalf("item binding missing: %#v", ctx.Item)
	}
	if ctx.Env["region"] != "eu" {
		t.Fatalf("env binding missing")
	}
	nodeN1, ok := ctx.Node["n1"].(map[string]any)
	if !ok || nodeN1["outputs"] == nil {
		t.Fatalf("node map shape wrong: %#v", ctx.Node["n1"])
	}
	if ctx.Now.IsZero() {
		t.Fatal("expected Now to be set")
	}
}

func TestFlattenOutputsOrdered_LastWriterWins(t *testing.T) {
	outputs := map[string]map[string]any{
		"n1": {"status": "first"},
		"n2": {"status": "second"},
	}
	flat := FlattenOutputsOrdered(outputs, []string{"n1", "n2"})
	if flat["status"] != "second" {
		t.Fatalf("expected later node to win, got %#v", flat["status"])
	}
	if flat["n1.status"] != "first" || flat["n2.status"] != "second" {
		t.Fatalf("namespaced keys missing: %#v", flat)
	}
}

func TestFlattenOutputs_CollisionsAreStableAndQualifiedKeysWin(t *testing.T) {
	outputs := map[string]map[string]any{
		"a": {"status": "first", "value": "qualified"},
		"z": {"status": "second", "a.value": "bare"},
	}
	for range 50 {
		flat := FlattenOutputs(outputs)
		if flat["status"] != "first" || flat["a.value"] != "qualified" || flat["z.a.value"] != "bare" {
			t.Fatalf("unstable or shadowed output: %#v", flat)
		}
	}
	ordered := FlattenOutputsOrdered(outputs, []string{"a", "z"})
	if ordered["status"] != "second" || ordered["a.value"] != "qualified" || ordered["z.a.value"] != "bare" {
		t.Fatalf("ordered output shadowed a qualified key: %#v", ordered)
	}
}

func TestResolve_ResolvesStringValuesOfAnObject(t *testing.T) {
	ctx := EvalContext{
		JSON: map[string]any{"name": "Widget"},
		Now:  time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
	}
	resolved, _, err := Resolve(map[string]any{
		"title":  "Hello {{ json.name }}",
		"count":  3,
		"nested": map[string]any{"x": 1},
	}, ctx)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := resolved.(map[string]any)
	if out["title"] != "Hello Widget" {
		t.Fatalf("got %#v", out["title"])
	}
	if out["count"] != 3 {
		t.Fatalf("non-string preserved")
	}
}

func TestMergeItemContext_FlattensItemIntoJSON(t *testing.T) {
	base := EvalContext{JSON: map[string]any{"batch": "b1"}}
	merged := MergeItemContext(base, map[string]any{"sku": "Z9"}, 2)
	if merged.ItemIndex != 2 || merged.JSON["sku"] != "Z9" {
		t.Fatalf("merged context wrong: index=%d json=%#v", merged.ItemIndex, merged.JSON)
	}
	item, ok := merged.JSON["item"].(map[string]any)
	if !ok || !reflect.DeepEqual(item, map[string]any{"sku": "Z9"}) {
		t.Fatalf("item sub-map wrong: %#v", merged.JSON["item"])
	}
}

func TestEvaluator_EmptyExpression(t *testing.T) {
	eval, err := NewEvaluator()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := eval.EvalLenient("   ", EvalContext{}); err == nil {
		t.Fatal("expected error for empty expression")
	}
}

func TestEvaluator_ItemIndexBinding(t *testing.T) {
	eval, err := NewEvaluator()
	if err != nil {
		t.Fatal(err)
	}
	ctx := EvalContext{JSON: map[string]any{}, ItemIndex: 7}
	got, _, err := eval.EvalLenient("itemIndex", ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != int64(7) {
		t.Fatalf("got %v want 7", got)
	}
}
