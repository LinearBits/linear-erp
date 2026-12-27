package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	posSessionOpenLogicKey  = "pos.session.open"
	posSessionCloseLogicKey = "pos.session.close"
)

type posSessionOpenPolicy struct {
	Allowed         bool
	RequireManager  bool
	RejectionReason string
	UsedLogic       bool
	// Own is set when a rule the company or its workspace published answered.
	Own bool
}

type posSessionClosePolicy struct {
	VarianceAction  string
	RequireRecount  bool
	RejectionReason string
	UsedLogic       bool
	// Own is set when a rule the company or its workspace published answered.
	Own bool
}

// posSessionCloseAttempt is how a till is being closed, beside its figures.
type posSessionCloseAttempt struct {
	recountConfirmed bool
	forced           bool
	// drawerUncounted: a forced close may leave the drawer uncounted. The rule
	// then sees no difference, because none is known.
	drawerUncounted bool
}

func evaluatePOSSessionOpenPolicy(
	ctx context.Context,
	registerID, cashierID, cashierRole string,
	openingFloat float64,
	rules posSettings,
) posSessionOpenPolicy {
	if cashierRole == "" {
		cashierRole = tenant.EffectiveRole(ctx, "cashier")
	}

	r := logicinvoke.Resolve(ctx, posSessionOpenLogicKey, map[string]any{
		"register_id":   registerID,
		"cashier_id":    cashierID,
		"opening_float": openingFloat,
		"cashier_role":  tenant.PolicyRole(cashierRole),
		// Settings → POS: a cashier opening with more than this needs a supervisor (0: never).
		"opening_float_approval_above": rules.OpeningFloatApprovalAbove,
	}, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic {
		return posSessionOpenPolicy{Allowed: true}
	}
	if r.Error != "" || len(r.Output) == 0 {
		return posSessionOpenPolicy{
			Allowed:         false,
			RejectionReason: "session open policy unavailable",
			UsedLogic:       true,
		}
	}

	out := posSessionOpenPolicy{Allowed: true, UsedLogic: true, Own: r.Source.Own()}
	if v, ok := r.Output["allowed"].(bool); ok {
		out.Allowed = v
	}
	if v, ok := r.Output["require_manager"].(bool); ok {
		out.RequireManager = v
	}
	if reason := trimLogicString(r.Output["rejection_reason"]); reason != "" {
		out.RejectionReason = reason
	}
	return out
}

func evaluatePOSSessionClosePolicy(
	ctx context.Context,
	sessionID string,
	countedCash, expectedCash float64,
	rules posSettings,
	attempt posSessionCloseAttempt,
) posSessionClosePolicy {
	fallback := posSessionClosePolicy{VarianceAction: "allow"}

	if attempt.drawerUncounted {
		countedCash = expectedCash
	}
	variance := countedCash - expectedCash
	cashierRole := tenant.PolicyRole(tenant.EffectiveRole(ctx, "cashier"))
	// variance keeps the stored precision: two decimals would hide a 0.001 KWD variance.
	input := map[string]any{
		"session_id":      sessionID,
		"counted_cash":    countedCash,
		"expected_cash":   expectedCash,
		"variance":        roundSnapshotMoney(variance),
		"cashier_role":    cashierRole,
		"require_recount": false,
		// Whether the cashier counted the drawer a second time and confirmed it.
		"recount_confirmed": attempt.recountConfirmed,
		"forced":            attempt.forced,
		"drawer_counted":    !attempt.drawerUncounted,
		// shortage is how much cash is missing (0 when the drawer is over).
		"shortage": roundSnapshotMoney(math.Max(0, -variance)),
		// The company's close rules (Settings → POS): the rule's thresholds
		// are these, so the rule and the settings page never disagree.
		"variance_reason_threshold":   rules.ReasonThreshold,
		"variance_approval_threshold": rules.ApprovalThreshold,
	}

	// A rule (hybrid: its table, or the company's graph around it), evaluated
	// on every close and on the read-only preview. The recount confirmation
	// travels in the close request; no run waits for it.
	r := logicinvoke.Resolve(ctx, posSessionCloseLogicKey, input, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic {
		return fallback
	}
	if r.Error != "" || len(r.Output) == 0 {
		return posSessionClosePolicy{
			VarianceAction:  "block",
			RejectionReason: "session close policy unavailable",
			UsedLogic:       true,
		}
	}
	out := mapSessionCloseOutput(r.Output)
	out.Own = r.Source.Own()
	return out
}

// warning is what a "warn" of the company's own rule says about a close that
// goes through, or "". The platform's default rule says "warn" where it asks
// for a recount and has never shown it.
func (p posSessionClosePolicy) warning() string {
	if !p.Own || p.VarianceAction != "warn" {
		return ""
	}
	if p.RejectionReason != "" {
		return p.RejectionReason
	}
	return "The company's close rule flags this close."
}

func mapSessionCloseOutput(raw map[string]any) posSessionClosePolicy {
	out := posSessionClosePolicy{VarianceAction: "allow", UsedLogic: true}
	if action := trimLogicString(raw["variance_action"]); action != "" {
		out.VarianceAction = action
	}
	if v, ok := raw["require_recount"].(bool); ok {
		out.RequireRecount = v
	}
	if reason := trimLogicString(raw["rejection_reason"]); reason != "" {
		out.RejectionReason = reason
	}
	return out
}

func trimLogicString(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		s := strings.TrimSpace(x)
		if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
			return s[1 : len(s)-1]
		}
		return s
	default:
		return strings.TrimSpace(conv.AsString(v))
	}
}

// EvaluatePOSSessionOpenPolicy runs pos.session.open when published for the tenant.
func EvaluatePOSSessionOpenPolicy(
	ctx context.Context,
	registerID, cashierID, cashierRole string,
	openingFloat float64,
	rules posSettings,
) posSessionOpenPolicy {
	ctx, span := observability.StartServiceSpan(ctx, "service.EvaluatePOSSessionOpenPolicy")
	defer span.End()
	return evaluatePOSSessionOpenPolicy(ctx, registerID, cashierID, cashierRole, openingFloat, rules)
}

// EvaluatePOSSessionClosePolicy runs pos.session.close when published for the tenant.
func EvaluatePOSSessionClosePolicy(
	ctx context.Context,
	sessionID string,
	countedCash, expectedCash float64,
	rules posSettings,
	attempt posSessionCloseAttempt,
) posSessionClosePolicy {
	ctx, span := observability.StartServiceSpan(ctx, "service.EvaluatePOSSessionClosePolicy")
	defer span.End()
	return evaluatePOSSessionClosePolicy(ctx, sessionID, countedCash, expectedCash, rules, attempt)
}
