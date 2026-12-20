//go:build integration

package http_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Two checkouts read the same next invoice number without locking the
// series; the first to claim it at commit keeps it, the other is told to run
// again, and a rolled-back claim gives the number back.
func TestDocumentNumberHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db := testutil.OpenReadCommittedIntegrationPool(t, ctx)
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	series := "it_series_" + uuid.NewString()[:8]

	first, err := docnumber.Peek(ctx, db, tenantID, companyID, series)
	if err != nil || first != 1 {
		t.Fatalf("peek of a new series = %d (%v), want 1", first, err)
	}

	txA, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	txB, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = txB.Rollback(ctx) }()
	peekB, err := docnumber.Peek(ctx, txB, tenantID, companyID, series)
	if err != nil || peekB != first {
		t.Fatalf("second checkout peeks %d (%v), want %d", peekB, err, first)
	}
	if err := docnumber.Claim(ctx, txA, tenantID, companyID, series, first); err != nil {
		t.Fatalf("first claim: %v", err)
	}
	if err := txA.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := docnumber.Claim(ctx, txB, tenantID, companyID, series, peekB); !errors.Is(err, docnumber.ErrNumberTaken) {
		t.Fatalf("second claim of %d: err = %v, want ErrNumberTaken", peekB, err)
	}
	_ = txB.Rollback(ctx)

	next, err := docnumber.Peek(ctx, db, tenantID, companyID, series)
	if err != nil || next != 2 {
		t.Fatalf("next = %d (%v), want 2", next, err)
	}
	txC, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := docnumber.Claim(ctx, txC, tenantID, companyID, series, next); err != nil {
		t.Fatalf("claim %d: %v", next, err)
	}
	if err := txC.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if again, err := docnumber.Peek(ctx, db, tenantID, companyID, series); err != nil || again != 2 {
		t.Fatalf("after a rolled-back claim next = %d (%v), want 2", again, err)
	}
}
