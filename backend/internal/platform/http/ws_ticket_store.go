package http

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// wsTicketStore keeps sealed tickets where every server process on this
// database finds them.
type wsTicketStore interface {
	Put(ctx context.Context, hash, sealed string, expires time.Time) error
	// Take removes a live ticket and returns it, or "" when there is none.
	Take(ctx context.Context, hash string) (string, error)
}

var wsTickets atomic.Pointer[wsTicketStore]

var memoryWSTickets = &memoryWSTicketStore{m: map[string]memoryWSTicket{}}

// ShareWSTickets keeps the WebSocket tickets in Redis when it is configured,
// else in the database, so a ticket from one server opens a connection on
// another. Without either they stay in this process.
func ShareWSTickets(rdb *redis.Client, pool *pgxpool.Pool) {
	var store wsTicketStore = memoryWSTickets
	switch {
	case rdb != nil:
		store = redisWSTicketStore{rdb}
	case pool != nil:
		store = postgresWSTicketStore{pool}
	}
	wsTickets.Store(&store)
}

func currentWSTicketStore() wsTicketStore {
	if store := wsTickets.Load(); store != nil {
		return *store
	}
	return memoryWSTickets
}

func wsTicketHash(ticket string) string {
	sum := sha256.Sum256([]byte(ticket))
	return hex.EncodeToString(sum[:])
}

type memoryWSTicket struct {
	sealed  string
	expires time.Time
}

type memoryWSTicketStore struct {
	mu sync.Mutex
	m  map[string]memoryWSTicket
}

func (s *memoryWSTicketStore) Put(_ context.Context, hash, sealed string, expires time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, v := range s.m {
		if now.After(v.expires) {
			delete(s.m, k)
		}
	}
	s.m[hash] = memoryWSTicket{sealed: sealed, expires: expires}
	return nil
}

func (s *memoryWSTicketStore) Take(_ context.Context, hash string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.m[hash]
	delete(s.m, hash)
	if time.Now().After(t.expires) {
		return "", nil
	}
	return t.sealed, nil
}

type redisWSTicketStore struct{ rdb *redis.Client }

const wsTicketRedisPrefix = "ws:ticket:"

func (s redisWSTicketStore) Put(ctx context.Context, hash, sealed string, expires time.Time) error {
	if err := s.rdb.Set(ctx, wsTicketRedisPrefix+hash, sealed, time.Until(expires)).Err(); err != nil {
		return fmt.Errorf("store the ticket in redis: %w", err)
	}
	return nil
}

func (s redisWSTicketStore) Take(ctx context.Context, hash string) (string, error) {
	sealed, err := s.rdb.GetDel(ctx, wsTicketRedisPrefix+hash).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("take the ticket from redis: %w", err)
	}
	return sealed, nil
}

// postgresWSTicketStore uses the pool itself: a ticket is read before the
// workspace is known, and its table has none.
type postgresWSTicketStore struct{ pool *pgxpool.Pool }

func (s postgresWSTicketStore) Put(ctx context.Context, hash, sealed string, expires time.Time) error {
	if _, err := s.pool.Exec(ctx, `
		WITH used_up AS (
			DELETE FROM ws_tickets WHERE ticket_hash IN (
				SELECT ticket_hash FROM ws_tickets WHERE expires_at < now() LIMIT 100 FOR UPDATE SKIP LOCKED)
		)
		INSERT INTO ws_tickets (ticket_hash, sealed, expires_at) VALUES ($1, $2, now() + make_interval(secs => $3))`,
		hash, sealed, time.Until(expires).Seconds()); err != nil {
		return fmt.Errorf("store the ticket: %w", err)
	}
	return nil
}

func (s postgresWSTicketStore) Take(ctx context.Context, hash string) (string, error) {
	var sealed string
	err := s.pool.QueryRow(ctx, `
		DELETE FROM ws_tickets WHERE ticket_hash = $1
		RETURNING CASE WHEN expires_at > now() THEN sealed ELSE '' END`, hash).Scan(&sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("take the ticket: %w", err)
	}
	return sealed, nil
}
