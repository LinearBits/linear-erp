package flowcontrol

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// --- Existing delay+repeat smoke-test ---

func TestDelay_zeroDuration(t *testing.T) {
	res, err := DelayNode{}.Execute(nodes.NodeContext{
		Ctx:    context.Background(),
		Inputs: map[string]any{"delayMs": float64(0)},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("err=%v res.Error=%s", err, res.Error)
	}
	if _, ok := res.Outputs["elapsedMs"]; !ok {
		t.Fatal("elapsedMs missing from output")
	}
}

func TestDelayCancelledAndRepeat(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := DelayNode{}.Execute(nodes.NodeContext{
		Ctx:    ctx,
		Inputs: map[string]any{"delayMs": float64(10)},
	})
	if err != nil {
		t.Fatalf("unexpected go error: %v", err)
	}
	if res.Error != "delay cancelled" {
		t.Fatalf("delay cancel error = %q", res.Error)
	}

	start := time.Now()
	res, err = DelayNode{}.Execute(nodes.NodeContext{
		Ctx:    context.Background(),
		Inputs: map[string]any{"delayMs": float64(-5)},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("negative delay error=%q err=%v", res.Error, err)
	}
	if time.Since(start) > 100*time.Millisecond {
		t.Fatal("negative delay should clamp to zero")
	}
}

// A delay longer than the engine accepts is refused with the limit in the
// message. It must never be shortened silently: a step that continues early
// sends its follow-up at the wrong time.
func TestDelay_LongerThanTheMaximumIsRefused(t *testing.T) {
	maxDelay := wftypes.DefaultRunPolicy().MaxDelay
	for _, ms := range []float64{float64(maxDelay.Milliseconds()) + 1, 1e30} {
		wait, err := DelayNode{}.PlannedWait(map[string]any{"delayMs": ms})
		var limit *wftypes.DelayLimitError
		if !errors.As(err, &limit) {
			t.Fatalf("PlannedWait(%v) = %v, %v; want a DelayLimitError", ms, wait, err)
		}
		if limit.Input != "delayMs" || limit.Max != maxDelay || limit.Requested <= maxDelay {
			t.Fatalf("limit = %+v", limit)
		}

		start := time.Now()
		res, err := DelayNode{}.Execute(nodes.NodeContext{Ctx: context.Background(), Inputs: map[string]any{"delayMs": ms}})
		if err != nil {
			t.Fatalf("unexpected go error: %v", err)
		}
		if !strings.Contains(res.Error, "longer than the maximum of "+maxDelay.String()) {
			t.Fatalf("delayMs=%v: error = %q, want it to name the limit", ms, res.Error)
		}
		if time.Since(start) > time.Second {
			t.Fatal("a refused delay must not wait")
		}
	}
}

func TestDelay_PlannedWait(t *testing.T) {
	inline := wftypes.DefaultRunPolicy().MaxInlineDelay
	maxDelay := wftypes.DefaultRunPolicy().MaxDelay
	for _, tc := range []struct {
		value any
		want  time.Duration
	}{
		{float64(1500), 1500 * time.Millisecond},
		{"250", 250 * time.Millisecond},
		{float64(-5), 0},
		{nil, 0},
		{float64(inline.Milliseconds()), inline},
		// A delay the run cannot hold parks it: it holds nothing.
		{float64(maxDelay.Milliseconds()), 0},
	} {
		got, err := DelayNode{}.PlannedWait(map[string]any{"delayMs": tc.value})
		if err != nil || got != tc.want {
			t.Fatalf("PlannedWait(%#v) = %v, %v; want %v", tc.value, got, err, tc.want)
		}
	}
}

func TestDelay_ReportsATimeoutAsATimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	res, err := DelayNode{}.Execute(nodes.NodeContext{Ctx: ctx, Inputs: map[string]any{"delayMs": float64(5000)}})
	if err != nil {
		t.Fatalf("unexpected go error: %v", err)
	}
	if res.Error != "delay timed out" {
		t.Fatalf("error = %q", res.Error)
	}
}
