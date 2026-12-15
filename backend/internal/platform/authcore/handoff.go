package authcore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	handoffCodeTTL    = 60 * time.Second
	handoffCodePrefix = "auth:handoff:"
)

// HandoffCodeStore manages short-lived single-use codes for cross-subdomain auth handoff.
// A handoff code carries an opaque reference to an access token so the destination
// subdomain can authenticate without ever putting the JWT in the URL fragment
// (which would expose it in browser history, server logs, and the Referer header).
type HandoffCodeStore struct {
	rdb *redis.Client

	mu       sync.Mutex
	fallback map[string]fallbackEntry
}

type fallbackEntry struct {
	token     string
	expiresAt time.Time
}

// NewHandoffCodeStore creates a HandoffCodeStore backed by Redis.
// If rdb is nil, it gracefully degrades to an in-memory store for local development.
func NewHandoffCodeStore(rdb *redis.Client) *HandoffCodeStore {
	return &HandoffCodeStore{
		rdb:      rdb,
		fallback: make(map[string]fallbackEntry),
	}
}

// Create generates a cryptographically random 32-byte code and stores the
// provided access token under that code with a 60-second TTL.
// The code is single-use: Redeem deletes it atomically.
func (s *HandoffCodeStore) Create(ctx context.Context, accessToken string) (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", fmt.Errorf("handoff: generate code: %w", err)
	}
	code := hex.EncodeToString(secret)
	key := handoffCodePrefix + code
	if s.rdb != nil {
		if err := s.rdb.Set(ctx, key, accessToken, handoffCodeTTL).Err(); err != nil {
			return "", fmt.Errorf("handoff: store code: %w", err)
		}
		return code, nil
	}

	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	// Opportunistically prune expired entries so abandoned (never-redeemed) codes
	// don't accumulate unbounded in the in-memory fallback. Redeem only deletes
	// the specific key it is asked for, so without this sweep the map would grow
	// for the lifetime of the process. Given the 60s TTL the map stays small.
	s.pruneExpiredLocked(now)
	s.fallback[key] = fallbackEntry{
		token:     accessToken,
		expiresAt: now.Add(handoffCodeTTL),
	}
	return code, nil
}

// pruneExpiredLocked deletes expired fallback entries. Caller must hold s.mu.
func (s *HandoffCodeStore) pruneExpiredLocked(now time.Time) {
	for k, e := range s.fallback {
		if now.After(e.expiresAt) {
			delete(s.fallback, k)
		}
	}
}

// Redeem atomically retrieves and deletes the handoff code, returning the stored
// access token. Returns an empty string when the code is not found or already used.
func (s *HandoffCodeStore) Redeem(ctx context.Context, code string) (string, error) {
	key := handoffCodePrefix + code
	if s.rdb != nil {
		val, err := s.rdb.GetDel(ctx, key).Result()
		if err != nil {
			if errors.Is(err, redis.Nil) {
				return "", nil
			}
			return "", fmt.Errorf("handoff: redeem code: %w", err)
		}
		return val, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	entry, exists := s.fallback[key]
	if !exists {
		return "", nil
	}
	delete(s.fallback, key)
	if time.Now().After(entry.expiresAt) {
		return "", nil
	}
	return entry.token, nil
}

// TTL returns the validity window for handoff codes.
func HandoffCodeTTL() time.Duration {
	return handoffCodeTTL
}
