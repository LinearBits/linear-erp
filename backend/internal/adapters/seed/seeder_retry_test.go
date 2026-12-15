package seed

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRetryableSeedErrorIsADeadlockOrSerializationFailure(t *testing.T) {
	wrap := func(code string) error {
		return fmt.Errorf("seed customer_subscriptions: %w", &pgconn.PgError{Code: code})
	}
	for code, want := range map[string]bool{"40P01": true, "40001": true, "23505": false, "42P01": false} {
		if got := retryableSeedError(wrap(code)); got != want {
			t.Errorf("retryableSeedError(%s) = %v, want %v", code, got, want)
		}
	}
	if retryableSeedError(errors.New("seed data directory not found")) {
		t.Error("a plain error is not retryable")
	}
}
