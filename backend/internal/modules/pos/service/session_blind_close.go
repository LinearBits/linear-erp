package service

import (
	"context"
	"math"
	"strconv"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Blind close (Settings → POS): the session's own cashier counts the drawer
// without knowing what it should hold. Until the session is closed, a closer
// who may not approve session exceptions reads none of the figures that give
// the expected cash away, and their first count is the count: the difference
// they learn from a refusal cannot be counted away.

// blindSummaryFigures are the summary figures a blind closer does not read.
var blindSummaryFigures = []string{
	"expected_cash", "expected_cash_source",
	"total_sales", "total_tax", "total_refunds", "net_sales", "refunds_by_tender",
	"total_cash", "total_card", "total_mobile", "total_other", "total_unallocated", "takings_by_tender", "other_payments_by_tender",
	"variance_reason_threshold", "variance_approval_threshold",
}

// blindSessionFigures are the session record's running figures a blind closer
// does not read.
var blindSessionFigures = []string{
	"total_cash", "total_card", "total_mobile", "total_other", "total_sales", "total_refunds",
	"expected_balance", "variance", "closing_balance",
}

// readsBlind reports whether the caller reads this session blind: the company
// closes blind, the session is still open, and the caller holds neither
// pos:approve nor pos:admin.
func (s *DefaultService) readsBlind(ctx context.Context, rules posSettings, session map[string]any) bool {
	return rules.BlindClose && sessionIsOpen(session) && !s.canApproveSessions(ctx) && !s.canManageSessions(ctx)
}

func withoutKeys(m map[string]any, keys []string) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	for _, k := range keys {
		delete(out, k)
	}
	return out
}

// blindSessionView is the session as the caller may read it.
func (s *DefaultService) blindSessionView(ctx context.Context, session map[string]any) (map[string]any, error) {
	if session == nil || !sessionIsOpen(session) {
		return session, nil
	}
	rules, err := s.posSettingsFor(ctx, crud.Stringify(session["company_id"]))
	if err != nil {
		return nil, s.LogInfraError(ctx, "session.blind.settings", err)
	}
	if s.readsBlind(ctx, rules, session) {
		return withoutKeys(session, blindSessionFigures), nil
	}
	return session, nil
}

// keepBlindCount makes a blind closer's first count final: it is recorded on
// the session before the close is tried (so a refused close keeps it), and a
// later close with another count is refused. Closers who may approve session
// exceptions, and companies that do not close blind, count freely.
func (s *DefaultService) keepBlindCount(ctx context.Context, sessionID string, counted, minorUnit float64) error {
	if s.canApproveSessions(ctx) || s.canManageSessions(ctx) {
		return nil
	}
	session, err := s.Get(ctx, sessionID)
	if err != nil {
		return err
	}
	if !sessionIsOpen(session) {
		return nil
	}
	rules, err := s.posSettingsFor(ctx, crud.Stringify(session["company_id"]))
	if err != nil {
		return s.LogInfraError(ctx, "session.blind.settings", err)
	}
	if !rules.BlindClose {
		return nil
	}
	if err := s.verifyAssignedCashier(ctx, crud.Stringify(session["cashier_id"])); err != nil {
		return err
	}
	return s.holdBlindCount(ctx, sessionID, counted, minorUnit)
}

// holdBlindCount keeps counted as the session's blind count when none is on
// record and refuses a count that differs from the one that is. The close
// runs it again under its row lock: a count kept by a concurrent close, which
// the unlocked attempt can miss, is seen there.
func (s *DefaultService) holdBlindCount(ctx context.Context, sessionID string, counted, minorUnit float64) error {
	recorded, ok, err := s.posRepo.SubmitBlindCount(ctx, "", "", sessionID, counted)
	if err != nil {
		return err
	}
	if ok && math.Abs(recorded-counted) >= minorUnit/2 {
		return apperr.Validation("This drawer was already counted at " + strconv.FormatFloat(recorded, 'f', -1, 64) +
			". A blind close keeps the first count; a supervisor can close it if that count was wrong.").
			WithDetails(map[string]any{"reason": sessionCloseCountSubmittedReason, "counted": recorded})
	}
	return nil
}
