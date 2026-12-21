package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// PINLocks returns when the PIN lockout of each locked account ends.
func (s *Store) PINLocks(ctx context.Context, tenantID string, userIDs []string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	if len(userIDs) == 0 {
		return out, nil
	}
	if s.Rdb == nil {
		if s.Db == nil {
			return out, nil
		}
		return s.pgPINLocks(ctx, tenantID, userIDs)
	}
	pipe := s.Rdb.Pipeline()
	ttls := make(map[string]*redis.DurationCmd, len(userIDs))
	for _, id := range userIDs {
		ttls[id] = pipe.PTTL(ctx, s.LockoutKey(tenantID, id))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("pos: read pin lockouts: %w", err)
	}
	now := time.Now().UTC()
	for id, ttl := range ttls {
		// A missing key reports a negative duration.
		if left := ttl.Val(); left > 0 {
			out[id] = now.Add(left)
		}
	}
	return out, nil
}

func (s *Store) pgPINLocks(ctx context.Context, tenantID string, userIDs []string) (map[string]time.Time, error) {
	byKey := make(map[string]string, len(userIDs))
	keys := make([]string, 0, len(userIDs))
	for _, id := range userIDs {
		key := s.LockoutKey(tenantID, id)
		byKey[key] = id
		keys = append(keys, key)
	}
	rows, err := s.Db.Query(ctx, `
		SELECT key, expires_at FROM pos_ephemeral_kv
		 WHERE key = ANY($1::text[]) AND expires_at > NOW()`, keys)
	if err != nil {
		return nil, fmt.Errorf("pos: read pin lockouts: %w", err)
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var key string
		var until time.Time
		if err := rows.Scan(&key, &until); err != nil {
			return nil, fmt.Errorf("pos: read pin lockouts: %w", err)
		}
		out[byKey[key]] = until.UTC()
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pos: read pin lockouts: %w", err)
	}
	return out, nil
}

// ClearPINLock ends the account's lockout and forgets its failed attempts and
// earlier lockouts, so the next mistake starts at the shortest one again.
func (s *Store) ClearPINLock(ctx context.Context, tenantID, userID string) error {
	keys := []string{s.LockoutKey(tenantID, userID), s.AttemptsKey(tenantID, userID), s.LockoutsKey(tenantID, userID)}
	if s.Rdb == nil {
		_, err := pgKVDelete(ctx, s.Db, keys...)
		return err
	}
	if err := s.Rdb.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("pos: clear pin lockout: %w", err)
	}
	return nil
}
