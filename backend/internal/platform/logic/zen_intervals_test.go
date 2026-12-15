package logic

import (
	"errors"
	"testing"
	"time"
)

func TestCheckZenIntervals(t *testing.T) {
	allowed := []string{
		"[1..10]",
		"(100..2500000000]",
		"[0..1000000000), > 5",
		"$ in [1..1000000000]",
		"input.amount not in (0..99999999]",
		"count(input.items, #.qty in [1..100000000])",
		"filter(input.items, [1..100000000])",
		"sum(map([1..100000], #))",
		"map([-50..50], # * 2)",
		"`range ${[1..100000000]}`",
		"input.a.b > 1 and input.c..d",
		"'map([1..100000000], #)'",
		"round(1.5) + 2",
	}
	for _, expr := range allowed {
		if err := checkZenIntervals(expr); err != nil {
			t.Errorf("%q refused: %v", expr, err)
		}
	}
	refused := []string{
		"sum(map([1..30000000], #))",
		"count([1..1e9], # > 0)",
		"map(true ? [1..100000000] : [], #)",
		"map(([0..100000001)), #)",
		"map([1..input.n], #)",
		"map(input.items, sum(map([1..10], #)))",
		"`total ${sum(map([1..30000000], #))}`",
		"len(filter([1_000..999_999_999], # > 2))",
	}
	for _, expr := range refused {
		if err := checkZenIntervals(expr); !errors.Is(err, ErrJDMIntervalTooLarge) {
			t.Errorf("%q: err = %v, want ErrJDMIntervalTooLarge", expr, err)
		}
	}
}

func TestZen_RefusesAnIntervalItWouldExpandBeforeEvaluating(t *testing.T) {
	doc := jdmWithMiddle(`{"id":"mid","type":"expressionNode","name":"x","content":{"expressions":[{"id":"1","key":"r","value":"sum(map([1..300000000], #))"}]}}`)
	if err := NewZen().ValidateJDM([]byte(doc)); !errors.Is(err, ErrJDMIntervalTooLarge) {
		t.Fatalf("ValidateJDM err = %v, want ErrJDMIntervalTooLarge", err)
	}
	start := time.Now()
	if _, err := NewZen().Evaluate([]byte(doc), map[string]any{}); !errors.Is(err, ErrJDMIntervalTooLarge) {
		t.Fatalf("Evaluate err = %v, want ErrJDMIntervalTooLarge", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("refusal took %s", elapsed)
	}
}

func TestZen_DecisionTableWithIntervalsStillRuns(t *testing.T) {
	doc := `{"nodes":[{"id":"in","type":"inputNode","name":"in"},` +
		`{"id":"mid","type":"decisionTableNode","name":"t","content":{"hitPolicy":"first",` +
		`"inputs":[{"id":"c1","field":"amount","name":"Amount"}],` +
		`"outputs":[{"id":"o1","field":"tier","name":"Tier"}],` +
		`"rules":[{"_id":"r1","c1":"[0..1000000000)","o1":"\"standard\""},{"_id":"r2","c1":"","o1":"\"large\""}]}},` +
		`{"id":"out","type":"outputNode","name":"out"}],"edges":[` +
		`{"id":"e1","sourceId":"in","targetId":"mid","type":"edge"},` +
		`{"id":"e2","sourceId":"mid","targetId":"out","type":"edge"}]}`
	out, err := NewZen().Evaluate([]byte(doc), map[string]any{"amount": 250})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if out["tier"] != "standard" {
		t.Fatalf("tier = %v, want standard", out["tier"])
	}
}
