package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// AuthorizeSaleSession locks the cashier session a sale or return is rung on
// (until its transaction ends) and checks the caller may ring it there: the
// session's own cashier, or a POS admin. Only an open session takes sales and
// returns; a force-closed one takes only an offline sale or return its
// terminal queued while the session was open (queuedAt), which then counts as
// late.
func (s *DefaultService) AuthorizeSaleSession(ctx context.Context, sessionID string, queuedAt *time.Time) (plugincaps.SaleSession, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return plugincaps.SaleSession{}, apperr.Validation("session_id is required: a sale is rung on a cashier session")
	}
	scope := tenant.FromContext(ctx)
	rows, _, err := s.Repo().ListForUpdate(ctx, "CashierSession", map[string]any{
		"id": sessionID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
	}, 1, 0)
	if err != nil {
		return plugincaps.SaleSession{}, err
	}
	if len(rows) == 0 {
		return plugincaps.SaleSession{}, apperr.NotFound("CashierSession", sessionID)
	}
	session := rows[0]
	if !s.canManageSessions(ctx) {
		if err := s.verifyAssignedCashier(ctx, crud.Stringify(session["cashier_id"])); err != nil {
			return plugincaps.SaleSession{}, err
		}
	}
	out := plugincaps.SaleSession{
		ID:          sessionID,
		RegisterID:  strings.TrimSpace(crud.Stringify(session["register_id"])),
		CashierID:   strings.TrimSpace(crud.Stringify(session["cashier_id"])),
		CashierName: strings.TrimSpace(crud.Stringify(session["cashier_name"])),
	}
	if out.RegisterID == "" {
		return plugincaps.SaleSession{}, apperr.Validation("cashier session has no register")
	}
	if till := scope.TillRegisterID; till != "" && till != out.RegisterID {
		return plugincaps.SaleSession{}, apperr.Forbidden("this till is set up for another register").
			WithDetails(map[string]any{"reason": "till_register_mismatch"})
	}
	out.OpenedAt = conv.ToTime(session["opened_at"])
	if crud.Stringify(session["status"]) == sessionStatusOpen {
		if err := s.refuseLeaverSession(ctx, out.CashierID); err != nil {
			return plugincaps.SaleSession{}, err
		}
		out.QueuedAt = queuedInOpenSession(out.OpenedAt, queuedAt, time.Now())
		return out, nil
	}
	if !queuedWhileOpen(session, queuedAt) {
		return plugincaps.SaleSession{}, apperr.Conflict("the cashier session is not open").
			WithDetails(map[string]any{"reason": "session_not_open"})
	}
	out.Late = true
	out.QueuedAt = queuedAt
	return out, nil
}

// queuedClockSkew is how far a terminal's clock may be off the server's: a
// queue time within it of the session's opening or of the request's arrival
// is taken as that moment.
const queuedClockSkew = 2 * time.Minute

// queuedInOpenSession is the queued_at an open session accepts: an offline
// replay's queue time falls between the session's opening and the moment the
// request arrived (give or take queuedClockSkew). Anything else is not a
// replay of this session's queue and gets no offline leniency (nil).
func queuedInOpenSession(openedAt time.Time, queuedAt *time.Time, now time.Time) *time.Time {
	if queuedAt == nil || queuedAt.After(now.Add(queuedClockSkew)) ||
		(!openedAt.IsZero() && queuedAt.Before(openedAt.Add(-queuedClockSkew))) {
		return nil
	}
	at := *queuedAt
	if at.After(now) {
		at = now
	}
	if !openedAt.IsZero() && at.Before(openedAt) {
		at = openedAt
	}
	return &at
}

// queuedWhileOpen reports whether an offline sale or return its terminal
// queued at queuedAt was rung while the now force-closed session was open.
// Only a force-closed session can have one still queued on its terminal: a
// terminal closes its own session only once its offline queue has drained.
// On any other closed session, or outside the session's open hours, a
// queued_at is an online request asking to skip the count.
func queuedWhileOpen(session map[string]any, queuedAt *time.Time) bool {
	openedAt, closedAt := conv.ToTime(session["opened_at"]), conv.ToTime(session["closed_at"])
	return queuedAt != nil && crud.Stringify(session["status"]) == sessionStatusForceClosed &&
		!closedAt.IsZero() && !queuedAt.After(closedAt) && !queuedAt.After(time.Now()) &&
		(openedAt.IsZero() || !queuedAt.Before(openedAt))
}
