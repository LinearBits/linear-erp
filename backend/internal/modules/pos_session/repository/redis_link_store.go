package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	platformdb "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type RedisLinkStore struct {
	rdb *redis.Client
	db  platformdb.Pool
}

func NewRedisLinkStore(rdb *redis.Client) *RedisLinkStore {
	return &RedisLinkStore{rdb: rdb}
}

// NewRedisLinkStoreWithDB returns a link store that uses Redis when configured
// and falls back to Postgres (`pos_ephemeral_kv`) when Redis is nil.
func NewRedisLinkStoreWithDB(rdb *redis.Client, db platformdb.Pool) *RedisLinkStore {
	return &RedisLinkStore{rdb: rdb, db: db}
}

// ── Key helpers ──────────────────────────────────────────────────────

func linkTokenKey(token string) string      { return "pos:link:token:" + token }
func linkNumericKey(code string) string     { return "pos:link:numeric:" + code }
func linkIDKey(linkID string) string        { return "pos:link:id:" + linkID }
func linkRateGenKey(tenantID string) string { return "pos:link:rate:gen:" + tenantID }
func linkRateClaimKey(ip string) string     { return "pos:link:rate:claim:" + ip }

const linkRateGlobalClaimKey = "pos:link:rate:claim:global"

// ── Store operations ─────────────────────────────────────────────────

// ErrNumericCodeInUse means another live link holds the numeric code: the
// caller draws a new one. Numeric codes share one key space across tenants.
var ErrNumericCodeInUse = errors.New("numeric pairing code in use")

// ErrLinkAlreadyClaimed means the link was already claimed before it could be
// revoked.
var ErrLinkAlreadyClaimed = errors.New("pairing link already claimed")

func (ls *RedisLinkStore) Put(ctx context.Context, link *types.PendingLink, ttl time.Duration) error {
	if ls.rdb == nil {
		if ls.db != nil {
			return ls.pgPut(ctx, link, ttl)
		}
		return apperr.ServiceUnavailable("POS session backend offline")
	}
	data, err := json.Marshal(link)
	if err != nil {
		return fmt.Errorf("marshal pending link: %w", err)
	}

	// The numeric code is claimed first and only if free: a plain SET let a
	// second tenant's link overwrite a live code and pair to its register.
	if link.NumericCode != "" {
		claimed, err := ls.rdb.SetNX(ctx, linkNumericKey(link.NumericCode), data, ttl).Result()
		if err != nil {
			return err
		}
		if !claimed {
			return ErrNumericCodeInUse
		}
	}
	pipe := ls.rdb.Pipeline()
	pipe.Set(ctx, linkTokenKey(link.PairingToken), data, ttl)
	pipe.Set(ctx, linkIDKey(link.LinkID), data, ttl)
	_, err = pipe.Exec(ctx)
	return err
}

var claimAtomicScript = redis.NewScript(`
local data = redis.call('GET', KEYS[1])
if not data then
	return "not_found"
end

local link = cjson.decode(data)
if link.claimed then
	return "already_claimed"
end

-- Check claim attempts
link.claim_attempts = (link.claim_attempts or 0) + 1
if link.claim_attempts > tonumber(ARGV[1]) then
	-- Too many attempts: delete all keys and return error.
	redis.call('DEL', KEYS[1])
	if KEYS[2] ~= "" then redis.call('DEL', KEYS[2]) end
	if KEYS[3] ~= "" then redis.call('DEL', KEYS[3]) end
	return "max_attempts"
end

-- Mark as claimed.
link.claimed = true
link.claimed_at = ARGV[2]
link.claimed_by = ""

local ttl = redis.call('PTTL', KEYS[1])
if ttl <= 0 then return "not_found" end

pcall(function() cjson.encode_empty_table_as_object(true) end)

local updated = cjson.encode(link)
redis.call('SET', KEYS[1], updated, 'PX', ttl)
if KEYS[2] ~= "" then redis.call('SET', KEYS[2], updated, 'PX', ttl) end
if KEYS[3] ~= "" then redis.call('SET', KEYS[3], updated, 'PX', ttl) end

return updated
`)

