package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	platformdb "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Postgres fallback helpers over `pos_ephemeral_kv` used when Redis is not
// configured (e.g. single-instance embedded deployments). `pos_ephemeral_kv`
// holds ephemeral pairing tokens, rate-limit windows, device epochs, and
// revoked JWT IDs keyed by namespaced keys (no tenant RLS).

func kvCtx(ctx context.Context) context.Context {
	return ctx
}

func pgKVGet(ctx context.Context, db platformdb.Pool, key string) ([]byte, bool, error) {
	if db == nil {
		return nil, false, apperr.ServiceUnavailable("POS session backend offline")
	}
	var raw []byte
	err := db.QueryRow(kvCtx(ctx), `
		SELECT value FROM pos_ephemeral_kv
		 WHERE key = $1 AND expires_at > NOW()`, key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return raw, true, nil
}

func pgKVSet(ctx context.Context, db platformdb.Pool, key string, value []byte, ttl time.Duration) error {
	if db == nil {
		return apperr.ServiceUnavailable("POS session backend offline")
	}
	exp := time.Now().UTC().Add(ttl)
	_, err := db.Exec(kvCtx(ctx), `
		INSERT INTO pos_ephemeral_kv (key, value, expires_at, updated_at)
		VALUES ($1, $2::jsonb, $3, NOW())
		ON CONFLICT (key) DO UPDATE
		   SET value = EXCLUDED.value,
		       expires_at = EXCLUDED.expires_at,
		       updated_at = NOW()`, key, value, exp)
	return err
}

func pgKVSetNX(ctx context.Context, db platformdb.Pool, key string, value []byte, ttl time.Duration) (bool, error) {
	if db == nil {
		return false, apperr.ServiceUnavailable("POS session backend offline")
	}
	exp := time.Now().UTC().Add(ttl)
	tag, err := db.Exec(kvCtx(ctx), `
		INSERT INTO pos_ephemeral_kv (key, value, expires_at, updated_at)
		VALUES ($1, $2::jsonb, $3, NOW())
		ON CONFLICT (key) DO UPDATE
		   SET value = EXCLUDED.value,
		       expires_at = EXCLUDED.expires_at,
		       updated_at = NOW()
		 WHERE pos_ephemeral_kv.expires_at <= NOW()`, key, value, exp)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func pgKVDelete(ctx context.Context, db platformdb.Pool, keys ...string) (int64, error) {
	if db == nil || len(keys) == 0 {
		return 0, nil
	}
	tag, err := db.Exec(kvCtx(ctx), `DELETE FROM pos_ephemeral_kv WHERE key = ANY($1)`, keys)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func pgKVCountInWindow(ctx context.Context, db platformdb.Pool, key string, window time.Duration) (int64, error) {
	if db == nil {
		return 0, apperr.ServiceUnavailable("POS session backend offline")
	}
	exp := time.Now().UTC().Add(window)
	var count int64
	err := db.QueryRow(kvCtx(ctx), `
		INSERT INTO pos_ephemeral_kv (key, value, expires_at, updated_at)
		VALUES ($1, '{"n":1}'::jsonb, $2, NOW())
		ON CONFLICT (key) DO UPDATE
		   SET value = CASE
		         WHEN pos_ephemeral_kv.expires_at <= NOW() THEN '{"n":1}'::jsonb
		         ELSE jsonb_build_object('n', COALESCE((pos_ephemeral_kv.value->>'n')::bigint, 0) + 1)
		       END,
		       expires_at = CASE
		         WHEN pos_ephemeral_kv.expires_at <= NOW() THEN EXCLUDED.expires_at
		         ELSE pos_ephemeral_kv.expires_at
		       END,
		       updated_at = NOW()
		RETURNING COALESCE((value->>'n')::bigint, 1)`, key, exp).Scan(&count)
	return count, err
}

// pgKVUncount takes one off a pgKVCountInWindow count still in its window. A
// count back at zero ends the window, so the next one starts a full window.
func pgKVUncount(ctx context.Context, db platformdb.Pool, key string) error {
	_, err := db.Exec(kvCtx(ctx), `
		UPDATE pos_ephemeral_kv
		   SET value = jsonb_build_object('n', (value->>'n')::bigint - 1),
		       expires_at = CASE WHEN (value->>'n')::bigint = 1 THEN NOW() ELSE expires_at END,
		       updated_at = NOW()
		 WHERE key = $1 AND expires_at > NOW() AND COALESCE((value->>'n')::bigint, 0) > 0`, key)
	return err
}

func (ls *RedisLinkStore) pgPut(ctx context.Context, link *types.PendingLink, ttl time.Duration) error {
	data, err := json.Marshal(link)
	if err != nil {
		return fmt.Errorf("marshal pending link: %w", err)
	}
	if link.NumericCode != "" {
		ok, err := pgKVSetNX(ctx, ls.db, linkNumericKey(link.NumericCode), data, ttl)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNumericCodeInUse
		}
	}
	if err := pgKVSet(ctx, ls.db, linkTokenKey(link.PairingToken), data, ttl); err != nil {
		return err
	}
	return pgKVSet(ctx, ls.db, linkIDKey(link.LinkID), data, ttl)
}

func (ls *RedisLinkStore) pgAtomicClaim(ctx context.Context, rawToken string, maxAttempts int) (*types.PendingLink, error) {
	bctx := kvCtx(ctx)
	lookupKeys := []string{linkTokenKey(rawToken), linkNumericKey(rawToken)}
	var peekRaw []byte
	err := ls.db.QueryRow(bctx, `
		SELECT value
		  FROM pos_ephemeral_kv
		 WHERE key = ANY($1) AND expires_at > NOW()
		 ORDER BY (key = $2) DESC
		 LIMIT 1`, lookupKeys, lookupKeys[0]).Scan(&peekRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.Unauthorized("invalid or expired pairing token")
	}
	if err != nil {
		return nil, fmt.Errorf("lookup pairing token: %w", err)
	}
	var peek types.PendingLink
	if err := json.Unmarshal(peekRaw, &peek); err != nil {
		return nil, fmt.Errorf("unmarshal pending link: %w", err)
	}
	keys := []string{linkTokenKey(peek.PairingToken), linkIDKey(peek.LinkID)}
	if peek.NumericCode != "" {
		keys = append(keys, linkNumericKey(peek.NumericCode))
	}
	sort.Strings(keys)

	tx, err := ls.db.Begin(bctx)
	if err != nil {
		return nil, fmt.Errorf("begin link claim: %w", err)
	}
	defer func() { _ = tx.Rollback(bctx) }()

	// Lock every key of this link in canonical key order so concurrent claims
	// or revokes cannot deadlock on opposing key orders.
	rows, err := tx.Query(bctx, `
		SELECT key, value, expires_at
		  FROM pos_ephemeral_kv
		 WHERE key = ANY($1) AND expires_at > NOW()
		 ORDER BY key
		 FOR UPDATE`, keys)
	if err != nil {
		return nil, fmt.Errorf("lock pairing token: %w", err)
	}
	var raw []byte
	var expiresAt time.Time
	tokenKey := linkTokenKey(peek.PairingToken)
	numKey := ""
	if peek.NumericCode != "" {
		numKey = linkNumericKey(peek.NumericCode)
	}
	foundMatch := false
	for rows.Next() {
		var k string
		var v []byte
		var exp time.Time
		if scanErr := rows.Scan(&k, &v, &exp); scanErr != nil {
			rows.Close()
			return nil, fmt.Errorf("scan pairing token: %w", scanErr)
		}
		if k == tokenKey || (numKey != "" && k == numKey) {
			raw, expiresAt = v, exp
			foundMatch = true
		}
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		return nil, fmt.Errorf("read pairing token: %w", rowsErr)
	}
	if !foundMatch {
		return nil, apperr.Unauthorized("invalid or expired pairing token")
	}

	var link types.PendingLink
	if err := json.Unmarshal(raw, &link); err != nil {
		return nil, fmt.Errorf("unmarshal pending link: %w", err)
	}
	if link.LinkID != peek.LinkID || link.Claimed {
		return nil, apperr.Unauthorized("pairing link has already been claimed")
	}
	link.ClaimAttempts++
	keys = []string{linkTokenKey(link.PairingToken), linkIDKey(link.LinkID)}
	if link.NumericCode != "" {
		keys = append(keys, linkNumericKey(link.NumericCode))
	}
	sort.Strings(keys)
	if link.ClaimAttempts > maxAttempts {
		_, _ = tx.Exec(bctx, `DELETE FROM pos_ephemeral_kv WHERE key = ANY($1)`, keys)
		_ = tx.Commit(bctx)
		return nil, apperr.Unauthorized("pairing link has been retired due to too many attempts")
	}

	link.Claimed = true
	link.ClaimedAt = time.Now().UTC().Format(time.RFC3339Nano)
	link.ClaimedBy = ""
	updated, err := json.Marshal(link)
	if err != nil {
		return nil, fmt.Errorf("marshal claimed link: %w", err)
	}
	for _, k := range keys {
		if _, err := tx.Exec(bctx, `
			INSERT INTO pos_ephemeral_kv (key, value, expires_at, updated_at)
			VALUES ($1, $2::jsonb, $3, NOW())
			ON CONFLICT (key) DO UPDATE
			   SET value = EXCLUDED.value, expires_at = EXCLUDED.expires_at, updated_at = NOW()`,
			k, updated, expiresAt); err != nil {
			return nil, fmt.Errorf("save claimed link: %w", err)
		}
	}
	if err := tx.Commit(bctx); err != nil {
		return nil, fmt.Errorf("commit link claim: %w", err)
	}
	return &link, nil
}

func (ls *RedisLinkStore) pgRestoreClaim(ctx context.Context, link *types.PendingLink) error {
	if link == nil || link.ClaimedAt == "" {
		return fmt.Errorf("claimed link is required")
	}
	bctx := kvCtx(ctx)
	raw, ok, err := pgKVGet(bctx, ls.db, linkTokenKey(link.PairingToken))
	if err != nil || !ok {
		return err
	}
	var cur types.PendingLink
	if err := json.Unmarshal(raw, &cur); err != nil {
		return err
	}
	if !cur.Claimed || cur.ClaimedAt != link.ClaimedAt || cur.ClaimedBy != "" {
		return nil
	}
	cur.Claimed = false
	cur.ClaimedAt = ""
	cur.ClaimedBy = ""
	restored, err := json.Marshal(cur)
	if err != nil {
		return err
	}
	ttl := time.Until(cur.ExpiresAt)
	if ttl <= 0 {
		return nil
	}
	keys := []string{linkTokenKey(cur.PairingToken), linkIDKey(cur.LinkID)}
	if cur.NumericCode != "" {
		keys = append(keys, linkNumericKey(cur.NumericCode))
	}
	var failed error
	for _, key := range keys {
		failed = errors.Join(failed, pgKVSet(bctx, ls.db, key, restored, ttl))
	}
	return failed
}

func (ls *RedisLinkStore) pgUpdateAfterClaim(ctx context.Context, link *types.PendingLink, retention time.Duration) error {
	data, err := json.Marshal(link)
	if err != nil {
		return err
	}
	if err := pgKVSet(ctx, ls.db, linkTokenKey(link.PairingToken), data, retention); err != nil {
		return err
	}
	if link.NumericCode != "" {
		if err := pgKVSet(ctx, ls.db, linkNumericKey(link.NumericCode), data, retention); err != nil {
			return err
		}
	}
	return pgKVSet(ctx, ls.db, linkIDKey(link.LinkID), data, retention)
}

func (ls *RedisLinkStore) pgLookupByLinkID(ctx context.Context, linkID string) (*types.PendingLink, error) {
	raw, ok, err := pgKVGet(ctx, ls.db, linkIDKey(linkID))
	if err != nil || !ok {
		return nil, err
	}
	var link types.PendingLink
	if err := json.Unmarshal(raw, &link); err != nil {
		return nil, err
	}
	return &link, nil
}

func (ls *RedisLinkStore) pgRemoveUnclaimedByLinkID(ctx context.Context, tenantID, linkID string) (bool, error) {
	bctx := kvCtx(ctx)
	var peekRaw []byte
	err := ls.db.QueryRow(bctx, `
		SELECT value FROM pos_ephemeral_kv
		 WHERE key = $1 AND expires_at > NOW()`, linkIDKey(linkID)).Scan(&peekRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var peek types.PendingLink
	if err := json.Unmarshal(peekRaw, &peek); err != nil {
		return false, err
	}
	if tenantID != "" && peek.TenantID != tenantID {
		return false, nil
	}
	keys := []string{linkTokenKey(peek.PairingToken), linkIDKey(peek.LinkID)}
	if peek.NumericCode != "" {
		keys = append(keys, linkNumericKey(peek.NumericCode))
	}
	sort.Strings(keys)

	tx, err := ls.db.Begin(bctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(bctx) }()

	rows, err := tx.Query(bctx, `
		SELECT key, value FROM pos_ephemeral_kv
		 WHERE key = ANY($1) AND expires_at > NOW()
		 ORDER BY key
		 FOR UPDATE`, keys)
	if err != nil {
		return false, err
	}
	var idRaw []byte
	var numericRaw []byte
	idKey := linkIDKey(linkID)
	numericKey := ""
	if peek.NumericCode != "" {
		numericKey = linkNumericKey(peek.NumericCode)
	}
	for rows.Next() {
		var k string
		var v []byte
		if scanErr := rows.Scan(&k, &v); scanErr != nil {
			rows.Close()
			return false, scanErr
		}
		switch k {
		case idKey:
			idRaw = v
		case numericKey:
			numericRaw = v
		}
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		return false, rowsErr
	}
	if len(idRaw) == 0 {
		return false, nil
	}
	var cur types.PendingLink
	if err := json.Unmarshal(idRaw, &cur); err != nil {
		return false, err
	}
	if tenantID != "" && cur.TenantID != tenantID {
		return false, nil
	}
	if cur.Claimed {
		return false, ErrLinkAlreadyClaimed
	}
	delKeys := []string{linkTokenKey(cur.PairingToken), idKey}
	if cur.NumericCode != "" && len(numericRaw) > 0 {
		var numLink types.PendingLink
		if json.Unmarshal(numericRaw, &numLink) == nil && numLink.LinkID == cur.LinkID {
			delKeys = append(delKeys, linkNumericKey(cur.NumericCode))
		}
	}
	tag, err := tx.Exec(bctx, `DELETE FROM pos_ephemeral_kv WHERE key = ANY($1)`, delKeys)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(bctx); err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (ls *RedisLinkStore) pgRemoveLink(ctx context.Context, link *types.PendingLink) (bool, error) {
	keys := []string{linkTokenKey(link.PairingToken), linkIDKey(link.LinkID)}
	n, err := pgKVDelete(ctx, ls.db, keys...)
	if err != nil {
		return n > 0, err
	}
	if link.NumericCode != "" {
		raw, ok, lookupErr := pgKVGet(ctx, ls.db, linkNumericKey(link.NumericCode))
		if lookupErr == nil && ok {
			var cur types.PendingLink
			if json.Unmarshal(raw, &cur) == nil && cur.LinkID == link.LinkID {
				extra, delErr := pgKVDelete(ctx, ls.db, linkNumericKey(link.NumericCode))
				if delErr != nil {
					return n > 0, delErr
				}
				n += extra
			}
		}
	}
	return n > 0, nil
}

func (s *Store) pgBeginPINAttempt(ctx context.Context, tenantID, userID string) error {
	if _, locked, err := pgKVGet(ctx, s.Db, s.LockoutKey(tenantID, userID)); err != nil {
		return fmt.Errorf("pos: check pin lockout: %w", err)
	} else if locked {
		return types.ErrLockedOut
	}
	count, err := pgKVCountInWindow(ctx, s.Db, s.AttemptsKey(tenantID, userID), PINAttemptWindow)
	if err != nil {
		return fmt.Errorf("pos: count pin attempt: %w", err)
	}
	if count <= MaxAttemptsBeforeLk {
		return nil
	}
	lockouts, err := pgKVCountInWindow(ctx, s.Db, s.LockoutsKey(tenantID, userID), PINLockoutWindow)
	if err != nil {
		return fmt.Errorf("pos: count pin lockouts: %w", err)
	}
	lockDur := PINLockoutWindow
	if lockouts == 1 {
		lockDur = FirstPINLockout
	} else if lockouts == 2 {
		lockDur = SecondPINLockout
	}
	// Extend LockoutsKey by lockDur + PINLockoutWindow so the escalation
	// counter does not expire while a long lockout is still in force.
	lockoutsExp := time.Now().UTC().Add(lockDur + PINLockoutWindow)
	if _, err := s.Db.Exec(kvCtx(ctx), `
		UPDATE pos_ephemeral_kv
		   SET expires_at = GREATEST(expires_at, $2), updated_at = NOW()
		 WHERE key = $1`, s.LockoutsKey(tenantID, userID), lockoutsExp); err != nil {
		return fmt.Errorf("pos: extend pin lockouts ttl: %w", err)
	}
	// The attempts are cleared only once the lockout stands: without it they
	// would start a new round of guesses.
	if err := pgKVSet(ctx, s.Db, s.LockoutKey(tenantID, userID), []byte(`{"locked":true}`), lockDur); err != nil {
		return fmt.Errorf("pos: save pin lockout: %w", err)
	}
	if _, err := pgKVDelete(ctx, s.Db, s.AttemptsKey(tenantID, userID)); err != nil {
		return fmt.Errorf("pos: clear pin attempts: %w", err)
	}
	return types.ErrLockedOut
}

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
