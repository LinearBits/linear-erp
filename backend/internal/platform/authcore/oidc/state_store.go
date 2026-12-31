package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const oidcStateKeyPrefix = "auth:oidc:state:"

// PendingState is an in-flight OIDC authorization attempt stored until callback.
type PendingState struct {
	RedirectURI     string    `json:"redirect_uri"`
	TenantWorkspace string    `json:"tenant_workspace,omitempty"`
	Issuer          string    `json:"issuer,omitempty"`
	ClientID        string    `json:"client_id,omitempty"`
	Nonce           string    `json:"nonce"`
	ExpiresAt       time.Time `json:"expires_at"`
}

// StateStore persists pending OIDC login states across server restarts and
// horizontally scaled API instances.
type StateStore interface {
	Put(ctx context.Context, state string, pending PendingState, ttl time.Duration) error
	Consume(ctx context.Context, state string) (PendingState, bool, error)
}

// RedisStateStore stores pending OIDC states as single-use expiring keys in Redis.
type RedisStateStore struct {
	rdb *redis.Client
}

// NewRedisStateStore returns a Redis-backed StateStore, or nil when rdb is nil
// (local development and unit tests without Redis fall back to in-process state).
func NewRedisStateStore(rdb *redis.Client) StateStore {
	if rdb == nil {
		return nil
	}
	return &RedisStateStore{rdb: rdb}
}

func (s *RedisStateStore) Put(ctx context.Context, state string, pending PendingState, ttl time.Duration) error {
	raw, err := json.Marshal(pending)
	if err != nil {
		return fmt.Errorf("oidc state: marshal: %w", err)
	}
	if err := s.rdb.Set(ctx, oidcStateKeyPrefix+state, raw, ttl).Err(); err != nil {
		return fmt.Errorf("oidc state: redis set: %w", err)
	}
	return nil
}

func (s *RedisStateStore) Consume(ctx context.Context, state string) (PendingState, bool, error) {
	raw, err := s.rdb.GetDel(ctx, oidcStateKeyPrefix+state).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return PendingState{}, false, nil
		}
		return PendingState{}, false, fmt.Errorf("oidc state: redis getdel: %w", err)
	}
	var pending PendingState
	if err := json.Unmarshal(raw, &pending); err != nil {
		return PendingState{}, false, fmt.Errorf("oidc state: unmarshal: %w", err)
	}
	if time.Now().After(pending.ExpiresAt) {
		return PendingState{}, false, nil
	}
	return pending, true, nil
}
