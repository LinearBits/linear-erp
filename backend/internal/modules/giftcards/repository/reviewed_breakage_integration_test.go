//go:build integration

package repository_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestReviewedBreakageWaitsForCompetingWriter(t *testing.T) {
	pool := openGCPool(t)
	tenantID, companyID, ctx := seedReviewCompany(t, pool, "it-review-breakage-")
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	finance := &itFinance{}
	svc := newReviewITService(t, pool, true, finance)
	var currency string
	if err := pool.QueryRow(ctx, "SELECT currency FROM companies WHERE id=$1", companyID).Scan(&currency); err != nil {
		t.Fatal(err)
	}
	var lastCard string
	for _, code := range []string{"A", "B"} {
		card := withGCBase(makeGiftCard(tenantID, companyID, companyID+code, 10), tenantID, companyID)
		card.Status = "EXPIRED"
		card.Currency = currency
		seedGiftCard(t, pool, card)
		lastCard = card.ID
	}
	reviewed := types.BreakageReview{Cards: 2, Amount: 20, Currency: currency}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	var blocker int32
	if err := tx.QueryRow(ctx, "UPDATE gift_cards SET balance=15 WHERE id=$1 RETURNING pg_backend_pid()", lastCard).Scan(&blocker); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { _, err := svc.RecognizeReviewedBreakage(ctx, tenantID, reviewed); result <- err }()
	// Observe the service waiting for the competing transaction before committing it.
	for {
		var blocked bool
		if err := pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))", blocker).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case err := <-result:
			t.Fatalf("recognition finished before writer commit: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	assertConflict := func(err error) {
		t.Helper()
		if apperr.HTTPStatus(err) != http.StatusConflict {
			t.Fatalf("expected stale balance conflict, got %v", err)
		}
	}
	assertConflict(<-result)
	check := func(wantBalance float64, wantEntries int) {
		t.Helper()
		var balance float64
		var entries int
		if err := pool.QueryRow(ctx, "SELECT SUM(balance) FROM gift_cards WHERE company_id=$1", companyID).Scan(&balance); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM gift_card_transactions WHERE company_id=$1 AND transaction_type='BREAKAGE'", companyID).Scan(&entries); err != nil {
			t.Fatal(err)
		}
		if balance != wantBalance || entries != wantEntries || len(finance.requests) != wantEntries {
			t.Fatalf("balance %v, entries %d, finance requests %d", balance, entries, len(finance.requests))
		}
	}
	check(25, 0)
	reviewed.Amount = 25
	finance.refuseOnRequest = 2
	if _, err := svc.RecognizeReviewedBreakage(ctx, tenantID, reviewed); err == nil {
		t.Fatal("refused second journal committed the reviewed batch")
	}
	if len(finance.requests) != 1 {
		t.Fatal("first card did not reach the finance port")
	}
	finance.requests = nil
	finance.refuseOnRequest = 0
	check(25, 0)

	// Competing confirmations race on the same set. Exactly one receives a receipt.
	type outcome struct {
		receipt *types.BreakageResult
		err     error
	}
	start := make(chan struct{})
	done := make(chan outcome, 2)
	for range 2 {
		go func() {
			<-start
			receipt, err := svc.RecognizeReviewedBreakage(ctx, tenantID, reviewed)
			done <- outcome{receipt, err}
		}()
	}
	close(start)
	var successes int
	for range 2 {
		got := <-done
		if got.err != nil {
			assertConflict(got.err)
			continue
		}
		if got.receipt == nil || got.receipt.Cards != 2 || got.receipt.Amount != 25 {
			t.Fatalf("receipt %#v", got.receipt)
		}
		successes++
	}
	if successes != 1 {
		t.Fatalf("%d successful confirmations, want 1", successes)
	}
	check(0, 2)
}
