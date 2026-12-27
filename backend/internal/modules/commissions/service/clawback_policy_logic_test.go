package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type stubClawbackRunner struct{ out map[string]any }

func (s *stubClawbackRunner) Execute(context.Context, string, map[string]any, string) (*runner.Result, error) {
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company"}}, nil
}
func (*stubClawbackRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubClawbackRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateCommissionClawbackPolicy(t *testing.T) {
	runner.Register(&stubClawbackRunner{out: map[string]any{
		"clawback_allowed": true,
		"clawback_pct":     50.0,
		"reason":           "partial_paid_clawback",
	}})
	t.Cleanup(func() { runner.Register(nil) })
	got := evaluateCommissionClawbackPolicy(context.Background(), 45, true, "change_of_mind", 200)
	if !got.usedLogic || !got.allowed || got.pct != 50 || got.reason != "partial_paid_clawback" {
		t.Fatalf("unexpected clawback result: %+v", got)
	}
}

type unreadableSales struct{ plugincaps.CRUDPort }

func (unreadableSales) Get(context.Context, string, string) (map[string]any, error) {
	return nil, errors.New("connection reset")
}

// A sale that cannot be read is not a sale made today, which the policy may
// take the whole commission back for.
func TestClawbackReturnContextStopsOnAnUnreadableSale(t *testing.T) {
	if _, _, err := clawbackReturnContext(context.Background(), unreadableSales{}, "s1", nil, "", time.Now()); err == nil {
		t.Fatal("a failed read was taken for a sale of today")
	}
	days, _, err := clawbackReturnContext(context.Background(), newFakeCRUD(), "gone", nil, "", time.Now())
	if err != nil || days != 0 {
		t.Fatalf("missing sale: days = %d, err = %v", days, err)
	}
}