func (ls *RedisLinkStore) AtomicClaim(ctx context.Context, rawToken string, maxAttempts int) (*types.PendingLink, error) {
	if ls.rdb == nil {
		if ls.db != nil {
			return ls.pgAtomicClaim(ctx, rawToken, maxAttempts)
		}
		return nil, apperr.ServiceUnavailable("POS session backend offline")
	}

	// Determine primary key — could be a full pairing token or a numeric code.
	primaryKey := linkTokenKey(rawToken)
	// Try token key first; if miss, try numeric key.
	exists, err := ls.rdb.Exists(ctx, primaryKey).Result()
	if err != nil {
		return nil, fmt.Errorf("lookup pairing token: %w", err)
	}
	if exists == 0 {
		numKey := linkNumericKey(rawToken)
		numExists, err := ls.rdb.Exists(ctx, numKey).Result()
		if err != nil {
			return nil, fmt.Errorf("lookup pairing code: %w", err)
		}
		if numExists == 0 {
			return nil, apperr.Unauthorized("invalid or expired pairing token")
		}
		primaryKey = numKey
	}

	// Load the link to discover all its keys.
	raw, err := ls.rdb.Get(ctx, primaryKey).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, apperr.Unauthorized("invalid or expired pairing token")
	}
	if err != nil {
		return nil, fmt.Errorf("load pairing link: %w", err)
	}
	var link types.PendingLink
	if err := json.Unmarshal(raw, &link); err != nil {
		return nil, fmt.Errorf("unmarshal pending link: %w", err)
	}

	// Build the three key references for the Lua script.
	tokenKey := linkTokenKey(link.PairingToken)
	numKey := ""
	if link.NumericCode != "" {
		numKey = linkNumericKey(link.NumericCode)
	}
	idKey := linkIDKey(link.LinkID)

	now := time.Now().UTC().Format(time.RFC3339Nano)
	keys := []string{tokenKey, numKey, idKey}
	result, err := claimAtomicScript.Run(ctx, ls.rdb, keys, maxAttempts, now).Text()
	if err != nil {
		return nil, fmt.Errorf("claim lua script: %w", err)
	}

	switch result {
	case "not_found":
		return nil, apperr.Unauthorized("invalid or expired pairing token")
	case "already_claimed":
		return nil, apperr.Unauthorized("pairing link has already been claimed")
	case "max_attempts":
		return nil, apperr.Unauthorized("pairing link has been retired due to too many attempts")
	default:
		// Success — parse the updated link.
		var claimed types.PendingLink
		if err := json.Unmarshal([]byte(result), &claimed); err != nil {
			return nil, fmt.Errorf("unmarshal claimed link: %w", err)
		}
		return &claimed, nil
	}
}

var restoreClaimScript = redis.NewScript(`
local data = redis.call('GET', KEYS[1])
if not data then return 0 end
local link = cjson.decode(data)
if not link.claimed or link.claimed_at ~= ARGV[1] or (link.claimed_by and link.claimed_by ~= '') then
	return 0
end
local ttl = redis.call('PTTL', KEYS[1])
if ttl <= 0 then return 0 end
link.claimed = false
link.claimed_at = nil
link.claimed_by = nil
local restored = cjson.encode(link)
for _, key in ipairs(KEYS) do
	if key ~= '' then redis.call('SET', key, restored, 'PX', ttl) end
end
return 1
`)

// RestoreClaim releases only the claim represented by link. A later claim or
// completed device binding cannot be reopened by a delayed failure handler.
func (ls *RedisLinkStore) RestoreClaim(ctx context.Context, link *types.PendingLink) error {
	if ls.rdb == nil {
		if ls.db != nil {
			return ls.pgRestoreClaim(ctx, link)
		}
		return apperr.ServiceUnavailable("POS session backend offline")
	}
	if link == nil || link.ClaimedAt == "" {
		return fmt.Errorf("claimed link is required")
	}
	numKey := ""
	if link.NumericCode != "" {
		numKey = linkNumericKey(link.NumericCode)
	}
	return restoreClaimScript.Run(ctx, ls.rdb,
		[]string{linkTokenKey(link.PairingToken), numKey, linkIDKey(link.LinkID)}, link.ClaimedAt).Err()
}

