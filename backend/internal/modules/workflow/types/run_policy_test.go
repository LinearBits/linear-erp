package types

import (
	"errors"
	"testing"
	"time"
)

// The limits must agree with each other: the longest delay a run holds fits
// inside the node budget it is given, and that budget fits inside a run. A
// longer delay parks the run.
func TestDefaultRunPolicyIsConsistent(t *testing.T) {
	p := DefaultRunPolicy()
	if p.MaxNodeTimeout > p.RunTimeout {
		t.Fatalf("a node may ask for %v but a run only lasts %v", p.MaxNodeTimeout, p.RunTimeout)
	}
	if !p.HoldsDelay(p.MaxInlineDelay) || p.HoldsDelay(p.MaxInlineDelay+1) || p.MaxDelay <= p.MaxInlineDelay {
		t.Fatalf("policy = %+v", p)
	}
	if budget := p.NodeBudget(0, p.MaxInlineDelay); budget != p.MaxInlineDelay+p.DelayMargin || budget >= p.RunTimeout {
		t.Fatalf("budget of the longest delay = %v, run timeout = %v", budget, p.RunTimeout)
	}
	if !p.AllowsNodeTimeout(p.NodeTimeout) || p.MinNodeTimeout <= 0 {
		t.Fatalf("policy = %+v", p)
	}
}

func TestRunPolicyNodeBudget(t *testing.T) {
	p := DefaultRunPolicy()
	for _, tc := range []struct {
		name              string
		override, planned time.Duration
		want              time.Duration
	}{
		{"default", 0, 0, p.NodeTimeout},
		{"the node's own timeout", 30 * time.Second, 0, 30 * time.Second},
		{"too small an override falls back", time.Millisecond, 0, p.NodeTimeout},
		{"too large an override falls back", p.MaxNodeTimeout + time.Second, 0, p.NodeTimeout},
		{"a short wait fits the default", 0, time.Second, p.NodeTimeout},
		{"a long wait extends the budget", 0, 4 * time.Minute, 4*time.Minute + p.DelayMargin},
		{"a wait outlasts a shorter override", time.Second, time.Minute, time.Minute + p.DelayMargin},
	} {
		if got := p.NodeBudget(tc.override, tc.planned); got != tc.want {
			t.Fatalf("%s: NodeBudget(%v, %v) = %v, want %v", tc.name, tc.override, tc.planned, got, tc.want)
		}
	}
}

func TestRunPolicyCheckDelay(t *testing.T) {
	p := DefaultRunPolicy()
	if err := p.CheckDelay("delayMs", p.MaxDelay); err != nil {
		t.Fatalf("a delay at the cap is allowed: %v", err)
	}
	err := p.CheckDelay("delayMs", p.MaxDelay+time.Millisecond)
	var limit *DelayLimitError
	if !errors.As(err, &limit) || limit.Input != "delayMs" || limit.Max != p.MaxDelay {
		t.Fatalf("err = %v", err)
	}
}
