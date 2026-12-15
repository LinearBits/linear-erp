package erp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
)

type fakeRows struct {
	ids []string
	idx int
	err error
}

func (r *fakeRows) Close()                                       {}
func (r *fakeRows) Err() error                                   { return r.err }
func (r *fakeRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeRows) RawValues() [][]byte                          { return nil }
func (r *fakeRows) Conn() *pgx.Conn                              { return nil }
func (r *fakeRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }
func (r *fakeRows) Values() ([]any, error)                       { return nil, nil }
func (r *fakeRows) Next() bool {
	if r.idx >= len(r.ids) {
		return false
	}
	r.idx++
	return true
}
func (r *fakeRows) Scan(dest ...any) error {
	*(dest[0].(*string)) = r.ids[r.idx-1]
	return nil
}

type fakeQuerier struct {
	sql  string
	args []any
	ids  []string
	err  error
}

func (q *fakeQuerier) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	q.sql, q.args = sql, args
	if q.err != nil {
		return nil, q.err
	}
	return &fakeRows{ids: q.ids}, nil
}

func TestDetachPadProfileAccountsShutsOnlyLinearBitsMemberAccounts(t *testing.T) {
	q := &fakeQuerier{ids: []string{"u-detached-1", "u-detached-2"}}
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	ids, err := detachPadProfileAccounts(context.Background(), q, "11111111-1111-1111-1111-111111111111", "ada@example.com", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] != "u-detached-1" || ids[1] != "u-detached-2" {
		t.Fatalf("detached ids = %v, want [u-detached-1 u-detached-2]", ids)
	}
	for _, want := range []string{"status = 'deactivated'", "pad_profile_id = NULL", "AND linearbits_member", "deleted_at IS NULL", "RETURNING id::text"} {
		if !strings.Contains(q.sql, want) {
			t.Fatalf("detach SQL lacks %q:\n%s", want, q.sql)
		}
	}
	if len(q.args) != 3 || q.args[0] != "11111111-1111-1111-1111-111111111111" || q.args[1] != "ada@example.com" || q.args[2] != now {
		t.Fatalf("args = %v", q.args)
	}

	q.err = errors.New("boom")
	if _, err := detachPadProfileAccounts(context.Background(), q, nil, "ada@example.com", now); err == nil {
		t.Fatal("expected the query error")
	}
}

func TestDetachPadProfileDropsCachedSessions(t *testing.T) {
	cache := newSessionClaimsCache()
	now := time.Now().UTC()
	key := sessionKey{kind: sessionWorkspace, email: "ada@example.com", tenantID: "t1"}
	_, generation := cache.get(key, now)
	cache.set(key, &claims.Claims{UserID: "u1", TenantID: "t1"}, now, generation)
	rt := &Runtime{sessionCache: cache}

	if err := rt.DetachPadProfile(context.Background(), "", ""); err != nil {
		t.Fatal(err)
	}
	if cached, _ := cache.get(key, now); cached == nil {
		t.Fatal("a call naming no profile and no email must change nothing")
	}
	if err := rt.DetachPadProfile(context.Background(), "11111111-1111-1111-1111-111111111111", " ADA@example.com "); err != nil {
		t.Fatal(err)
	}
	if cached, _ := cache.get(key, now); cached != nil {
		t.Fatal("DetachPadProfile kept a cached session")
	}
	var nilRuntime *Runtime
	if err := nilRuntime.DetachPadProfile(context.Background(), "p", "e@example.com"); err != nil {
		t.Fatal(err)
	}
}
