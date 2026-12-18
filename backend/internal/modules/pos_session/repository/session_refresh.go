package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

var releaseSessionRefreshScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
	return redis.call('DEL', KEYS[1])
end
return 0
`)

// ClaimSessionRefresh revokes the cashier session token tokenID for ttl as a
// refresh's claim on it, in one SET NX: of concurrent refreshes of one token
// exactly one gets true, and a token already revoked (refreshed, signed out,
// its till unbound) gets false. claim marks the revocation as that refresh's
// own for ReleaseSessionRefresh.
func (s *Store) ClaimSessionRefresh(ctx context.Context, tokenID, claim string, ttl time.Duration) (bool, error) {
	if tokenID == "" || claim == "" || ttl <= 0 {
		return false, nil
	}
	if s.Rdb == nil {
		if s.Db != nil {
			return s.pgClaimSessionRefresh(ctx, tokenID, claim, ttl)
		}
		return false, errors.New("pos: session store unavailable")
	}
	won, err := s.Rdb.SetNX(ctx, jwtRevokedKeyPrefix+tokenID, claim, ttl).Result()
	if err != nil {
		return false, fmt.Errorf("pos: claim session refresh: %w", err)
	}
	return won, nil
}

// ReleaseSessionRefresh undoes a claim whose refresh then failed, so the till
// can retry with the token it still holds. A sign-out or unbind that revoked
// the token since replaced the claim's marker, and the token stays revoked.
func (s *Store) ReleaseSessionRefresh(ctx context.Context, tokenID, claim string) error {
	if tokenID == "" || claim == "" {
		return nil
	}
	if s.Rdb == nil {
		if s.Db != nil {
			return s.pgReleaseSessionRefresh(ctx, tokenID, claim)
		}
		return nil
	}
	if err := releaseSessionRefreshScript.Run(ctx, s.Rdb, []string{jwtRevokedKeyPrefix + tokenID}, claim).Err(); err != nil {
		return fmt.Errorf("pos: release session refresh: %w", err)
	}
	return nil
}
