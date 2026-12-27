package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// enforcePOSSessionOpenPolicy applies the company's opening-float rule
// (Settings → POS: a float above opening_float_approval_above needs a
// supervisor unless the opener may approve sessions themselves; 0 turns it
// off) and then the pos.session.open rule. When either requires a manager,
// approve must yield a verified approver (a server-minted approval token); a
// client "manager_approved" flag is never enough.
func enforcePOSSessionOpenPolicy(
	ctx context.Context,
	registerID, cashierID, cashierRole string,
	openingFloat float64,
	rules posSettings,
	openerMayApprove bool,
	approve func() (string, error),
) error {
	requireManager, msg := false, ""
	if rules.OpeningFloatApprovalAbove > 0 && !openerMayApprove && exceedsThreshold(openingFloat, rules.OpeningFloatApprovalAbove) {
		requireManager, msg = true, "A supervisor must approve an opening float this large."
	}
	policy := evaluatePOSSessionOpenPolicy(ctx, registerID, cashierID, cashierRole, openingFloat, rules)
	return applyPOSSessionOpenPolicy(ctx, policy, requireManager, msg, registerID, openingFloat, approve)
}

// enforcePOSSessionReopenPolicy asks the company's own pos.session.open rule
// when a cashier opens a closed register again through their open session. The
// opening float of that session was judged when it opened, so Settings → POS
// and the platform's default rule do not ask a second time.
func enforcePOSSessionReopenPolicy(
	ctx context.Context,
	registerID, cashierID, cashierRole string,
	openingFloat float64,
	rules posSettings,
	approve func() (string, error),
) error {
	policy := evaluatePOSSessionOpenPolicy(ctx, registerID, cashierID, cashierRole, openingFloat, rules)
	if !policy.Own {
		return nil
	}
	return applyPOSSessionOpenPolicy(ctx, policy, false, "", registerID, openingFloat, approve)
}

func applyPOSSessionOpenPolicy(
	ctx context.Context,
	policy posSessionOpenPolicy,
	requireManager bool,
	msg, registerID string,
	openingFloat float64,
	approve func() (string, error),
) error {
	byRule := false
	if policy.UsedLogic {
		if !policy.Allowed {
			msg := policy.RejectionReason
			if msg == "" {
				msg = "Session open is not allowed"
			}
			return logicinvoke.Refused(ctx, posSessionOpenLogicKey, apperr.Validation(msg))
		}
		if policy.RequireManager && !requireManager {
			requireManager, byRule, msg = true, true, policy.RejectionReason
		}
	}
	if !requireManager {
		return nil
	}
	approverID, err := approve()
	if err != nil {
		return err
	}
	if approverID == "" {
		if msg == "" {
			msg = "Manager approval required to open session"
		}
		// The reason marker lets the POS ask for a manager approval and retry.
		refusal := apperr.Validation(msg).WithDetails(map[string]any{
			"reason":          sessionOpenApprovalRequiredReason,
			"approval_action": approval.ActionOpenSession,
			"resource_id":     registerID,
			"amount":          openingFloat,
		})
		if byRule {
			return logicinvoke.Refused(ctx, posSessionOpenLogicKey, refusal)
		}
		return refusal
	}
	return nil
}

const sessionOpenApprovalRequiredReason = "manager_approval_required"

// enforcePOSSessionCloseAmounts applies the pos.session.close policy to the
// server-derived counted/expected figures, and returns the warning a close
// that may go through carries ("" for none). A verified manager approval of
// this session's variance overrides a block (and stands in for the recount):
// without it the only way past a blocked shortage was a force-close, which
// records no count, variance or snapshot at all.
//
// A forced close answers only to a rule of the company's own. The closer's own
// authority does not lift its block; the approval of another manager does.
func enforcePOSSessionCloseAmounts(ctx context.Context, sessionID string, rules posSettings, attempt posSessionCloseAttempt, managerApproved bool, counted, expected float64) (string, error) {
	policy := evaluatePOSSessionClosePolicy(ctx, sessionID, counted, expected, rules, attempt)
	if !policy.UsedLogic || (attempt.forced && !policy.Own) {
		return "", nil
	}
	if managerApproved {
		return policy.warning(), nil
	}
	if policy.VarianceAction == "block" {
		msg := policy.RejectionReason
		if msg == "" {
			msg = "Session close blocked by cash variance policy"
		}
		variance := 0.0
		if !attempt.drawerUncounted {
			variance = roundSnapshotMoney(counted - expected)
		}
		// The reason marker lets the POS ask a supervisor for this difference and retry.
		details := varianceRefusalDetails(sessionCloseApprovalRequiredReason, sessionID, variance)
		if attempt.forced {
			details["approval_action"] = approval.ActionForceCloseSession
		}
		return "", logicinvoke.Refused(ctx, posSessionCloseLogicKey, apperr.Validation(msg).WithDetails(details))
	}
	if policy.RequireRecount && !attempt.recountConfirmed {
		msg := policy.RejectionReason
		if msg == "" {
			msg = "Cash recount required before closing session"
		}
		return "", logicinvoke.Refused(ctx, posSessionCloseLogicKey,
			apperr.Validation(msg).WithDetails(map[string]any{"reason": sessionCloseRecountRequiredReason}))
	}
	return policy.warning(), nil
}

