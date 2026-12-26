package onlinepay

import (
	"context"
	"errors"
	"strings"

	"github.com/shopspring/decimal"
)

// Takes reports whether the company in ctx takes a payment of amount for
// purpose: its account is set up for it, and the provider can charge the amount.
func (s *Service) Takes(ctx context.Context, purpose string, amount decimal.Decimal, currency string) (bool, error) {
	account, err := s.load(ctx)
	if err != nil || account == nil || !account.takes(purpose) {
		return false, err
	}
	provider := s.providers[account.provider]
	if provider == nil {
		return false, nil
	}
	_, err = provider.Minor(amount, strings.ToUpper(strings.TrimSpace(currency)))
	return err == nil, nil
}

// Close ends the open payment of a record, so that nothing can be paid for it
// any more. It reports true when the payment turned out to have been made: its
// Settler recorded it. An error is a payment that may still be open.
func (s *Service) Close(ctx context.Context, purpose, referenceID string) (bool, error) {
	if s == nil || s.pool == nil {
		return false, nil
	}
	open, err := s.openFor(ctx, purpose, referenceID)
	if err != nil || open == nil {
		return false, err
	}
	account, err := s.load(ctx)
	if err != nil {
		return false, err
	}
	if account == nil {
		if open.SessionID != "" {
			return false, errUnavailable
		}
		_, err := s.set(ctx, open.ID, `status = 'expired'`, `status = 'created' AND provider_session_id IS NULL`)
		return false, err
	}
	provider, key, err := s.keys(ctx, account)
	if err != nil {
		return false, err
	}
	switch err := s.retire(ctx, provider, key, open); {
	case err == nil:
		return false, nil
	case errors.Is(err, errJustPaid):
		return true, nil
	default:
		return false, err
	}
}
