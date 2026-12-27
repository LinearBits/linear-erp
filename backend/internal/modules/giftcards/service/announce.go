package service

import (
	"context"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// The money on a card moves in SQL, so each move is announced here, with the
// card as it is afterwards. A rule of the company may refuse a card, a top-up, a
// replacement and the end of an unused balance. What a sale or its void does to a
// card follows from a record the rules have judged, and a card past its date is a
// fact: these are announced under rulehooks.Settled.

// withoutCardNumber keeps the number out of what is told about a card: with the
// PIN it is as good as the money. "code" has the end of it, for people.
func withoutCardNumber(_ context.Context, payload map[string]any) {
	if number := strings.TrimSpace(crud.Stringify(payload["card_number"])); number != "" {
		payload["code"] = maskCode(number)
	}
	delete(payload, "card_number")
}

// announceCard tells what a write made of a card. was is the card before it.
func (s *DefaultService) announceCard(ctx context.Context, was types.GiftCard) error {
	row, err := s.Repo().Get(ctx, "GiftCard", was.ID)
	if err != nil {
		return err
	}
	before := map[string]any{}
	maps.Copy(before, row)
	before["balance"], before["status"] = was.CurrentBalance, was.Status
	return crud.PublishUpdated(ctx, "GiftCard", was.ID, before, row)
}

// publishCardEvent publishes a gift card's issue or redemption in the
// transaction that recorded it, as the change it made to the card. oldStatus is
// the status of a card that was there before.
func (s *DefaultService) publishCardEvent(
	ctx context.Context,
	eventType events.Type,
	change, oldStatus string,
	card *types.GiftCard,
	amount float64,
	referenceType, referenceID string,
) error {
	row, err := s.Repo().Get(ctx, "GiftCard", card.ID)
	if err != nil {
		return err
	}
	payload := map[string]any{}
	maps.Copy(payload, row)
	maps.Copy(payload, map[string]any{
		"gift_card_id":    card.ID,
		"card_number":     card.Code,
		"amount":          amount,
		"current_balance": card.CurrentBalance,
		"currency":        card.Currency,
		"status":          card.Status,
		"customer_id":     card.CustomerID,
		"reference_type":  referenceType,
		"reference_id":    referenceID,
	})
	return s.PublishEventTx(ctx, eventType, card.TenantID, card.CompanyID, card.ID,
		events.MarkRecordChange(payload, change, oldStatus, card.Status))
}
