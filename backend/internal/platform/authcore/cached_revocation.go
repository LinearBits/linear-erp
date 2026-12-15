package authcore

import (
	"context"
	"strings"
	"time"

	platformcache "github.com/LinearBits/linear-erp/internal/platform/cache"
)

const (
	// One second bounds how long a token revoked on another replica can still
	// pass an auth check that cached "not revoked". Explicit revokes on this
	// process drop the cache entry immediately.
	revocationLookupCacheTTL  = time.Second
	revocationLookupCacheSize = 10_000
)

type revocationLookupResult struct {
	revoked      bool
	revokeBefore time.Time
}

// CachedRevocationStore wraps a RedisRevocationStore with a short-lived in-process
// cache for LookupRevocationState to cut Redis round trips on hot auth paths.
type CachedRevocationStore struct {
	inner *RedisRevocationStore
	cache *platformcache.LocalTTLCache[string, revocationLookupResult]
}

// NewCachedRevocationStore wraps inner when non-nil; returns inner unchanged if nil.
func NewCachedRevocationStore(inner *RedisRevocationStore) RevocationStore {
	if inner == nil {
		return nil
	}
	return &CachedRevocationStore{
		inner: inner,
		cache: platformcache.NewLocalTTLCache[string, revocationLookupResult](
			revocationLookupCacheTTL,
			revocationLookupCacheSize,
		),
	}
}

func revocationCacheKey(tokenID, userID string) string {
	return tokenID + "\x00" + userID
}

func (s *CachedRevocationStore) LookupRevocationState(
	ctx context.Context,
	tokenID, userID string,
) (revoked bool, revokeBefore time.Time, err error) {
	key := revocationCacheKey(tokenID, userID)
	now := time.Now()
	if hit, ok := s.cache.Get(now, key); ok {
		return hit.revoked, hit.revokeBefore, nil
	}
	revoked, revokeBefore, err = s.inner.LookupRevocationState(ctx, tokenID, userID)
	if err != nil {
		return false, time.Time{}, err
	}
	s.cache.Set(now, key, revocationLookupResult{revoked: revoked, revokeBefore: revokeBefore})
	return revoked, revokeBefore, nil
}

func (s *CachedRevocationStore) IsRevoked(ctx context.Context, tokenID string) (bool, error) {
	revoked, _, err := s.LookupRevocationState(ctx, tokenID, "")
	if err != nil {
		return false, err
	}
	return revoked, nil
}

func (s *CachedRevocationStore) Revoke(ctx context.Context, tokenID string, expiresAt time.Time) error {
	s.cache.RemoveWhere(func(k string) bool {
		return strings.HasPrefix(k, tokenID+"\x00")
	})
	return s.inner.Revoke(ctx, tokenID, expiresAt)
}

func (s *CachedRevocationStore) SetRevokeBefore(ctx context.Context, userID string, at, expiresAt time.Time) error {
	if userID != "" {
		suffix := "\x00" + userID
		s.cache.RemoveWhere(func(k string) bool { return strings.HasSuffix(k, suffix) })
	}
	return s.inner.SetRevokeBefore(ctx, userID, at, expiresAt)
}

func (s *CachedRevocationStore) RevokeBefore(ctx context.Context, userID string) (time.Time, error) {
	return s.inner.RevokeBefore(ctx, userID)
}
