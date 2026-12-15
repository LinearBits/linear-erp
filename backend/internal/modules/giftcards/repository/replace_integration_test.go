//go:build integration

package repository_test

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A lost card's balance moves to a new card; a funded card can't just be
// cancelled; numbers match whatever their case; and a sale void never puts
// value back on a card that can no longer be spent.
func TestGiftCardReplacementAndDeadCardGuardsAgainstPostgres(t *testing.T) {
	pool := openGCPool(t)
	tenantID, _, ctx := seedReviewCompany(t, pool, "integ-gc-repl-")
	cashier := newReviewITService(t, pool, false, &itFinance{})
	manager := newReviewITService(t, pool, true, &itFinance{})

	lost, err := cashier.IssueForReference(ctx, tenantID, types.IssueRequest{Amount: 50, ReferenceType: "sale", ReferenceID: "sale-r:0"})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := cashier.ReplaceCard(ctx, tenantID, types.ReplaceCardRequest{CardID: lost.Card.ID}); !apperr.IsForbidden(err) {
		t.Fatalf("cashier replace = %v, want forbidden", err)
	}
	if _, err := cashier.Update(ctx, lost.Card.ID, map[string]any{"status": "CANCELLED"}); !apperr.IsConflict(err) {
		t.Fatalf("cancel a card holding 50 = %v, want conflict", err)
	}

	res, err := manager.ReplaceCard(ctx, tenantID, types.ReplaceCardRequest{CardID: lost.Card.ID, Reason: "lost"})
	if err != nil {
		t.Fatalf("replace: %v", err)
	}
	if res.Card.ID == lost.Card.ID || res.Card.CurrentBalance != 50 || len(res.PIN) != 6 || res.Replaced.ID != lost.Card.ID {
		t.Fatalf("replacement = %+v", res)
	}
	var oldStatus string
	var oldBalance float64
	if err := pool.QueryRow(context.Background(), `SELECT status, balance FROM gift_cards WHERE id = $1`, lost.Card.ID).Scan(&oldStatus, &oldBalance); err != nil || oldStatus != "CANCELLED" || oldBalance != 0 {
		t.Fatalf("old card = %s %v (%v), want CANCELLED 0", oldStatus, oldBalance, err)
	}
	var voidAmount, issueAmount float64
	if err := pool.QueryRow(context.Background(), `SELECT amount FROM gift_card_transactions WHERE gift_card_id = $1 AND transaction_type = 'VOID' AND reference_type = 'CARD_REPLACEMENT' AND reference_id = $2`,
		lost.Card.ID, res.Card.ID).Scan(&voidAmount); err != nil || voidAmount != -50 {
		t.Fatalf("old card VOID row = %v (%v)", voidAmount, err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT amount FROM gift_card_transactions WHERE gift_card_id = $1 AND transaction_type = 'ISSUE' AND reference_type = 'CARD_REPLACEMENT' AND reference_id = $2`,
		res.Card.ID, lost.Card.ID).Scan(&issueAmount); err != nil || issueAmount != 50 {
		t.Fatalf("new card ISSUE row = %v (%v)", issueAmount, err)
	}
	if _, err := manager.ReplaceCard(ctx, tenantID, types.ReplaceCardRequest{CardID: lost.Card.ID}); err == nil {
		t.Fatal("a cancelled card was replaced again")
	}
	if _, err := cashier.VerifyCard(ctx, tenantID, strings.ToLower(res.Card.Code), res.PIN); err != nil {
		t.Fatalf("verify the new card typed in lower case: %v", err)
	}

	spent, err := cashier.IssueForReference(ctx, tenantID, types.IssueRequest{Amount: 20, ReferenceType: "sale", ReferenceID: "sale-s:0"})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	verified, err := cashier.VerifyCard(ctx, tenantID, spent.Card.Code, spent.PIN)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := cashier.ChargeCardByID(ctx, tenantID, spent.Card.ID, verified.RedemptionToken, 20, "sale", "sale-v:"+spent.Card.ID); err != nil {
		t.Fatalf("spend: %v", err)
	}
	if _, err := cashier.Update(ctx, spent.Card.ID, map[string]any{"status": "CANCELLED"}); err != nil {
		t.Fatalf("cancel a spent card: %v", err)
	}
	if _, err := cashier.RefundCharges(ctx, tenantID, "sale", "sale-v"); !apperr.IsConflict(err) {
		t.Fatalf("void onto a cancelled card = %v, want conflict", err)
	}
	var balance float64
	if err := pool.QueryRow(context.Background(), `SELECT balance FROM gift_cards WHERE id = $1`, spent.Card.ID).Scan(&balance); err != nil || balance != 0 {
		t.Fatalf("cancelled card balance = %v (%v), want 0", balance, err)
	}
}
