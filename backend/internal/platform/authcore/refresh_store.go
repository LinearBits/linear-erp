package authcore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	refreshKeyPrefix          = "refresh:"
	refreshSuccessorPrefix    = "refresh_successor:"
	refreshFamilyPrefix       = "refresh_family:"
	refreshFamilyRevokedKey   = "refresh_family_revoked:"
	refreshUserFamiliesPrefix = "refresh_user_families:"
	refreshFamilyStartPrefix  = "refresh_family_started:"
)

// ErrRefreshTokenUsed is returned by Claim for a token that was already
// rotated.
var ErrRefreshTokenUsed = errors.New("refresh token already used")

// RefreshTokenRecord holds stored metadata for a refresh token.
type RefreshTokenRecord struct {
	FamilyID string
	UserID   string
	TenantID string
	// CompanyID is the company the session works in (the last switch), so a
	// refresh keeps it instead of returning to the landing company.
	CompanyID string
	// FamilyStartedAt is when the login that started this token chain
	// happened; rotation never extends a session past an absolute lifetime.
	FamilyStartedAt time.Time
	ExpiresAt       time.Time
	UsedAt          *time.Time
}

// RefreshTokenStore persists refresh tokens by family for rotation and reuse
// detection. Tokens are stored by hash; only a successor handed to a
// concurrent duplicate request is kept in the clear, for seconds.
type RefreshTokenStore interface {
	// Store saves token (expiring at rec.ExpiresAt) in rec.FamilyID.
	Store(ctx context.Context, token string, rec RefreshTokenRecord) error
	// Get returns the token's record, or nil when it is unknown, expired or
	// its family was revoked.
	Get(ctx context.Context, token string) (*RefreshTokenRecord, error)
	// Claim marks an unused token used. For a used token it returns
	// ErrRefreshTokenUsed and the successor minted from it, if still known.
	Claim(ctx context.Context, token string) (successor string, err error)
	// Release undoes a Claim whose rotation did not finish: the token becomes
	// usable again unless a successor was minted from it. Without it a refresh
	// that fails after its claim (a database error) leaves the token used with
	// no successor, and the client's retry is taken for token reuse.
	Release(ctx context.Context, token string) error
	// SetSuccessor remembers, for ttl, the token minted from parent so a
	// concurrent duplicate refresh receives the same one.
	SetSuccessor(ctx context.Context, parent, successor string, ttl time.Duration) error
	// RevokeFamily ends every token of a family, including ones stored
	// concurrently with the revocation.
	RevokeFamily(ctx context.Context, familyID string) error
	// RevokeUser revokes every family of a user.
	RevokeUser(ctx context.Context, userID string) error
	// FamilyActive reports whether a family can still refresh: not revoked
	// and holding a token that has not expired.
	FamilyActive(ctx context.Context, familyID string) (bool, error)
}

func tokenHash(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(h[:])
}

// RedisRefreshTokenStore implements RefreshTokenStore in Redis.
type RedisRefreshTokenStore struct {
	client *redis.Client
}

// NewRedisRefreshTokenStore returns a RefreshTokenStore backed by Redis.
func NewRedisRefreshTokenStore(client *redis.Client) *RedisRefreshTokenStore {
	if client == nil {
		panic("authcore: NewRedisRefreshTokenStore needs a Redis client")
	}
	return &RedisRefreshTokenStore{client: client}
}

