package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// cashierRevocationID is the id the JWT validator looks a token's revocation
// up by (tokenRevocationID): the JTI claim when present (cashier session
// tokens always carry one), otherwise the SHA-256 of the raw token.
func cashierRevocationID(cl *claims.Claims, token string) string {
	if id := strings.TrimSpace(cl.ID); id != "" {
		return id
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// claimCashierRefresh revokes the exchanged token before its replacement is
// issued, as this refresh's claim on it. Revoked after issuing, two refreshes
// of one token both passed validation and each came back with a live token.
// The refresh that loses is 401 (the token it holds is spent); a store that
// does not answer is 503. release restores the token when the refresh fails
// after the claim.
func (s *service) claimCashierRefresh(ctx context.Context, cl *claims.Claims, token string) (release func(), err error) {
	if cl.ExpiresAt == nil || time.Until(cl.ExpiresAt.Time) <= 0 {
		return nil, apperr.Unauthorized("cashier session expired")
	}
	revID := cashierRevocationID(cl, token)
	claim := uuid.NewString()
	won, err := s.store.ClaimSessionRefresh(ctx, revID, claim, time.Until(cl.ExpiresAt.Time))
	if err != nil {
		_ = logPOSSessionError(ctx, "pos_session.refresh.claim_failed", "cashier_refresh", "claim_session_token", err)
		return nil, apperr.ServiceUnavailable("cashier session refresh is temporarily unavailable")
	}
	if !won {
		return nil, apperr.Unauthorized("cashier session already refreshed")
	}
	return func() {
		if err := s.store.ReleaseSessionRefresh(context.WithoutCancel(ctx), revID, claim); err != nil {
			_ = logPOSSessionError(ctx, "pos_session.refresh.release_failed", "cashier_refresh", "release_session_token", err)
		}
	}, nil
}
