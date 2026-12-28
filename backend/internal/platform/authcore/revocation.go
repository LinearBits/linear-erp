package authcore

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	redisRevokedKeyPrefix   = "jwt:revoked:"
	redisUserEpochKeyPrefix = "jwt:user_epoch:"
)

// RevocationStore records revoked JWT token IDs so they can be rejected until expiry.
// Implementations should set TTL on stored keys to match the token's expiry.
type RevocationStore interface {
	IsRevoked(ctx context.Context, tokenID string) (bool, error)
	Revoke(ctx context.Context, tokenID string, expiresAt time.Time) error
}

// RedisRevocationStore stores revoked token IDs in Redis with TTL so keys expire automatically.
type RedisRevocationStore struct {
	client *redis.Client
}

// NewRedisRevocationStore returns a RevocationStore backed by Redis.
func NewRedisRevocationStore(client *redis.Client) *RedisRevocationStore {
	return &RedisRevocationStore{client: client}
}

// LookupRevocationState batches per-token and per-user epoch checks in one Redis round trip.
func (s *RedisRevocationStore) LookupRevocationState(
	ctx context.Context,
	tokenID, userID string,
) (revoked bool, revokeBefore time.Time, err error) {
	if s.client == nil {
		return false, time.Time{}, nil
	}
	pipe := s.client.Pipeline()
	existsCmd := pipe.Exists(ctx, redisRevokedKeyPrefix+tokenID)
	var epochCmd *redis.StringCmd
	if userID != "" {
		epochCmd = pipe.Get(ctx, redisUserEpochKeyPrefix+userID)
	}
	// go-redis returns redis.Nil from Exec when any pipelined GET misses its key;
	// that is expected for users without a recorded revoke-before epoch.
	if _, err = pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return false, time.Time{}, fmt.Errorf("redis pipeline revocation lookup: %w", err)
	}
	n, err := existsCmd.Result()
	if err != nil {
		return false, time.Time{}, fmt.Errorf("redis exists: %w", err)
	}
	revoked = n > 0
	if epochCmd == nil {
		return revoked, time.Time{}, nil
	}
	val, err := epochCmd.Result()
	if errors.Is(err, redis.Nil) {
		return revoked, time.Time{}, nil
	}
	if err != nil {
		return false, time.Time{}, fmt.Errorf("redis get user epoch: %w", err)
	}
	t, err := time.Parse(time.RFC3339Nano, val)
	if err != nil {
		return false, time.Time{}, fmt.Errorf("parse user epoch: %w", err)
	}
	return revoked, t, nil
}

// RevocationBatchChecker enables a single Redis round trip for JWT validation.
type RevocationBatchChecker interface {
	LookupRevocationState(ctx context.Context, tokenID, userID string) (revoked bool, revokeBefore time.Time, err error)
}

// IsRevoked returns true if the token ID is present in the store.
func (s *RedisRevocationStore) IsRevoked(ctx context.Context, tokenID string) (bool, error) {
	if s.client == nil {
		return false, nil
	}
	key := redisRevokedKeyPrefix + tokenID
	n, err := s.client.Exists(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf("redis exists: %w", err)
	}
	return n > 0, nil
}

// Revoke records the token ID as revoked until expiresAt (key TTL set to remaining time).
func (s *RedisRevocationStore) Revoke(ctx context.Context, tokenID string, expiresAt time.Time) error {
	if s.client == nil {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"auth.revocation.store_unavailable",
			slog.String(logging.FieldFailureLocation, "auth.RevocationStore.Revoke"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String("module", "auth"),
			slog.String("operation", "revocation_revoke"),
		)
		return nil
	}
	key := redisRevokedKeyPrefix + tokenID
	ttl := time.Until(expiresAt)
	if ttl <= 0 {
		return nil
	}
	return s.client.Set(ctx, key, "1", ttl).Err()
}

// SetRevokeBefore records that all of the user's tokens issued before `at` are
// revoked. Implements UserEpochStore for multi-instance deployments.
func (s *RedisRevocationStore) SetRevokeBefore(ctx context.Context, userID string, at, expiresAt time.Time) error {
	if s.client == nil {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"auth.revocation.set_revoke_before_unavailable",
			slog.String("user_id", userID),
			slog.String(logging.FieldFailureLocation, "auth.RevocationStore.SetRevokeBefore"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String("module", "auth"),
			slog.String("operation", "revocation_set_revoke_before"),
		)
		return nil
	}
	if userID == "" {
		return nil
	}
	key := redisUserEpochKeyPrefix + userID
	ttl := time.Until(expiresAt)
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return s.client.Set(ctx, key, at.UTC().Format(time.RFC3339Nano), ttl).Err()
}

// RevokeBefore returns the recorded revoke-before instant for the user.
func (s *RedisRevocationStore) RevokeBefore(ctx context.Context, userID string) (time.Time, error) {
	if s.client == nil || userID == "" {
		return time.Time{}, nil
	}
	key := redisUserEpochKeyPrefix + userID
	val, err := s.client.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("redis get user epoch: %w", err)
	}
	t, err := time.Parse(time.RFC3339Nano, val)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse user epoch: %w", err)
	}
	return t, nil
}