func (s *RedisRefreshTokenStore) Store(ctx context.Context, token string, rec RefreshTokenRecord) error {
	if time.Until(rec.ExpiresAt) <= 0 {
		return errors.New("refresh token expiry must be in the future")
	}
	revoked, err := s.client.Exists(ctx, refreshFamilyRevokedKey+rec.FamilyID).Result()
	if err != nil {
		return err
	}
	if revoked > 0 {
		return ErrInvalidToken
	}
	started, err := s.familyStartedAt(ctx, rec.FamilyID)
	if err != nil {
		return err
	}
	rec = boundToFamilyLifetime(rec, started)
	ttl := time.Until(rec.ExpiresAt)
	if ttl <= 0 {
		return ErrInvalidToken
	}
	th := tokenHash(token)
	pipe := s.client.TxPipeline()
	pipe.SetNX(ctx, refreshFamilyStartPrefix+rec.FamilyID, rec.FamilyStartedAt.Unix(),
		time.Until(rec.FamilyStartedAt.Add(RefreshSessionMaxLifetime)))
	pipe.HSet(ctx, refreshKeyPrefix+th,
		"family_id", rec.FamilyID,
		"user_id", rec.UserID,
		"tenant_id", rec.TenantID,
		"company_id", rec.CompanyID,
		"family_started_at", rec.FamilyStartedAt.Unix(),
		"expires_at", rec.ExpiresAt.Unix(),
		"used_at", 0,
	)
	pipe.Expire(ctx, refreshKeyPrefix+th, ttl)
	pipe.SAdd(ctx, refreshFamilyPrefix+rec.FamilyID, th)
	pipe.Expire(ctx, refreshFamilyPrefix+rec.FamilyID, ttl)
	pipe.SAdd(ctx, refreshUserFamiliesPrefix+rec.UserID, rec.FamilyID)
	// The index covers every session of the user, so it must outlive the
	// longest one, not follow the token being stored.
	pipe.Expire(ctx, refreshUserFamiliesPrefix+rec.UserID, RefreshSessionMaxLifetime)
	_, err = pipe.Exec(ctx)
	return err
}

func (s *RedisRefreshTokenStore) Get(ctx context.Context, token string) (*RefreshTokenRecord, error) {
	m, err := s.client.HGetAll(ctx, refreshKeyPrefix+tokenHash(token)).Result()
	if err != nil {
		return nil, err
	}
	if len(m) == 0 {
		return nil, nil
	}
	revoked, err := s.client.Exists(ctx, refreshFamilyRevokedKey+m["family_id"]).Result()
	if err != nil {
		return nil, err
	}
	if revoked > 0 {
		return nil, nil
	}
	rec := &RefreshTokenRecord{
		FamilyID:        m["family_id"],
		UserID:          m["user_id"],
		TenantID:        m["tenant_id"],
		CompanyID:       m["company_id"],
		FamilyStartedAt: unixField(m["family_started_at"]),
		ExpiresAt:       unixField(m["expires_at"]),
	}
	if !time.Now().Before(rec.ExpiresAt) {
		return nil, nil
	}
	if used := unixField(m["used_at"]); !used.IsZero() {
		rec.UsedAt = &used
	}
	return rec, nil
}

// claimScript marks used_at when the token is unused. Returns 1 when claimed,
// 0 when the token is missing, -1 when it was already used.
const claimScript = `
if redis.call('EXISTS', KEYS[1]) == 0 then return 0 end
local usedAt = redis.call('HGET', KEYS[1], 'used_at')
if usedAt and usedAt ~= '' and usedAt ~= '0' then return -1 end
redis.call('HSET', KEYS[1], 'used_at', ARGV[1])
return 1
`

func (s *RedisRefreshTokenStore) Claim(ctx context.Context, token string) (string, error) {
	th := tokenHash(token)
	res, err := s.client.Eval(ctx, claimScript, []string{refreshKeyPrefix + th}, time.Now().Unix()).Int()
	if err != nil {
		return "", err
	}
	switch res {
	case 1:
		return "", nil
	case -1:
		successor, err := s.client.Get(ctx, refreshSuccessorPrefix+th).Result()
		if err != nil && !errors.Is(err, redis.Nil) {
			return "", err
		}
		return successor, ErrRefreshTokenUsed
	default:
		return "", ErrInvalidToken
	}
}

