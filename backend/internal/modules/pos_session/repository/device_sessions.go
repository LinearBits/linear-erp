package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// jwtRevokedKeyPrefix is the JWT validator's revocation key space: a token
// whose JWT id is listed there is refused until it expires.
const jwtRevokedKeyPrefix = "jwt:revoked:"

func deviceSessionsKey(deviceID string) string { return "pos:device_sessions:" + deviceID }

var trackDeviceSessionScript = redis.NewScript(`
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[1])
redis.call('ZADD', KEYS[1], ARGV[2], ARGV[3])
local last = redis.call('ZRANGE', KEYS[1], -1, -1, 'WITHSCORES')
redis.call('EXPIREAT', KEYS[1], math.floor(tonumber(last[2])) + 1)
return 1
`)

// TrackDeviceSession records a cashier session token issued at a till (its
// JWT id and expiry) so RevokeDeviceSessions can end it when the till is
// unbound. Cashier session tokens carry no device epoch of their own.
func (s *Store) TrackDeviceSession(ctx context.Context, deviceID, tokenID string, expiresAt time.Time) error {
	if deviceID == "" || tokenID == "" {
		return fmt.Errorf("pos: device session needs a device and a token id")
	}
	if s.Rdb == nil {
		if s.Db != nil {
			return s.pgTrackDeviceSession(ctx, deviceID, tokenID, expiresAt)
		}
		return errors.New("pos: device session store unavailable")
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	exp := strconv.FormatInt(expiresAt.Unix(), 10)
	if err := trackDeviceSessionScript.Run(ctx, s.Rdb, []string{deviceSessionsKey(deviceID)}, now, exp, tokenID).Err(); err != nil {
		return fmt.Errorf("pos: track device session: %w", err)
	}
	return nil
}

// RevokeDeviceSessions revokes every unexpired cashier session token issued at
// the till until its own expiry and forgets them.
func (s *Store) RevokeDeviceSessions(ctx context.Context, deviceID string) error {
	if deviceID == "" {
		return nil
	}
	if s.Rdb == nil {
		if s.Db != nil {
			return s.pgRevokeDeviceSessions(ctx, deviceID)
		}
		return nil
	}
	key := deviceSessionsKey(deviceID)
	now := time.Now()
	live, err := s.Rdb.ZRangeByScoreWithScores(ctx, key, &redis.ZRangeBy{
		Min: "(" + strconv.FormatInt(now.Unix(), 10), Max: "+inf",
	}).Result()
	if err != nil {
		return fmt.Errorf("pos: list device sessions: %w", err)
	}
	pipe := s.Rdb.Pipeline()
	for _, z := range live {
		tokenID, _ := z.Member.(string)
		remaining := time.Unix(int64(z.Score), 0).Sub(now) + time.Second
		if tokenID == "" || remaining <= 0 {
			continue
		}
		pipe.Set(ctx, jwtRevokedKeyPrefix+tokenID, "1", remaining)
	}
	pipe.Del(ctx, key)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("pos: revoke device sessions: %w", err)
	}
	return nil
}