func (ls *RedisLinkStore) UpdateAfterClaim(ctx context.Context, link *types.PendingLink, retention time.Duration) error {
	if ls.rdb == nil {
		if ls.db != nil {
			return ls.pgUpdateAfterClaim(ctx, link, retention)
		}
		return nil
	}
	data, err := json.Marshal(link)
	if err != nil {
		return err
	}
	pipe := ls.rdb.Pipeline()
	pipe.Set(ctx, linkTokenKey(link.PairingToken), data, retention)
	if link.NumericCode != "" {
		pipe.Set(ctx, linkNumericKey(link.NumericCode), data, retention)
	}
	pipe.Set(ctx, linkIDKey(link.LinkID), data, retention)
	_, err = pipe.Exec(ctx)
	return err
}

func (ls *RedisLinkStore) LookupByLinkID(ctx context.Context, linkID string) (*types.PendingLink, error) {
	if ls.rdb == nil {
		if ls.db != nil {
			return ls.pgLookupByLinkID(ctx, linkID)
		}
		return nil, nil
	}
	raw, err := ls.rdb.Get(ctx, linkIDKey(linkID)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, err
	}
	var link types.PendingLink
	if err := json.Unmarshal(raw, &link); err != nil {
		return nil, err
	}
	return &link, nil
}

var revokeUnclaimedScript = redis.NewScript(`
local data = redis.call('GET', KEYS[1])
if not data then
	return "not_found"
end
local ok, link = pcall(cjson.decode, data)
if not ok then
	return "not_found"
end
if ARGV[1] ~= "" and link.tenant_id ~= ARGV[1] then
	return "not_found"
end
if link.claimed then
	return "already_claimed"
end
redis.call('DEL', KEYS[1])
if KEYS[2] ~= "" then redis.call('DEL', KEYS[2]) end
if KEYS[3] ~= "" then
	local ndata = redis.call('GET', KEYS[3])
	if ndata then
		local nok, nlink = pcall(cjson.decode, ndata)
		if nok and nlink.link_id == link.link_id then
			redis.call('DEL', KEYS[3])
		end
	end
end
return "ok"
`)

// RemoveUnclaimedByLinkID atomically deletes a pending link only if it still
// belongs to tenantID (when non-empty) and has not been claimed.
func (ls *RedisLinkStore) RemoveUnclaimedByLinkID(ctx context.Context, tenantID, linkID string) (bool, error) {
	if ls.rdb == nil {
		if ls.db != nil {
			return ls.pgRemoveUnclaimedByLinkID(ctx, tenantID, linkID)
		}
		return false, nil
	}
	link, err := ls.LookupByLinkID(ctx, linkID)
	if err != nil {
		return false, err
	}
	if link == nil || (tenantID != "" && link.TenantID != tenantID) {
		return false, nil
	}
	if link.Claimed {
		return false, ErrLinkAlreadyClaimed
	}
	numKey := ""
	if link.NumericCode != "" {
		numKey = linkNumericKey(link.NumericCode)
	}
	res, err := revokeUnclaimedScript.Run(ctx, ls.rdb, []string{linkIDKey(linkID), linkTokenKey(link.PairingToken), numKey}, tenantID).Text()
	if err != nil {
		return false, err
	}
	switch res {
	case "already_claimed":
		return false, ErrLinkAlreadyClaimed
	case "ok":
		return true, nil
	default:
		return false, nil
	}
}

func (ls *RedisLinkStore) RemoveByLinkID(ctx context.Context, linkID string) (bool, error) {
	if ls.rdb == nil && ls.db == nil {
		return false, nil
	}
	link, err := ls.LookupByLinkID(ctx, linkID)
	if err != nil {
		return false, err
	}
	if link == nil {
		return false, nil
	}
	return ls.RemoveLink(ctx, link)
}

