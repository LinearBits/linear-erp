package repository

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A JSON path filter on a column the table lacks (metadata->>'x' on customers)
// reached Postgres and came back as a 500 naming the column.
func TestJSONPathFilterOnAMissingColumnIsABadRequest(t *testing.T) {
	ctx := context.Background()
	repo := &PostgresEntityRepository{db: &recordingPool{columns: map[string]bool{"raw_payload": true}}}

	err := repo.checkJSONPathFilterColumns(ctx, "customers", map[string]any{"metadata->>'x'": "1"})
	if !apperr.IsBadRequest(err) {
		t.Fatalf("err = %v, want a bad request", err)
	}
	if err := repo.checkJSONPathFilterColumns(ctx, "customers", map[string]any{"raw_payload->>'x'": "1", "full_name": "a"}); err != nil {
		t.Fatalf("a path on an existing column was refused: %v", err)
	}

	// A lookup that failed says nothing about the column: the filter stays.
	failing := &PostgresEntityRepository{db: failingColumnLookupPool{&recordingPool{}}}
	if err := failing.checkJSONPathFilterColumns(ctx, "customers", map[string]any{"metadata->>'x'": "1"}); err != nil {
		t.Fatalf("an unknown lookup must not refuse the filter: %v", err)
	}
}
