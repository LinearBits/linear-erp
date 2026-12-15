package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type staleCardReadRepo struct{ *giftCardRepoStub }

type staleCardCodeRepo struct{ *giftCardRepoStub }

func (r staleCardCodeRepo) GetByCode(ctx context.Context, tenantID, companyID, code string) (*types.GiftCard, error) {
	found, err := r.giftCardRepoStub.GetByCode(ctx, tenantID, companyID, "NEW")
	if found == nil || err != nil {
		return found, err
	}
	stale := *found
	stale.Code = code
	return &stale, nil
}

func TestGiftCardTopUpsRecheckTheCodeOnTheLockedCard(t *testing.T) {
	repo := newGiftCardRepoStub()
	card := giftCardForCompany("NEW", 50, "ACTIVE")
	repo.put("tenant-1", card)
	svc := newGiftCardService(staleCardCodeRepo{repo})
	ctx := giftCardCompanyCtx()
	if _, err := svc.IssueForReference(ctx, "tenant-1", types.IssueRequest{
		CardNumber: "OLD", Amount: 10, ReferenceType: "sale", ReferenceID: "sale-1",
	}); err == nil || !strings.Contains(err.Error(), "not_found") {
		t.Fatalf("POS top-up after code change: %v", err)
	}
	if _, err := svc.LoadCard(ctx, "tenant-1", types.LoadRequest{
		Code: "OLD", Amount: 10, ReferenceType: "manual", ReferenceID: "load-1",
		Funding: types.Funding{Mode: types.FundingPayment, PaymentMethod: "card"},
	}); err == nil || !strings.Contains(err.Error(), "not_found") {
		t.Fatalf("manual top-up after code change: %v", err)
	}
	if card.CurrentBalance != 50 || len(repo.ledgers) != 0 {
		t.Fatalf("rejected top-up changed balance to %v with %d ledger rows", card.CurrentBalance, len(repo.ledgers))
	}
}

func (r staleCardReadRepo) GetByID(ctx context.Context, tenantID, cardID string) (*types.GiftCard, error) {
	card, err := r.giftCardRepoStub.GetByID(ctx, tenantID, cardID)
	if card == nil || err != nil {
		return card, err
	}
	stale := *card
	stale.CurrentBalance = 0
	stale.Status = "EXHAUSTED"
	return &stale, nil
}

func TestChargeUsesLockedCardInsteadOfStaleRead(t *testing.T) {
	repo := newGiftCardRepoStub()
	card := giftCardForCompany("CODE", 50, "ACTIVE")
	repo.put("tenant-1", card)
	svc := newGiftCardService(staleCardReadRepo{repo})
	if err := svc.ChargeCardByID(giftCardCompanyCtx(), "tenant-1", card.ID, redeemToken(t, card.ID), 25, "SALE", "sale-1"); err != nil {
		t.Fatalf("charge rejected a funded card after a stale read: %v", err)
	}
	if card.CurrentBalance != 25 || repo.chargeCalls != 1 || len(repo.ledgers) != 1 {
		t.Fatalf("charge balance=%v calls=%d ledger rows=%d", card.CurrentBalance, repo.chargeCalls, len(repo.ledgers))
	}
}

func TestChargeReplayBeforeCurrentCardState(t *testing.T) {
	for _, state := range []struct {
		name    string
		status  string
		balance float64
		expired bool
	}{
		{"spent card", "EXHAUSTED", 0, false},
		{"remaining balance below original charge", "ACTIVE", 10, false},
		{"expired after charge", "ACTIVE", 50, true},
		{"cancelled after charge", "CANCELLED", 50, false},
	} {
		t.Run(state.name, func(t *testing.T) {
			repo := newGiftCardRepoStub()
			card := giftCardForCompany("CODE", state.balance, state.status)
			if state.expired {
				past := time.Now().AddDate(0, 0, -1)
				card.ExpiresAt = &past
			}
			repo.put("tenant-1", card)
			repo.ledgers = append(repo.ledgers, &types.GiftCardLedger{
				GiftCardID: card.ID, TransactionType: "REDEEM", Amount: -25,
				ReferenceType: "SALE", ReferenceID: "sale-1",
			})
			svc := newGiftCardService(repo)
			token := redeemToken(t, card.ID)
			ctx := giftCardCompanyCtx()
			if err := svc.ChargeCardByID(ctx, "tenant-1", card.ID, token, 25, "SALE", "sale-1"); err != nil {
				t.Fatalf("completed charge replay rejected current card state: %v", err)
			}
			if err := svc.ChargeCardByID(ctx, "tenant-1", card.ID, token, 26, "SALE", "sale-1"); !apperr.IsConflict(err) {
				t.Fatalf("different replay amount must conflict: %v", err)
			}
			if repo.chargeCalls != 0 || len(repo.ledgers) != 1 || card.CurrentBalance != state.balance || card.Status != state.status {
				t.Fatalf("replay changed the card: %#v, charged=%d, ledgers=%d", card, repo.chargeCalls, len(repo.ledgers))
			}
		})
	}
}
