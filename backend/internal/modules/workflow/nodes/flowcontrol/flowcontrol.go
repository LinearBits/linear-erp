// Package flowcontrol provides simple control-flow nodes used by the workflow studio.
package flowcontrol

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// --- workflow-delay ---

// delayInput is the input that carries the pause, in milliseconds.
const delayInput = "delayMs"

type DelayNode struct{}

var delayType = nodes.NodeType{
	ID: "workflow-delay", Name: "Delay", Type: "workflow-delay", Category: nodes.CategoryFlow,
	Description: "Pause the run for a set time. A pause of more than " + inlineDelayText() +
		" parks the run, which continues when the time is up.", Icon: "clock",
	Tags: []string{"Flow", "Delay"},
	Inputs: []nodes.Parameter{
		{
			Name: delayInput, Type: "number", Required: true,
			Description: fmt.Sprintf("Delay duration in milliseconds, at most %d (%d days)",
				wftypes.DefaultRunPolicy().MaxDelay.Milliseconds(), int(wftypes.DefaultRunPolicy().MaxDelay.Hours()/24)),
		},
	},
	Outputs: []nodes.Parameter{
		{Name: "elapsedMs", Type: "number", Description: "Actual elapsed milliseconds"},
	},
}

func inlineDelayText() string {
	return fmt.Sprintf("%d minutes", int(wftypes.DefaultRunPolicy().MaxInlineDelay.Minutes()))
}

// PlannedWait returns how long the node will hold the run for the given
// inputs: the whole delay when the run holds it, nothing when the delay parks
// the run. A delay longer than the run policy allows is a
// *wftypes.DelayLimitError instead of being shortened. Save validation uses
// it to reject such a delay, and the executor uses it to give the node a time
// budget that covers the pause.
func (n DelayNode) PlannedWait(inputs map[string]any) (time.Duration, error) {
	delay, err := n.delay(inputs)
	if err != nil || !wftypes.DefaultRunPolicy().HoldsDelay(delay) {
		return 0, err
	}
	return delay, nil
}

// delay is the pause the inputs ask for.
func (DelayNode) delay(inputs map[string]any) (time.Duration, error) {
	ms := nodes.CoerceFloat64(inputs[delayInput])
	if math.IsNaN(ms) || ms < 0 {
		ms = 0
	}
	delay := time.Duration(math.MaxInt64)
	if ms < float64(math.MaxInt64/int64(time.Millisecond)) {
		delay = time.Duration(ms * float64(time.Millisecond))
	}
	return delay, wftypes.DefaultRunPolicy().CheckDelay(delayInput, delay)
}

func (n DelayNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	delay, err := n.delay(nc.Inputs)
	if err != nil {
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	start := time.Now()
	if !wftypes.DefaultRunPolicy().HoldsDelay(delay) {
		// The run parks; it continues with elapsedMs when the time is up.
		return nodes.NodeResult{Outputs: nodes.ParkUntil(start.Add(delay))}, nil
	}
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-nc.Ctx.Done():
			if errors.Is(nc.Ctx.Err(), context.DeadlineExceeded) {
				return nodes.NodeResult{Error: "delay timed out"}, nil
			}
			return nodes.NodeResult{Error: "delay cancelled"}, nil
		case <-timer.C:
		}
	}
	return nodes.NodeResult{Outputs: map[string]any{"elapsedMs": time.Since(start).Milliseconds()}}, nil
}

func init() {
	nodes.Register[DelayNode](delayType)
}
