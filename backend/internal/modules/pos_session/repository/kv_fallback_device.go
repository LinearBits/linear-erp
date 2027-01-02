package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func (s *Store) pgCurrentDeviceEpoch(ctx context.Context, deviceID string) (uint64, error) {
	raw, ok, err := pgKVGet(ctx, s.Db, s.deviceEpochKey(deviceID))
	if err != nil || !ok {
		return 0, err
	}
	var payload struct {
		N uint64 `json:"n"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		//nolint:nilerr // intentional fallback/not-found return
		return 0, nil
	}
	return payload.N, nil
}

func (s *Store) pgBumpDeviceEpoch(ctx context.Context, deviceID string) error {
	_, err := pgKVCountInWindow(ctx, s.Db, s.deviceEpochKey(deviceID), 3650*24*time.Hour)
	return err
}

func (s *Store) pgTrackDeviceSession(ctx context.Context, deviceID, tokenID string, expiresAt time.Time) error {
	ttl := time.Until(expiresAt) + time.Minute
	if ttl <= 0 {
		ttl = time.Minute
	}
	key := fmt.Sprintf("pos:devsess:%s:%s", deviceID, tokenID)
	payload, _ := json.Marshal(map[string]any{"device_id": deviceID, "token_id": tokenID, "exp": expiresAt.Unix()})
	return pgKVSet(ctx, s.Db, key, payload, ttl)
}

func (s *Store) pgRevokeDeviceSessions(ctx context.Context, deviceID string) error {
	if s.Db == nil || deviceID == "" {
		return nil
	}
	bctx := kvCtx(ctx)
	prefix := fmt.Sprintf("pos:devsess:%s:%%", deviceID)
	rows, err := s.Db.Query(bctx, `
		SELECT key, value, expires_at FROM pos_ephemeral_kv
		 WHERE key LIKE $1 AND expires_at > NOW()`, prefix)
	if err != nil {
		return fmt.Errorf("pos: list device sessions: %w", err)
	}
	defer rows.Close()
	type sess struct {
		key, tokenID string
		exp          time.Time
	}
	var live []sess
	for rows.Next() {
		var key string
		var raw []byte
		var exp time.Time
		if err := rows.Scan(&key, &raw, &exp); err != nil {
			return err
		}
		var doc struct {
			TokenID string `json:"token_id"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return fmt.Errorf("pos: read device session: %w", err)
		}
		if strings.TrimSpace(doc.TokenID) != "" {
			live = append(live, sess{key: key, tokenID: doc.TokenID, exp: exp})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	keysToDelete := make([]string, 0, len(live))
	for _, it := range live {
		keysToDelete = append(keysToDelete, it.key)
		ttl := time.Until(it.exp) + time.Second
		if ttl > 0 {
			if err := pgKVSet(bctx, s.Db, jwtRevokedKeyPrefix+it.tokenID, []byte(`{"revoked":true}`), ttl); err != nil {
				return fmt.Errorf("pos: revoke device session: %w", err)
			}
		}
	}
	if len(keysToDelete) > 0 {
		if _, err := pgKVDelete(bctx, s.Db, keysToDelete...); err != nil {
			return fmt.Errorf("pos: clear device sessions: %w", err)
		}
	}
	return nil
}

// RevokeToken blocklists a JWT ID until ttl in Redis or Postgres fallback.
func (s *Store) RevokeToken(ctx context.Context, tokenID string, ttl time.Duration) error {
	if tokenID == "" || ttl <= 0 {
		return nil
	}
	if s.Rdb != nil {
		return s.Rdb.Set(ctx, jwtRevokedKeyPrefix+tokenID, "1", ttl).Err()
	}
	if s.Db != nil {
		return pgKVSet(ctx, s.Db, jwtRevokedKeyPrefix+tokenID, []byte(`{"revoked":true}`), ttl)
	}
	return nil
}

func (s *Store) pgClaimSessionRefresh(ctx context.Context, tokenID, claim string, ttl time.Duration) (bool, error) {
	payload, _ := json.Marshal(map[string]string{"claim": claim})
	return pgKVSetNX(ctx, s.Db, jwtRevokedKeyPrefix+tokenID, payload, ttl)
}

func (s *Store) pgReleaseSessionRefresh(ctx context.Context, tokenID, claim string) error {
	raw, ok, err := pgKVGet(ctx, s.Db, jwtRevokedKeyPrefix+tokenID)
	if err != nil || !ok {
		return err
	}
	var doc struct {
		Claim string `json:"claim"`
	}
	if json.Unmarshal(raw, &doc) == nil && doc.Claim == claim {
		_, err = pgKVDelete(ctx, s.Db, jwtRevokedKeyPrefix+tokenID)
		return err
	}
	return nil
}
