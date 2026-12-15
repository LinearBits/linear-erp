package authcore

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// boundToFamilyLifetime keeps a token in the sign-in that started its family:
// a token minted into a running family (a company or role switch, a handoff)
// inherits the family's start, so it cannot restart the absolute lifetime,
// and never expires past it.
func boundToFamilyLifetime(rec RefreshTokenRecord, familyStarted time.Time) RefreshTokenRecord {
	if !familyStarted.IsZero() && (rec.FamilyStartedAt.IsZero() || familyStarted.Before(rec.FamilyStartedAt)) {
		rec.FamilyStartedAt = familyStarted
	}
	if !rec.FamilyStartedAt.IsZero() {
		if limit := rec.FamilyStartedAt.Add(RefreshSessionMaxLifetime); limit.Before(rec.ExpiresAt) {
			rec.ExpiresAt = limit
		}
	}
	return rec
}

// familyStartedAt returns when the family's sign-in happened, or zero for a
// family not seen before. Families stored before the start key existed are
// read from their tokens.
func (s *RedisRefreshTokenStore) familyStartedAt(ctx context.Context, familyID string) (time.Time, error) {
	v, err := s.client.Get(ctx, refreshFamilyStartPrefix+familyID).Result()
	if err == nil {
		return unixField(v), nil
	}
	if !errors.Is(err, redis.Nil) {
		return time.Time{}, err
	}
	members, err := s.client.SMembers(ctx, refreshFamilyPrefix+familyID).Result()
	if err != nil || len(members) == 0 {
		return time.Time{}, err
	}
	pipe := s.client.Pipeline()
	cmds := make([]*redis.StringCmd, len(members))
	for i, th := range members {
		cmds[i] = pipe.HGet(ctx, refreshKeyPrefix+th, "family_started_at")
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return time.Time{}, err
	}
	var earliest time.Time
	for _, cmd := range cmds {
		if t := unixField(cmd.Val()); !t.IsZero() && (earliest.IsZero() || t.Before(earliest)) {
			earliest = t
		}
	}
	return earliest, nil
}

// familyStartedAtLocked is familyStartedAt for the in-process store; the
// caller holds s.mu.
func (s *MemoryRefreshTokenStore) familyStartedAtLocked(familyID string) time.Time {
	var earliest time.Time
	for th := range s.families[familyID] {
		if rec, ok := s.tokens[th]; ok && !rec.FamilyStartedAt.IsZero() &&
			(earliest.IsZero() || rec.FamilyStartedAt.Before(earliest)) {
			earliest = rec.FamilyStartedAt
		}
	}
	return earliest
}