// removeNumericIfOwnedScript deletes a numeric code key only while it still
// holds the given link, so removing one link never frees another's code.
var removeNumericIfOwnedScript = redis.NewScript(`
local data = redis.call('GET', KEYS[1])
if not data then return 0 end
local ok, link = pcall(cjson.decode, data)
if not ok or link.link_id ~= ARGV[1] then return 0 end
return redis.call('DEL', KEYS[1])
`)

func (ls *RedisLinkStore) RemoveLink(ctx context.Context, link *types.PendingLink) (bool, error) {
	if ls.rdb == nil {
		if ls.db != nil {
			return ls.pgRemoveLink(ctx, link)
		}
		return false, nil
	}
	deleted, err := ls.rdb.Del(ctx, linkTokenKey(link.PairingToken), linkIDKey(link.LinkID)).Result()
	if err != nil {
		return deleted > 0, err
	}
	if link.NumericCode != "" {
		n, err := removeNumericIfOwnedScript.Run(ctx, ls.rdb, []string{linkNumericKey(link.NumericCode)}, link.LinkID).Int64()
		if err != nil {
			return deleted > 0, err
		}
		deleted += n
	}
	return deleted > 0, nil
}

// ── Rate limiting ────────────────────────────────────────────────────

func (ls *RedisLinkStore) CheckGenerateRateLimit(ctx context.Context, tenantID string, limit int) error {
	var (
		count int64
		err   error
	)
	if ls.rdb != nil {
		count, err = countInWindow(ctx, ls.rdb, linkRateGenKey(tenantID), time.Hour)
	} else if ls.db != nil {
		count, err = pgKVCountInWindow(ctx, ls.db, linkRateGenKey(tenantID), time.Hour)
	} else {
		return nil
	}
	if err != nil {
		// Fail CLOSED: this is a security-critical limiter guarding pairing-code
		// generation. A Redis outage must not silently disable it.
		return apperr.ServiceUnavailable("pairing rate limiter unavailable, try again shortly")
	}
	if count > int64(limit) {
		return apperr.Domain(apperr.CodeValidation,
			"too many pairing codes generated — please wait before creating more",
			429)
	}
	return nil
}

// CheckGlobalClaimRateLimit bounds claim attempts across every IP and tenant
// before a code is looked up, so a distributed attacker cannot brute-force
// live pairing codes by spreading guesses under the per-IP limit.
func (ls *RedisLinkStore) CheckGlobalClaimRateLimit(ctx context.Context, limit int) error {
	var (
		count int64
		err   error
	)
	if ls.rdb != nil {
		count, err = countInWindow(ctx, ls.rdb, linkRateGlobalClaimKey, time.Minute)
	} else if ls.db != nil {
		count, err = pgKVCountInWindow(ctx, ls.db, linkRateGlobalClaimKey, time.Minute)
	} else {
		return apperr.ServiceUnavailable("POS session backend offline")
	}
	if err != nil {
		return apperr.ServiceUnavailable("pairing rate limiter unavailable, try again shortly")
	}
	if count > int64(limit) {
		return apperr.Domain(apperr.CodeValidation,
			"too many pairing attempts — please wait before trying again",
			429)
	}
	return nil
}

func (ls *RedisLinkStore) CheckClaimRateLimit(ctx context.Context, ip string, limit int) error {
	var (
		count int64
		err   error
	)
	if ls.rdb != nil {
		count, err = countInWindow(ctx, ls.rdb, linkRateClaimKey(strings.TrimSpace(ip)), time.Minute)
	} else if ls.db != nil {
		count, err = pgKVCountInWindow(ctx, ls.db, linkRateClaimKey(strings.TrimSpace(ip)), time.Minute)
	} else {
		return nil
	}
	if err != nil {
		// Fail CLOSED: per-IP pairing-claim brute-force guard.
		return apperr.ServiceUnavailable("pairing rate limiter unavailable, try again shortly")
	}
	if count > int64(limit) {
		return apperr.Domain(apperr.CodeValidation,
			"too many pairing attempts — please wait before trying again",
			429)
	}
	return nil
}
