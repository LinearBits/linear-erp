package logic

import "testing"

func TestNewDecisionEngineSatisfiesInterface(t *testing.T) {
	t.Parallel()
	eng := NewDecisionEngine()
	if eng == nil {
		t.Fatal("expected non-nil DecisionEngine")
	}
	if _, ok := eng.(*Zen); !ok {
		t.Fatalf("expected default DecisionEngine to be *Zen, got %T", eng)
	}
}
