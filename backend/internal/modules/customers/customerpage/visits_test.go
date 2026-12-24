package customerpage

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsConcurrentLinkUse(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "wrapped serialization failure", err: fmt.Errorf("exec: %w", &pgconn.PgError{Code: "40001"}), want: true},
		{name: "deadlock is not mapped", err: &pgconn.PgError{Code: "40P01"}, want: false},
		{name: "unique violation is not mapped", err: &pgconn.PgError{Code: "23505"}, want: false},
		{name: "generic error", err: errors.New("connection reset"), want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isConcurrentLinkUse(tc.err); got != tc.want {
				t.Fatalf("isConcurrentLinkUse(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
