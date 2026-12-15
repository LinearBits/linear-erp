package logic

import (
	"errors"
	"testing"
	"time"
)

// slowDecision compares every input item with every other one: quadratic in
// the caller's input, with no interval for checkZenIntervals to refuse.
func slowDecision(t *testing.T, items int) ([]byte, map[string]any) {
	t.Helper()
	doc := jdmWithMiddle(`{"id":"mid","type":"expressionNode","name":"x","content":{"expressions":[` +
		`{"id":"1","key":"pairs","value":"sum(map(items, count(items, # > 0)))"}]}}`)
	list := make([]any, items)
	for i := range list {
		list[i] = i + 1
	}
	return []byte(doc), map[string]any{"items": list}
}

func TestZen_EvaluationStopsWaitingAtTheDeadline(t *testing.T) {
	doc, input := slowDecision(t, 6000)
	start := time.Now()
	if _, err := NewZen().Evaluate(doc, input); err != nil {
		t.Fatalf("baseline Evaluate: %v", err)
	}
	baseline := time.Since(start)
	if baseline < 200*time.Millisecond {
		t.Skipf("decision too fast on this machine (%v) to test the deadline", baseline)
	}

	prev := zenEvaluateTimeout
	zenEvaluateTimeout = baseline / 10
	t.Cleanup(func() { zenEvaluateTimeout = prev })

	start = time.Now()
	_, err := NewZen().Evaluate(doc, input)
	waited := time.Since(start)
	if !errors.Is(err, ErrDecisionTimeout) {
		t.Fatalf("Evaluate err = %v, want ErrDecisionTimeout", err)
	}
	if waited > baseline/2 {
		t.Fatalf("caller waited %v for a decision bounded at %v", waited, zenEvaluateTimeout)
	}
	waitForFreeSlots(t, 5*baseline)
}

func TestZen_RunawayDecisionsCannotTakeEverySlotForever(t *testing.T) {
	prev := zenEvaluateTimeout
	zenEvaluateTimeout = 50 * time.Millisecond
	t.Cleanup(func() { zenEvaluateTimeout = prev })

	for range cap(zenSlots) {
		zenSlots <- struct{}{}
	}
	ran := false
	_, err := withZenDeadline(func() (map[string]any, error) { ran = true; return nil, nil })
	if !errors.Is(err, ErrDecisionTimeout) || ran {
		t.Fatalf("with every slot held by runaways: err=%v ran=%v, want ErrDecisionTimeout without running", err, ran)
	}
	for range cap(zenSlots) {
		<-zenSlots
	}

	out, err := withZenDeadline(func() (map[string]any, error) { return map[string]any{"ok": true}, nil })
	if err != nil || out["ok"] != true {
		t.Fatalf("once the runaways finished: out=%v err=%v", out, err)
	}
	waitForFreeSlots(t, time.Second)
}

func waitForFreeSlots(t *testing.T, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for len(zenSlots) > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("%d evaluation slot(s) never given back", len(zenSlots))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestZen_EnginePanicIsAnErrorNotATimeout(t *testing.T) {
	_, err := withZenDeadline(func() (map[string]any, error) { panic("engine crashed") })
	if err == nil || errors.Is(err, ErrDecisionTimeout) {
		t.Fatalf("err = %v, want the engine failure", err)
	}
	waitForFreeSlots(t, time.Second)
}
