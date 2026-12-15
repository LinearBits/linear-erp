package cache

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func cacheFenceKey(key string) string {
	// CRUD item keys use the crud: namespace. Hashing the complete key into a
	// separate namespace prevents valid IDs ending in fence-like suffixes from
	// aliasing another item's token.
	digest := sha256.Sum256([]byte(key))
	return "cache:fence:v1:" + base64.RawURLEncoding.EncodeToString(digest[:])
}

func cacheFenceTTL(itemTTL time.Duration) time.Duration {
	if itemTTL <= 0 {
		itemTTL = defaultReadOnlyTTL
	}
	return itemTTL + cacheFenceGracePeriod
}

func cacheTTLMillis(ttl time.Duration) int64 {
	millis := ttl.Milliseconds()
	if ttl > 0 && millis == 0 {
		return 1
	}
	return millis
}

func newCacheFenceToken() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func (s *Store) cacheFenceToken(ctx context.Context, key string, itemTTL time.Duration) (string, bool) {
	if s == nil || s.rdb == nil || s.isOffline() {
		return "", false
	}
	candidate, err := newCacheFenceToken()
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.fence.token_error",
			slog.String("cache_bucket", keyBucket(key)),
			logging.ErrorAttr(err),
		)
		return "", false
	}
	opCtx, cancel := s.redisContext(ctx)
	defer cancel()
	var token string
	err = s.executeRedis(opCtx, func(ctx context.Context) error {
		value, runErr := fencedTokenScript.Run(
			ctx,
			s.rdb,
			[]string{key, cacheFenceKey(key)},
			candidate,
			cacheTTLMillis(cacheFenceTTL(itemTTL)),
		).Text()
		token = value
		return runErr
	})
	if err != nil {
		s.markOfflineAfter(ctx)
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.fence.get_error",
			slog.String("cache_bucket", keyBucket(key)),
			logging.ErrorAttr(err),
		)
		return "", false
	}
	return token, token != ""
}

func setIfFenceToken[T any](ctx context.Context, s *Store, key, token string, value T, ttl time.Duration) {
	if s == nil || s.rdb == nil || s.isOffline() || token == "" {
		return
	}
	data, err := json.Marshal(value)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.marshal.error",
			slog.String("cache_bucket", keyBucket(key)),
			logging.ErrorAttr(err),
		)
		return
	}
	opCtx, cancel := s.redisContext(ctx)
	defer cancel()
	err = s.executeRedis(opCtx, func(ctx context.Context) error {
		return fencedSetScript.Run(
			ctx,
			s.rdb,
			[]string{key, cacheFenceKey(key)},
			token,
			data,
			cacheTTLMillis(ttl),
			cacheTTLMillis(cacheFenceTTL(ttl)),
		).Err()
	})
	if err != nil {
		s.markOfflineAfter(ctx)
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.fence.set_error",
			slog.String("cache_bucket", keyBucket(key)),
			logging.ErrorAttr(err),
		)
	}
}

// InvalidateFenced atomically replaces a key's bounded fence token and removes
// its value. A read that started with the prior token cannot repopulate the key.
// Like Invalidate, it is sent while the store is marked offline.
func (s *Store) InvalidateFenced(ctx context.Context, key string, itemTTL time.Duration) {
	if s == nil || s.rdb == nil {
		return
	}
	token, err := newCacheFenceToken()
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.fence.token_error",
			slog.String("cache_bucket", keyBucket(key)),
			logging.ErrorAttr(err),
		)
		return
	}
	opCtx, cancel := s.redisContext(ctx)
	defer cancel()
	if err := s.executeRedis(opCtx, func(ctx context.Context) error {
		return fencedInvalidateScript.Run(
			ctx,
			s.rdb,
			[]string{key, cacheFenceKey(key)},
			token,
			cacheTTLMillis(cacheFenceTTL(itemTTL)),
		).Err()
	}); err != nil {
		s.markOfflineAfter(ctx)
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.fence.invalidate_error",
			slog.String("cache_bucket", keyBucket(key)),
			logging.ErrorAttr(err),
		)
	}
}

// InvalidatePattern removes all keys matching a glob pattern. Both the SCAN loop
// and the Del run under the circuit breaker and op timeout so a slow keyspace
// scan cannot block the caller indefinitely. Like Invalidate, it is sent while
// the store is marked offline.
func (s *Store) InvalidatePattern(ctx context.Context, pattern string) {
	if s == nil || s.rdb == nil {
		return
	}

	opCtx, cancel := s.redisContext(ctx)
	defer cancel()
	if err := s.executeRedis(opCtx, func(ctx context.Context) error {
		iter := s.rdb.Scan(ctx, 0, pattern, 100).Iterator()
		var keys []string
		for iter.Next(ctx) {
			keys = append(keys, iter.Val())
		}
		if err := iter.Err(); err != nil {
			return err
		}
		if len(keys) > 0 {
			return s.rdb.Del(ctx, keys...).Err()
		}
		return nil
	}); err != nil {
		s.markOfflineAfter(ctx)
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.invalidate_pattern.error",
			slog.String("cache_bucket", keyBucket(pattern)),
			logging.ErrorAttr(err),
		)
	}
}

