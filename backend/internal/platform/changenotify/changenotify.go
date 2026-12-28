// Package changenotify broadcasts automation change events (logic rules,
// decision tables, workflows, edge functions, and module toggles) across
// in-process subscribers and PostgreSQL LISTEN/NOTIFY replicas.
package changenotify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Channel is the PostgreSQL LISTEN/NOTIFY channel shared by all replicas.
const Channel = "linear_automation_changes"

// Change kinds broadcast on Channel.
const (
	KindLogic         = "logic"
	KindDecisionTable = "decision_table"
	KindWorkflow      = "workflow"
	KindEdgeFunction  = "edge_function"
	KindModule        = "module"
)

// Event describes a committed mutation that invalidates automation catalogs,
// rule caches, trigger indexes, or open studio views.
type Event struct {
	Kind      string `json:"kind"`
	TenantID  string `json:"tenantId"`
	CompanyID string `json:"companyId,omitempty"`
	ID        string `json:"id,omitempty"`
	Timestamp int64  `json:"ts"`
	// origin prevents a replica from re-dispatching its own notification twice
	// when receiving the LISTEN/NOTIFY echo back from Postgres.
	Origin string `json:"origin,omitempty"`
}

var (
	processOrigin = newOriginID()
	subSeq        atomic.Uint64
	subsMu        sync.RWMutex
	subs          = map[uint64]func(Event){}
	originCounter atomic.Uint64
)

func newOriginID() string {
	return time.Now().UTC().Format("20060102150405.000000000")
}

// Subscribe registers fn for every automation change event received in this
// process (both locally published and remotely received via Postgres NOTIFY).
// Call the returned function to unsubscribe.
func Subscribe(fn func(Event)) func() {
	if fn == nil {
		return func() {}
	}
	id := subSeq.Add(1)
	subsMu.Lock()
	subs[id] = fn
	subsMu.Unlock()
	return func() {
		subsMu.Lock()
		delete(subs, id)
		subsMu.Unlock()
	}
}

// DispatchLocal fans ev out to all in-process subscribers without sending a
// Postgres notification.
func DispatchLocal(ev Event) {
	if ev.Timestamp == 0 {
		ev.Timestamp = time.Now().UTC().UnixMilli()
	}
	subsMu.RLock()
	if len(subs) == 0 {
		subsMu.RUnlock()
		return
	}
	list := make([]func(Event), 0, len(subs))
	for _, fn := range subs {
		list = append(list, fn)
	}
	subsMu.RUnlock()
	for _, fn := range list {
		fn(ev)
	}
}

// Publish dispatches ev locally immediately and broadcasts it over Postgres
// NOTIFY on a best-effort basis so peer replicas and open SSE streams update
// within milliseconds.
func Publish(ctx context.Context, pool db.DBTX, ev Event) {
	ev.Kind = strings.TrimSpace(ev.Kind)
	ev.TenantID = strings.TrimSpace(ev.TenantID)
	ev.CompanyID = strings.TrimSpace(ev.CompanyID)
	ev.ID = strings.TrimSpace(ev.ID)
	if ev.Timestamp == 0 {
		ev.Timestamp = time.Now().UTC().UnixMilli()
	}
	if ev.Origin == "" {
		ev.Origin = processOrigin
	}
	DispatchLocal(ev)
	if pool == nil {
		return
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return
	}
	notifyCtx := context.Background()
	if ctx != nil {
		notifyCtx = context.WithoutCancel(ctx)
	}
	notifyCtx, cancel := context.WithTimeout(notifyCtx, 2*time.Second)
	defer cancel()
	if _, err := pool.Exec(notifyCtx, `SELECT pg_notify($1, $2)`, Channel, string(raw)); err != nil {
		logging.InfraEvent(notifyCtx, slog.LevelWarn, "changenotify.pg_notify_failed",
			logging.ErrorAttr(err),
			slog.String("kind", ev.Kind),
			slog.String("tenant_id", ev.TenantID),
		)
	}
}

// listenPool is the real pool behind the one the app hands out. LISTEN reads no
// table, so it needs none of its protection.
func listenPool(pool db.Pool) *pgxpool.Pool {
	if routed, ok := pool.(*db.ReadWritePool); ok && routed != nil {
		pool = routed.Write
	}
	return db.UnwrapPgxPool(pool)
}

const (
	listenBackoff    = 500 * time.Millisecond
	maxListenBackoff = 15 * time.Second
)

// StartListener runs a resilient LISTEN loop against pool until ctx is
// cancelled. Notifications sent by this same process (matching Origin) are
// ignored because Publish already dispatched them locally.
func StartListener(ctx context.Context, pool db.Pool) {
	if ctx == nil || pool == nil {
		return
	}
	pgPool := listenPool(pool)
	if pgPool == nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "changenotify.no_listener", slog.String("pool", fmt.Sprintf("%T", pool)))
		return
	}
	safe.Go(ctx, "erp.changenotify.listen", func(ctx context.Context) {
		backoff := listenBackoff
		for {
			err := listenOnce(ctx, pgPool, func() {
				backoff = listenBackoff
				// Whatever changed while nobody listened was missed: drop it all.
				DispatchLocal(Event{Kind: KindModule})
			})
			if ctx.Err() != nil || errors.Is(err, context.Canceled) {
				return
			}
			logging.InfraEvent(ctx, slog.LevelWarn, "changenotify.listen_reconnect",
				logging.ErrorAttr(err),
				slog.Duration("backoff", backoff),
			)
			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			backoff = min(backoff*2, maxListenBackoff)
		}
	})
}

// listenOnce listens until the connection or ctx ends. It keeps its connection
// for good, so it takes it out of the pool: the requests are not one short.
func listenOnce(ctx context.Context, pool *pgxpool.Pool, listening func()) error {
	acquired, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	conn := acquired.Hijack()
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()

	if _, err := conn.Exec(ctx, "LISTEN "+Channel); err != nil {
		return err
	}
	listening()
	for {
		note, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if note == nil || note.Payload == "" {
			continue
		}
		var ev Event
		if err := json.Unmarshal([]byte(note.Payload), &ev); err != nil {
			continue
		}
		if ev.Origin != "" && ev.Origin == processOrigin {
			continue
		}
		DispatchLocal(ev)
	}
}

// unused helper reserved for deterministic test origins.
var _ = originCounter.Add