// Reason markers (error.details.reason) the POS reacts to on a refused close.
const (
	sessionCloseReasonRequiredReason   = "variance_reason_required"
	sessionCloseApprovalRequiredReason = "variance_approval_required"
	sessionCloseRecountRequiredReason  = "recount_required"
	// sessionCloseCountSubmittedReason: a blind closer's first count is final.
	sessionCloseCountSubmittedReason = "count_already_submitted"
)

// varianceRefusalDetails names the counted difference in a refusal that asks
// for a note or an approval: the only place a blind closer learns it before
// the close, and what the approval must be bound to.
func varianceRefusalDetails(reason, sessionID string, variance float64) map[string]any {
	details := map[string]any{"reason": reason, "variance": variance, "amount": math.Abs(variance)}
	if reason == sessionCloseApprovalRequiredReason {
		details["approval_action"] = approval.ActionCloseSession
		details["resource_id"] = sessionID
	}
	return details
}

// enforceSessionVariance applies the company's till-close rules (Settings →
// POS) to a counted close: a difference of more than the reason threshold
// needs a note, and more than the approval threshold someone other than the
// session's cashier who may approve sessions (pos:approve or pos:admin). A
// verified approval of this variance satisfies the approval rule; a closer
// with that authority who is not the session's cashier (a supervisor closing
// someone else's till) carries it themselves.
func (s *DefaultService) enforceSessionVariance(ctx context.Context, rules posSettings, sessionID, cashierID string, variance float64, approved bool, closeNote string) error {
	abs := math.Abs(variance)
	if exceedsThreshold(abs, rules.ReasonThreshold) && strings.TrimSpace(closeNote) == "" {
		return apperr.Validation("Say why the counted cash differs from the expected cash.").
			WithDetails(varianceRefusalDetails(sessionCloseReasonRequiredReason, sessionID, variance))
	}
	if !exceedsThreshold(abs, rules.ApprovalThreshold) || approved {
		return nil
	}
	if s.canManageSessions(ctx) || s.canApproveSessions(ctx) {
		caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
		cashierUser, err := s.employeeUserID(ctx, cashierID)
		if err != nil {
			return err
		}
		if caller != "" && caller != cashierUser {
			return nil
		}
	}
	return apperr.Validation("A supervisor must approve a cash difference this large.").
		WithDetails(varianceRefusalDetails(sessionCloseApprovalRequiredReason, sessionID, variance))
}

// forceCloseVarianceBinding applies the till-close rules to a counted force
// close that the closer's own authority does not cover: past the reason
// threshold it needs a note, and past the approval threshold the force-close
// approval must be bound to the difference. It returns the binding the
// approval must match and whether the difference needs that approval.
func forceCloseVarianceBinding(rules posSettings, sessionID string, variance, minorUnit float64, closeNote string) (approval.Binding, bool, error) {
	b := approval.Binding{Action: approval.ActionForceCloseSession, ResourceID: sessionID}
	abs := math.Abs(variance)
	if exceedsThreshold(abs, rules.ReasonThreshold) && strings.TrimSpace(closeNote) == "" {
		return b, false, apperr.Validation("Say why the counted cash differs from the expected cash.").
			WithDetails(map[string]any{"reason": sessionCloseReasonRequiredReason})
	}
	if !exceedsThreshold(abs, rules.ApprovalThreshold) {
		return b, false, nil
	}
	b.Amount, b.AmountRequired, b.AmountTolerance = &abs, true, minorUnit
	return b, true, nil
}

// forceCloseVarianceApprovalRequired refuses a counted force close whose
// approval does not name its difference. The details say what to ask a
// supervisor for (a force-close approval of this session for this amount), so
// the POS can ask and retry.
func forceCloseVarianceApprovalRequired(sessionID string, amount float64) error {
	return apperr.Validation("A supervisor must approve a cash difference this large.").WithDetails(map[string]any{
		"reason":          sessionCloseApprovalRequiredReason,
		"approval_action": approval.ActionForceCloseSession,
		"resource_id":     sessionID,
		"amount":          amount,
	})
}

func recountConfirmed(data map[string]any) bool {
	v, _ := data["recount_confirmed"].(bool)
	return v
}
