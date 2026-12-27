package service

import (
	"context"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// ForceCloseSessionFromPayload is the one force-close entry point
// (sessionOperations force_close_session). A force close is a manager
// (pos:admin) or supervisor (pos:approve) action on any session of the
// company; a caller without that authority (the terminal login on "Clear
// cashier sessions") carries a server-minted force_close_session approval.
// The approval is passed on even when the caller has authority: a different
// manager's approval is what closes the signed-in manager's own session.
// Verification, and the decision to ignore a token that does not verify for a
// caller who needs none, happen inside the close.
func (s *DefaultService) ForceCloseSessionFromPayload(ctx context.Context, sessionID string, payload map[string]any) (any, error) {
	if sessionID == "" {
		return nil, apperr.BadRequest("session_id is required")
	}
	ctx, err := s.sessionScopeContext(ctx, payload)
	if err != nil {
		return nil, err
	}
	updates := unwrapPayloadUpdates(payload)
	token := sessionApprovalToken(payload)
	if token == "" {
		token = sessionApprovalToken(updates)
	}
	if token == "" && !s.canManageSessions(ctx) && !s.canApproveSessions(ctx) {
		return nil, apperr.Forbidden("a POS manager or supervisor approval is required to force close a session")
	}
	return s.forceCloseSession(ctx, sessionID, updates, token, recountConfirmed(payload))
}
