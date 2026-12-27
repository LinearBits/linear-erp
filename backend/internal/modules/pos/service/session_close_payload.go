package service

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// sessionCloseInput is everything a close request may contribute. Every figure
// that decides money — expected cash, variance, sale rollups — and the closer's
// identity are derived server-side.
type sessionCloseInput struct {
	// counted is the physically counted drawer cash; nil means not counted.
	counted *float64
	// fields are descriptive session columns (denomination_breakdown,
	// close_reason, notes).
	fields map[string]any
	// movementText is descriptive text for the variance cash movement.
	movementText     map[string]any
	recountConfirmed bool
	approvalToken    string
	// force marks a force-close by a manager (pos:admin) or supervisor
	// (pos:approve): the count is optional, the variance policy does not block,
	// the closer is recorded as the approver, and the session ends as
	// force_closed.
	force bool
	// forceApprovalToken is a force_close_session approval minted for a
	// manager or supervisor who is not the caller (e.g. the login screen's
	// "Clear cashier sessions" on the terminal's own token). Its approver is
	// recorded as the closer.
	forceApprovalToken string
	// supersedeClosedShift retires an open session whose register shift is
	// already closed, so a new session can open that register. It is not a
	// client-supplied force-close: the count is skipped and the caller does
	// not need pos:admin.
	supersedeClosedShift bool
}

type sessionCloseResult struct {
	session          map[string]any
	registerID       string
	counted          float64
	expected         float64
	variance         float64
	previousVariance float64
	drawerUncounted  bool
	approverID       string
	status           string
	// warning is what the company's close rule says about a close it let through.
	warning string
}

// answer is what a close returns to the till.
func (r *sessionCloseResult) answer() map[string]any {
	out := map[string]any{"session": r.session}
	if r.warning != "" {
		out["warning"] = r.warning
	}
	return out
}

// sessionCloseClientFields are the only session columns a close request may
// set. Status, register, cashier, balances, variance, sale rollups and
// closer identity are server-owned: a client that wrote total_cash rewrote the
// EOD totals, and one that wrote closed_by_name could spoof the displayed closer.
var sessionCloseClientFields = map[string]struct{}{
	"denomination_breakdown": {}, "close_reason": {}, "notes": {},
}

func filterPOSSessionCloseUpdate(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		if _, ok := sessionCloseClientFields[k]; ok {
			out[k] = v
		}
	}
	return out
}

// countedClosingBalance reads the counted drawer cash, distinguishing "not
// provided" (nil) from a genuine count of 0.
func countedClosingBalance(src map[string]any) (*float64, error) {
	raw, ok := src["closing_balance"]
	if !ok || raw == nil {
		return nil, nil
	}
	if s, isString := raw.(string); isString && strings.TrimSpace(s) == "" {
		return nil, nil
	}
	v, ok := conv.AsFloat64(raw)
	if !ok {
		return nil, apperr.Validation("closing_balance must be a finite number")
	}
	if !validate.NumericFitsScale(v, 10, 4) {
		return nil, apperr.Validation("closing_balance must have at most four decimal places and fit numeric(14,4)")
	}
	return &v, nil
}

// closeInputFromPayload maps the sessionOperations close payload onto the close
// input. Only session_update carries session fields; register_update and the
// movement's amounts/ids are ignored (server-owned).
func closeInputFromPayload(data map[string]any) (sessionCloseInput, error) {
	sessionUpdate, _ := data["session_update"].(map[string]any)
	counted, err := countedClosingBalance(sessionUpdate)
	if err != nil {
		return sessionCloseInput{}, err
	}
	in := sessionCloseInput{
		counted:          counted,
		fields:           filterPOSSessionCloseUpdate(sessionUpdate),
		recountConfirmed: recountConfirmed(data),
		approvalToken:    sessionApprovalToken(data),
	}
	if m, ok := data["movement_data"].(map[string]any); ok {
		in.movementText = m
	}
	return in, nil
}
