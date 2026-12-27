package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	platformdb "github.com/LinearBits/linear-erp/internal/platform/db"
)

// lockoutPool counts one more attempt than allowed and fails to save.
type lockoutPool struct {
	platformdb.Pool
	deleted bool
}

type lockoutRow struct{ count int64 }

func (r lockoutRow) Scan(dest ...any) error {
	n, ok := dest[0].(*int64)
	if !ok {
		return pgx.ErrNoRows
	}
	*n = r.count
	return nil
}

func (*lockoutPool) QueryRow(context.Context, string, ...any) pgx.Row {
	return lockoutRow{count: MaxAttemptsBeforeLk + 1}
}

func (p *lockoutPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	if strings.HasPrefix(strings.TrimSpace(sql), "DELETE") {
		p.deleted = true
		return pgconn.CommandTag{}, nil
	}
	return pgconn.CommandTag{}, errors.New("disk full")
}

func TestPostgresPINLockoutThatIsNotSavedKeepsTheAttempts(t *testing.T) {
	pool := &lockoutPool{}
	err := NewStore(nil, pool, time.Hour).BeginPINAttempt(context.Background(), "t", "u")
	if err == nil || errors.Is(err, types.ErrLockedOut) {
		t.Fatalf("err = %v, want the failed save", err)
	}
	if pool.deleted {
		t.Fatal("the attempts were cleared without a lockout: guessing starts over")
	}
}