func keyBucket(key string) string {
	if key == "" {
		return "unknown"
	}
	parts := strings.SplitN(key, ":", 2)
	return parts[0]
}

// GetOrFetch implements read-through caching: check Redis first, on miss call
// fetchFn to load from the source (e.g. DB), store the result with the given TTL,
// and return it. If the cache store is unavailable, fetchFn is called directly.
// Errors from fetchFn are returned as-is without caching.
func GetOrFetch[T any](
	ctx context.Context,
	s *Store,
	key string,
	ttl time.Duration,
	fetchFn func(ctx context.Context) (T, error),
) (T, error) {
	if fetchFn == nil {
		var zero T
		return zero, fmt.Errorf("cache fetchFn is nil")
	}
	if val, ok := Get[T](ctx, s, key); ok {
		return val, nil
	}
	// Collapse concurrent misses for the same key so only one fetchFn runs per
	// key during the miss window; waiters share the result.
	if s == nil {
		val, err := fetchFn(ctx)
		if err != nil {
			var zero T
			return zero, err
		}
		Set(ctx, s, key, val, ttl)
		return val, nil
	}
	res, err := s.flight(ctx, key, func() (any, error) {
		// Re-check the cache: an earlier in-flight fetch may have populated it.
		if val, ok := Get[T](ctx, s, key); ok {
			return val, nil
		}
		val, err := fetchFn(ctx)
		if err != nil {
			return nil, err
		}
		Set(ctx, s, key, val, ttl)
		return val, nil
	})
	if err != nil {
		var zero T
		return zero, err
	}
	val, ok := res.(T)
	if res == nil {
		var zero T
		return zero, nil
	}
	if !ok {
		var zero T
		err := fmt.Errorf("unexpected cache singleflight result type %T", res)
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.get_or_fetch.result_type_unexpected",
			logging.ErrorAttr(err),
			slog.String("cache_bucket", keyBucket(key)),
			slog.String(logging.FieldFailureLocation, "cache.GetOrFetch"),
			slog.String(logging.FieldFailureStep, "type_assert_singleflight_result"),
		)
		return zero, err
	}
	return cloneFetchResult(val)
}

// GetOrFetchFenced implements cache-aside reads with a bounded invalidation token.
// A miss only populates Redis when no invalidation occurred during its source read.
func GetOrFetchFenced[T any](
	ctx context.Context,
	s *Store,
	key string,
	ttl time.Duration,
	fetchFn func(ctx context.Context) (T, error),
) (T, error) {
	if fetchFn == nil {
		var zero T
		return zero, fmt.Errorf("cache fetchFn is nil")
	}
	if s == nil || s.rdb == nil || s.isOffline() {
		return fetchFn(ctx)
	}
	token, ok := s.cacheFenceToken(ctx, key, ttl)
	if !ok {
		return fetchFn(ctx)
	}
	if val, hit := Get[T](ctx, s, key); hit {
		return val, nil
	}

	singleflightKey := key + ":fence:" + token
	res, err := s.flight(ctx, singleflightKey, func() (any, error) {
		currentToken, usable := s.cacheFenceToken(ctx, key, ttl)
		if !usable || currentToken != token {
			return fetchFn(ctx)
		}
		if val, hit := Get[T](ctx, s, key); hit {
			return val, nil
		}
		val, fetchErr := fetchFn(ctx)
		if fetchErr != nil {
			return nil, fetchErr
		}
		setIfFenceToken(ctx, s, key, token, val, ttl)
		return val, nil
	})
	if err != nil {
		var zero T
		return zero, err
	}
	val, ok := res.(T)
	if res == nil {
		var zero T
		return zero, nil
	}
	if !ok {
		var zero T
		err := fmt.Errorf("unexpected fenced cache singleflight result type %T", res)
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.get_or_fetch_fenced.result_type_unexpected",
			slog.String("cache_bucket", keyBucket(key)),
		)
		return zero, err
	}
	return cloneFetchResult(val)
}

// flight runs load under singleflight for key. The flight runs on the context
// of the request that leads it, so when that request is cancelled or times out
// every waiter gets its error. A waiter whose own request is still alive then
// runs load itself: another client's disconnect must not fail its request.
func (s *Store) flight(ctx context.Context, key string, load func() (any, error)) (any, error) {
	res, err, shared := s.sf.Do(key, load)
	if shared && ctx.Err() == nil &&
		(errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		return load()
	}
	return res, err
}

func cloneFetchResult[T any](value T) (T, error) {
	var out T
	encoded, err := json.Marshal(value)
	if err != nil {
		return out, fmt.Errorf("clone cache result: %w", err)
	}
	if err := json.Unmarshal(encoded, &out); err != nil {
		return out, fmt.Errorf("clone cache result: %w", err)
	}
	return out, nil
}

// Available returns true if the cache store has a live Redis connection.
func (s *Store) Available() bool {
	return s != nil && s.rdb != nil && !s.isOffline()
}