// releaseScript clears used_at of a token (KEYS[1]) that exists and has no
// successor (KEYS[2]).
const releaseScript = `
if redis.call('EXISTS', KEYS[2]) == 1 then return 0 end
if redis.call('EXISTS', KEYS[1]) == 0 then return 0 end
redis.call('HSET', KEYS[1], 'used_at', 0)
return 1
`

func (s *RedisRefreshTokenStore) Release(ctx context.Context, token string) error {
	th := tokenHash(token)
	return s.client.Eval(ctx, releaseScript, []string{refreshKeyPrefix + th, refreshSuccessorPrefix + th}).Err()
}

func (s *RedisRefreshTokenStore) SetSuccessor(ctx context.Context, parent, successor string, ttl time.Duration) error {
	return s.client.Set(ctx, refreshSuccessorPrefix+tokenHash(parent), successor, ttl).Err()
}

func (s *RedisRefreshTokenStore) RevokeFamily(ctx context.Context, familyID string) error {
	// The marker makes Get and Store refuse the family at once, so a token
	// rotated in concurrently with this revocation cannot survive it.
	if err := s.client.Set(ctx, refreshFamilyRevokedKey+familyID, 1, RefreshSessionMaxLifetime).Err(); err != nil {
		return err
	}
	members, err := s.client.SMembers(ctx, refreshFamilyPrefix+familyID).Result()
	if err != nil {
		return err
	}
	pipe := s.client.Pipeline()
	for _, th := range members {
		pipe.Del(ctx, refreshKeyPrefix+th, refreshSuccessorPrefix+th)
	}
	pipe.Del(ctx, refreshFamilyPrefix+familyID)
	_, err = pipe.Exec(ctx)
	return err
}

func (s *RedisRefreshTokenStore) FamilyActive(ctx context.Context, familyID string) (bool, error) {
	if familyID == "" {
		return false, nil
	}
	pipe := s.client.Pipeline()
	revoked := pipe.Exists(ctx, refreshFamilyRevokedKey+familyID)
	members := pipe.Exists(ctx, refreshFamilyPrefix+familyID)
	if _, err := pipe.Exec(ctx); err != nil {
		return false, err
	}
	// The family set expires with its newest token.
	return revoked.Val() == 0 && members.Val() > 0, nil
}

func (s *RedisRefreshTokenStore) RevokeUser(ctx context.Context, userID string) error {
	if userID == "" {
		return nil
	}
	familyIDs, err := s.client.SMembers(ctx, refreshUserFamiliesPrefix+userID).Result()
	if err != nil {
		return err
	}
	for _, familyID := range familyIDs {
		if err := s.RevokeFamily(ctx, familyID); err != nil {
			return err
		}
	}
	if len(familyIDs) == 0 {
		return nil
	}
	// Remove only the families revoked here: a DEL would also drop a family
	// a concurrent sign-in added in between, which a later "sign out
	// everywhere" or password change would then never revoke.
	members := make([]any, len(familyIDs))
	for i, id := range familyIDs {
		members[i] = id
	}
	return s.client.SRem(ctx, refreshUserFamiliesPrefix+userID, members...).Err()
}

func unixField(v string) time.Time {
	n, _ := strconv.ParseInt(v, 10, 64)
	if n <= 0 {
		return time.Time{}
	}
	return time.Unix(n, 0)
}

// RefreshSessionMaxLifetime is the absolute lifetime of a session: rotation
// never extends a token family past it, so a revoked-family marker kept this
// long outlives every token of the family.
const RefreshSessionMaxLifetime = 30 * 24 * time.Hour

// MemoryRefreshTokenStore implements RefreshTokenStore in process, for local
// development and tests without Redis. Staging and production require Redis.
type MemoryRefreshTokenStore struct {
	mu         sync.Mutex
	tokens     map[string]*RefreshTokenRecord
	successors map[string]memorySuccessor
	families   map[string]map[string]struct{}
	revoked    map[string]struct{}
	users      map[string]map[string]struct{}
}

type memorySuccessor struct {
	token   string
	expires time.Time
}

