package audit

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

type recordedExec struct{ args []any }

func (r *recordedExec) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	r.args = args
	return pgconn.CommandTag{}, nil
}

// An entry dated year 1 is past every retention period: the next clean-up run
// would delete it.
func TestInsertDatesAnUndatedEntry(t *testing.T) {
	written := func(entry Entry) time.Time {
		entry.TenantID, entry.EntityType, entry.Action = "11111111-1111-1111-1111-111111111111", "PrivacyRequest", "erase"
		var exec recordedExec
		require.NoError(t, Insert(context.Background(), &exec, entry))
		for _, arg := range exec.args {
			if at, ok := arg.(time.Time); ok {
				return at
			}
		}
		t.Fatal("no time was written")
		return time.Time{}
	}
	require.WithinDuration(t, time.Now(), written(Entry{}), time.Minute)
	at := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	require.Equal(t, at, written(Entry{Timestamp: at}))
}
