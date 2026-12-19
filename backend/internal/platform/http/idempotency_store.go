package http

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// idempotencyStore holds Idempotency-Key records. A record is claimed with an
// in-flight value; only the owner of that exact value may complete or release it.
type idempotencyStore interface {
	// claim stores pending under key when the key is free. When it is taken,
	// claimed is false and existing holds the stored record.
	claim(ctx context.Context, key string, pending []byte, ttl time.Duration) (existing []byte, claimed bool, err error)
	// complete replaces the caller's pending value with done.
	complete(ctx context.Context, key string, pending, done []byte, ttl time.Duration) error
	// release deletes the key if it still holds the caller's pending value.
	release(ctx context.Context, key string, pending []byte) error
}

type redisIdempotencyStore struct{ rdb *redis.Client }

var (
	idempotencyCompleteScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	redis.call("SET", KEYS[1], ARGV[2], "PX", ARGV[3])
	return 1
end
return 0`)
	idempotencyReleaseScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
end
return 0`)
)

func (s redisIdempotencyStore) claim(ctx context.Context, key string, pending []byte, ttl time.Duration) ([]byte, bool, error) {
	// The existing record can expire between SET NX and GET; retry the claim then.
	for attempt := 0; attempt < 3; attempt++ {
		err := s.rdb.SetArgs(ctx, key, pending, redis.SetArgs{Mode: "NX", TTL: ttl}).Err()
		if err == nil {
			return nil, true, nil
		}
		if !errors.Is(err, redis.Nil) {
			return nil, false, err
		}
		existing, err := s.rdb.Get(ctx, key).Bytes()
		if err == nil {
			return existing, false, nil
		}
		if !errors.Is(err, redis.Nil) {
			return nil, false, err
		}
	}
	return nil, false, errors.New("idempotency key churned during claim")
}

var errIdempotencyClaimLost = errors.New("idempotency claim lost before completion")

func (s redisIdempotencyStore) complete(ctx context.Context, key string, pending, done []byte, ttl time.Duration) error {
	updated, err := idempotencyCompleteScript.Run(ctx, s.rdb, []string{key}, pending, done, ttl.Milliseconds()).Int64()
	if err != nil {
		return err
	}
	if updated == 0 {
		return errIdempotencyClaimLost
	}
	return nil
}

func (s redisIdempotencyStore) release(ctx context.Context, key string, pending []byte) error {
	return idempotencyReleaseScript.Run(ctx, s.rdb, []string{key}, pending).Err()
}

// memoryIdempotencyStore is the single-instance fallback used when Redis is not
// configured (development and tests; production requires REDIS_URL).
type memoryIdempotencyStore struct {
	mu        sync.Mutex
	entries   map[string]memoryIdempotencyEntry
	lastSweep time.Time
	now       func() time.Time
}

type memoryIdempotencyEntry struct {
	value   []byte
	expires time.Time
}

func newMemoryIdempotencyStore() *memoryIdempotencyStore {
	return &memoryIdempotencyStore{entries: map[string]memoryIdempotencyEntry{}, now: time.Now}
}

func (s *memoryIdempotencyStore) live(key string, now time.Time) (memoryIdempotencyEntry, bool) {
	e, ok := s.entries[key]
	if !ok || !now.Before(e.expires) {
		return memoryIdempotencyEntry{}, false
	}
	return e, true
}

const maxMemoryIdempotencyEntries = 10000

func (s *memoryIdempotencyStore) evictExpiredLocked(now time.Time) {
	for k, e := range s.entries {
		if !now.Before(e.expires) {
			delete(s.entries, k)
		}
	}
	s.lastSweep = now
}

func (s *memoryIdempotencyStore) claim(_ context.Context, key string, pending []byte, ttl time.Duration) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if now.Sub(s.lastSweep) > time.Minute {
		s.evictExpiredLocked(now)
	}
	if e, ok := s.live(key, now); ok {
		return e.value, false, nil
	}
	if len(s.entries) >= maxMemoryIdempotencyEntries {
		s.evictExpiredLocked(now)
	}
	if len(s.entries) >= maxMemoryIdempotencyEntries {
		var oldestKey string
		var oldestExpiry time.Time
		first := true
		for k, e := range s.entries {
			if first || e.expires.Before(oldestExpiry) {
				oldestKey, oldestExpiry, first = k, e.expires, false
			}
		}
		if !first {
			delete(s.entries, oldestKey)
		}
	}
	s.entries[key] = memoryIdempotencyEntry{value: pending, expires: now.Add(ttl)}
	return nil, true, nil
}

func (s *memoryIdempotencyStore) complete(_ context.Context, key string, pending, done []byte, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if e, ok := s.live(key, now); ok && bytes.Equal(e.value, pending) {
		s.entries[key] = memoryIdempotencyEntry{value: done, expires: now.Add(ttl)}
	}
	return nil
}

func (s *memoryIdempotencyStore) release(_ context.Context, key string, pending []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.live(key, s.now()); ok && bytes.Equal(e.value, pending) {
		delete(s.entries, key)
	}
	return nil
}