// NewMemoryRefreshTokenStore returns an empty in-process store.
func NewMemoryRefreshTokenStore() *MemoryRefreshTokenStore {
	return &MemoryRefreshTokenStore{
		tokens:     map[string]*RefreshTokenRecord{},
		successors: map[string]memorySuccessor{},
		families:   map[string]map[string]struct{}{},
		revoked:    map[string]struct{}{},
		users:      map[string]map[string]struct{}{},
	}
}

func (s *MemoryRefreshTokenStore) Store(_ context.Context, token string, rec RefreshTokenRecord) error {
	if !time.Now().Before(rec.ExpiresAt) {
		return errors.New("refresh token expiry must be in the future")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, revoked := s.revoked[rec.FamilyID]; revoked {
		return ErrInvalidToken
	}
	rec = boundToFamilyLifetime(rec, s.familyStartedAtLocked(rec.FamilyID))
	if !time.Now().Before(rec.ExpiresAt) {
		return ErrInvalidToken
	}
	th := tokenHash(token)
	stored := rec
	stored.UsedAt = nil
	s.tokens[th] = &stored
	addToSet(s.families, rec.FamilyID, th)
	addToSet(s.users, rec.UserID, rec.FamilyID)
	return nil
}

func (s *MemoryRefreshTokenStore) Get(_ context.Context, token string) (*RefreshTokenRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.tokens[tokenHash(token)]
	if !ok || !time.Now().Before(rec.ExpiresAt) {
		return nil, nil
	}
	if _, revoked := s.revoked[rec.FamilyID]; revoked {
		return nil, nil
	}
	out := *rec
	return &out, nil
}

func (s *MemoryRefreshTokenStore) Claim(_ context.Context, token string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	th := tokenHash(token)
	rec, ok := s.tokens[th]
	if !ok {
		return "", ErrInvalidToken
	}
	if rec.UsedAt != nil {
		if succ, ok := s.successors[th]; ok && time.Now().Before(succ.expires) {
			return succ.token, ErrRefreshTokenUsed
		}
		return "", ErrRefreshTokenUsed
	}
	now := time.Now()
	rec.UsedAt = &now
	return "", nil
}

func (s *MemoryRefreshTokenStore) Release(_ context.Context, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	th := tokenHash(token)
	if _, minted := s.successors[th]; minted {
		return nil
	}
	if rec, ok := s.tokens[th]; ok {
		rec.UsedAt = nil
	}
	return nil
}

func (s *MemoryRefreshTokenStore) FamilyActive(_ context.Context, familyID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, revoked := s.revoked[familyID]; revoked {
		return false, nil
	}
	now := time.Now()
	for th := range s.families[familyID] {
		if rec, ok := s.tokens[th]; ok && now.Before(rec.ExpiresAt) {
			return true, nil
		}
	}
	return false, nil
}

func (s *MemoryRefreshTokenStore) SetSuccessor(_ context.Context, parent, successor string, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.successors[tokenHash(parent)] = memorySuccessor{token: successor, expires: time.Now().Add(ttl)}
	return nil
}

func (s *MemoryRefreshTokenStore) RevokeFamily(_ context.Context, familyID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revoked[familyID] = struct{}{}
	for th := range s.families[familyID] {
		delete(s.tokens, th)
		delete(s.successors, th)
	}
	delete(s.families, familyID)
	return nil
}

func (s *MemoryRefreshTokenStore) RevokeUser(ctx context.Context, userID string) error {
	s.mu.Lock()
	families := s.users[userID]
	delete(s.users, userID)
	s.mu.Unlock()
	for familyID := range families {
		if err := s.RevokeFamily(ctx, familyID); err != nil {
			return err
		}
	}
	return nil
}

func addToSet(m map[string]map[string]struct{}, key, member string) {
	if m[key] == nil {
		m[key] = map[string]struct{}{}
	}
	m[key][member] = struct{}{}
}
