package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubLoyaltyRunner struct {
	result *runner.Result
	input  map[string]any
}

func (s *stubLoyaltyRunner) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	s.input = input
	return s.result, nil
}
func (*stubLoyaltyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubLoyaltyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

// ownLoyaltyRunner answers as a rule the company wrote.
type ownLoyaltyRunner struct{ stubLoyaltyRunner }

func (*ownLoyaltyRunner) Own(context.Context, string) (bool, error) { return true, nil }

func TestValidateLoyaltyRedemptionPolicy(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	t.Run("rejects with policy reason", func(t *testing.T) {
		exec := &stubLoyaltyRunner{result: &runner.Result{Output: map[string]any{"valid": false, "reason": "minimum 500 points"}}}
		runner.Register(exec)
		t.Cleanup(func() { runner.Register(nil) })

		err := validateLoyaltyRedemptionPolicy(ctx, "cust-1", 100, 2.5, 1000, "Gold")
		if err == nil || !apperr.IsClientStatus(err) || !strings.Contains(err.Error(), "minimum 500 points") {
			t.Fatalf("got err=%v, want validation error with policy reason", err)
		}
		if exec.input["customer_tier"] != "gold" {
			t.Fatalf("customer_tier = %v, want gold", exec.input["customer_tier"])
		}
		// The rule's input schema requires it: without it every redemption is refused.
		if exec.input["customer_id"] != "cust-1" {
			t.Fatalf("customer_id = %v, want cust-1", exec.input["customer_id"])
		}
		if exec.input["points_to_redeem"] != 100.0 || exec.input["redemption_value"] != 2.5 || exec.input["points_balance"] != 1000.0 {
			t.Fatalf("the rule read %v", exec.input)
		}
	})

	t.Run("fails closed on engine error", func(t *testing.T) {
		runner.Register(&stubLoyaltyRunner{result: &runner.Result{Error: "zen error"}})
		t.Cleanup(func() { runner.Register(nil) })

		if err := validateLoyaltyRedemptionPolicy(ctx, "cust-1", 100, 2.5, 1000, "Gold"); err == nil || !apperr.IsClientStatus(err) {
			t.Fatalf("got err=%v, want fail-closed validation error", err)
		}
	})

	t.Run("leads to the company's own rule", func(t *testing.T) {
		t.Cleanup(func() { runner.Register(nil) })
		for message, answer := range map[string]*runner.Result{
			"minimum 500 points":                  {Output: map[string]any{"valid": false, "reason": "minimum 500 points"}},
			"the rule about spending points gave": {Error: "no rule decided"},
		} {
			runner.Register(&ownLoyaltyRunner{stubLoyaltyRunner{result: answer}})
			err := validateLoyaltyRedemptionPolicy(ctx, "cust-1", 100, 2.5, 1000, "Gold")
			var refusal *apperr.AppError
			if !errors.As(err, &refusal) || !strings.HasPrefix(refusal.Message, message) {
				t.Fatalf("got err=%v, want %q", err, message)
			}
			if details, _ := refusal.Details.(map[string]any); details["rule"] != loyaltyValidateRedemptionLogicKey {
				t.Errorf("%q leads to %v", message, refusal.Details)
			}
		}
	})

	t.Run("allows when rule returns valid true", func(t *testing.T) {
		runner.Register(&stubLoyaltyRunner{result: &runner.Result{Output: map[string]any{"valid": true}}})
		t.Cleanup(func() { runner.Register(nil) })

		if err := validateLoyaltyRedemptionPolicy(ctx, "cust-1", 100, 2.5, 1000, "Gold"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
