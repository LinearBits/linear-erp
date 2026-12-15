package seed

import (
	"context"
	"fmt"
)

// refreshPartyBalancesForSeed sets every customer's and supplier's balance
// from their open items (party_open_balance), as finance does when it posts
// their documents. Outside the development profile it sets only the parties
// this run inserted, so a rerun never changes a live balance.
func (s *Seeder) refreshPartyBalancesForSeed(ctx context.Context) error {
	if _, err := s.exec.Exec(ctx, `UPDATE customers SET account_balance = round(party_open_balance(tenant_id, company_id, 'receivable', id), 2)
		WHERE deleted_at IS NULL AND company_id IS NOT NULL AND ($1::text[] IS NULL OR id::text = ANY($1::text[]))`,
		s.seededRowFilter("customers")); err != nil {
		return fmt.Errorf("customer balances: %w", err)
	}
	if _, err := s.exec.Exec(ctx, `UPDATE vendors SET current_balance = round(party_open_balance(tenant_id, company_id, 'payable', id), 2)
		WHERE company_id IS NOT NULL AND ($1::text[] IS NULL OR id::text = ANY($1::text[]))`,
		s.seededRowFilter("vendors")); err != nil {
		return fmt.Errorf("supplier balances: %w", err)
	}
	return nil
}
