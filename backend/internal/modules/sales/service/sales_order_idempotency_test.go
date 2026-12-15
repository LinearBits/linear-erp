package service

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestIdempotencyRecordDuplicateKeyIsConflict(t *testing.T) {
	repo := newUniqueIdempotencyRepo()
	ctx := context.Background()

	const key = "order-idem-409"
	_, err := repo.Create(ctx, "IdempotencyRecord", map[string]any{
		"tenant_id": "t1", "company_id": "c1", "key": key,
	})
	if err != nil {
		t.Fatalf("seed idempotency record: %v", err)
	}
	_, err = repo.Create(ctx, "IdempotencyRecord", map[string]any{
		"tenant_id": "t1", "company_id": "c1", "key": key,
	})
	if err == nil {
		t.Fatal("expected duplicate idempotency conflict")
	}
	if apperr.HTTPStatus(err) != 409 {
		t.Fatalf("HTTPStatus=%d want 409", apperr.HTTPStatus(err))
	}
	if !apperr.IsConflict(err) {
		t.Fatalf("expected conflict error, got %v", err)
	}
}
