package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stubTipGuardRunner struct {
	out map[string]any
	// source is who wrote the rule: the company unless a test says otherwise.
	source string
	err    error
	asked  []map[string]any
}

func (s *stubTipGuardRunner) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	s.asked = append(s.asked, input)
	if s.err != nil {
		return nil, s.err
	}
	source := s.source
	if source == "" {
		source = "company"
	}
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": source}}, nil
}
func (*stubTipGuardRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubTipGuardRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }
func (s *stubTipGuardRunner) Own(context.Context, string) (bool, error) {
	return s.source == "" || s.source == "company" || s.source == "tenant", nil
}

func TestEvaluateTipGuardPolicy(t *testing.T) {
	runner.Register(&stubTipGuardRunner{out: map[string]any{
		"allowed":           false,
		"requires_approval": true,
		"max_tip_pct":       100.0,
		"reason":            "tip_exceeds_order_total",
	}})
	t.Cleanup(func() { runner.Register(nil) })
	got := EvaluateTipGuardPolicy(context.Background(), "checkout", 150, 100, 0)
	if !got.usedLogic || got.allowed || !got.requiresApproval || got.reason != "tip_exceeds_order_total" {
		t.Fatalf("unexpected tip guard result: %+v", got)
	}
}

func TestEvaluateTipGuardPolicy_BrokenOwnRuleFailsClosed(t *testing.T) {
	runner.Register(&stubTipGuardRunner{err: errors.New("broken formula")})
	t.Cleanup(func() { runner.Register(nil) })
	got := EvaluateTipGuardPolicy(context.Background(), "payout", 50, 100, 50)
	if apperr.HTTPStatus(got.err) != http.StatusServiceUnavailable {
		t.Fatalf("err = %v (status %d), want 503 ServiceUnavailable", got.err, apperr.HTTPStatus(got.err))
	}
	store := twoTips()
	req := validPayout()
	req.Method = "bank"
	if _, err := payoutServiceWithSales(store).PayoutTips(payer("u-9", "manager"), req); apperr.HTTPStatus(err) != http.StatusServiceUnavailable || len(store.marked) != 0 {
		t.Fatalf("payout = %v, marked = %d; want 503 with nothing paid", err, len(store.marked))
	}
}
