package approval

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisNonceStore shares consumed nonces across replicas.
type RedisNonceStore struct{ rdb *redis.Client }

// NewRedisNonceStore returns a NonceStore backed by rdb.
func NewRedisNonceStore(rdb *redis.Client) *RedisNonceStore { return &RedisNonceStore{rdb: rdb} }

// Claim sets the nonce key only if absent.
func (s *RedisNonceStore) Claim(ctx context.Context, nonce string, ttl time.Duration) (bool, error) {
	return s.rdb.SetNX(ctx, "approval:nonce:"+nonce, 1, ttl).Result()
}

// Used reports whether the nonce was claimed, without claiming it.
func (s *RedisNonceStore) Used(ctx context.Context, nonce string) (bool, error) {
	n, err := s.rdb.Exists(ctx, "approval:nonce:"+nonce).Result()
	return n > 0, err
}
