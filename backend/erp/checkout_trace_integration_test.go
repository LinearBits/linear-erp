//go:build integration

package erp

import (
	"context"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// checkoutTraceKey marks a request whose database work a checkoutTracer
// records; the runtime's background jobs share the pool and are left out.
type checkoutTraceKey struct{}

// tracedStatement is one SQL statement a traced request sent. Statements of
// one batch share a round trip.
type tracedStatement struct {
	SQL    string
	Args   []any
	Trip   int
	Took   time.Duration
	Caller string
	Failed bool
}

// checkoutTracer records what a marked request sends to PostgreSQL. A query
// or a whole batch is one round trip; preparing a statement is counted apart,
// because it happens once per connection.
type checkoutTracer struct {
	mu         sync.Mutex
	on         bool
	trips      int
	prepares   int
	statements []tracedStatement
}

type checkoutTraceStart struct {
	at    time.Time
	index int
}

type checkoutTraceStartKey struct{}

func (t *checkoutTracer) start() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.on, t.trips, t.prepares, t.statements = true, 0, 0, nil
}

func (t *checkoutTracer) stop() ([]tracedStatement, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.on = false
	return t.statements, t.trips
}

func (t *checkoutTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if ctx.Value(checkoutTraceKey{}) == nil {
		return ctx
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.on {
		return ctx
	}
	t.trips++
	t.statements = append(t.statements, tracedStatement{SQL: data.SQL, Args: data.Args, Trip: t.trips, Caller: checkoutCaller()})
	return context.WithValue(ctx, checkoutTraceStartKey{}, checkoutTraceStart{at: time.Now(), index: len(t.statements) - 1})
}

func (t *checkoutTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	t.end(ctx, data.Err)
}

func (t *checkoutTracer) end(ctx context.Context, err error) {
	started, ok := ctx.Value(checkoutTraceStartKey{}).(checkoutTraceStart)
	if !ok {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if started.index < len(t.statements) {
		t.statements[started.index].Took = time.Since(started.at)
		t.statements[started.index].Failed = err != nil
	}
}

func (t *checkoutTracer) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	if ctx.Value(checkoutTraceKey{}) == nil {
		return ctx
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.on {
		return ctx
	}
	t.trips++
	return context.WithValue(ctx, checkoutTraceStartKey{}, checkoutTraceStart{at: time.Now(), index: len(t.statements)})
}

func (t *checkoutTracer) TraceBatchQuery(ctx context.Context, _ *pgx.Conn, data pgx.TraceBatchQueryData) {
	if ctx.Value(checkoutTraceStartKey{}) == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.statements = append(t.statements, tracedStatement{SQL: data.SQL, Args: data.Args, Trip: t.trips, Caller: checkoutCaller(), Failed: data.Err != nil})
}

func (t *checkoutTracer) TraceBatchEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceBatchEndData) {
	t.end(ctx, data.Err)
}

func (t *checkoutTracer) TracePrepareStart(ctx context.Context, _ *pgx.Conn, _ pgx.TracePrepareStartData) context.Context {
	return ctx
}

func (t *checkoutTracer) TracePrepareEnd(ctx context.Context, _ *pgx.Conn, data pgx.TracePrepareEndData) {
	if data.AlreadyPrepared || ctx.Value(checkoutTraceKey{}) == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.on {
		t.prepares++
	}
}

// checkoutCaller names the ERP functions a statement came from, innermost first.
func checkoutCaller() string {
	pcs := make([]uintptr, 48)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)])
	var names []string
	for {
		frame, more := frames.Next()
		if i := strings.Index(frame.Function, "linear-erp/internal/"); i >= 0 &&
			!strings.Contains(frame.Function, "/platform/db.") && !strings.Contains(frame.Function, "middleware") {
			name := frame.Function[i+len("linear-erp/internal/"):]
			names = append(names, name[strings.LastIndex(name, "/")+1:])
		}
		if !more || len(names) == 9 {
			break
		}
	}
	return strings.Join(names, " < ")
}

var checkoutSQLSpace = regexp.MustCompile(`\s+`)

func compactSQL(sql string) string {
	return strings.TrimSpace(checkoutSQLSpace.ReplaceAllString(sql, " "))
}
