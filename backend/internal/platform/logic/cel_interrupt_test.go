package logic

import (
	"context"
	"strings"
	"testing"
)

// An evaluation is given a deadline, but a CEL program only looks at its
// context when it is built to. A cancelled request (or the 5 s limit) did not
// stop an expression looping over a list: it ran to its end.
func TestEvalRecordStopsWhenItsContextIsDone(t *testing.T) {
	items := make([]any, 5000)
	for i := range items {
		items[i] = float64(i)
	}
	record := map[string]any{"items": items}
	const expression = "items.all(x, x >= 0)"

	if out, err := EvalRecord(context.Background(), expression, record); err != nil || out != true {
		t.Fatalf("live context: out=%v err=%v, want true", out, err)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	out, err := EvalRecord(cancelled, expression, record)
	if err == nil || !strings.Contains(err.Error(), "interrupt") {
		t.Fatalf("cancelled context: out=%v err=%v, want the evaluation interrupted", out, err)
	}
}
