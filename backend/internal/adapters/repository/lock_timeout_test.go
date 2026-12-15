package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type execCaptureDB struct {
	lastSQL string
}

func (s *execCaptureDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}
func (s *execCaptureDB) QueryRow(context.Context, string, ...any) pgx.Row { return nil }
func (s *execCaptureDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	s.lastSQL = sql
	return pgconn.CommandTag{}, nil
}

func TestApplyForUpdateLockTimeout_setsLocalTimeout(t *testing.T) {
	stub := &execCaptureDB{}
	if err := applyForUpdateLockTimeout(context.Background(), stub, 2500*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("SET LOCAL lock_timeout = '%dms'", 2500)
	if stub.lastSQL != want {
		t.Fatalf("got SQL %q want %q", stub.lastSQL, want)
	}
}
