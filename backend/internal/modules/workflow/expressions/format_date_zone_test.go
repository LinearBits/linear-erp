package expressions

import "testing"

func TestFormatDateInAZone(t *testing.T) {
	eval, err := NewEvaluator()
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := eval.EvalLenient(`formatDate("2026-10-11T22:30:00Z", "2006-01-02 15:04", "Africa/Cairo")`, EvalContext{})
	if err != nil || got != "2026-10-12 01:30" {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, _, err := eval.EvalLenient(`formatDate(now, "2006", "Mars/Olympus")`, EvalContext{}); err == nil {
		t.Fatal("an unknown zone was accepted")
	}
}
