package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// shownPointsMoves is how many of the last changes a customer reads.
const shownPointsMoves = 20

var _ plugincaps.CustomerPointsPort = (*DomainService)(nil)

// CustomerPoints is the customer's balance and what last changed it.
func (d *DomainService) CustomerPoints(ctx context.Context, customerID string) (*plugincaps.CustomerPoints, error) {
	accounts, err := d.deps.CRUD.QueryEntityData(ctx, "LoyaltyAccount", plugincaps.QueryPageParams{
		Filters: map[string]any{"customer_id": customerID, "archived": false, "voided": false}, Limit: 1,
	})
	if err != nil {
		return nil, fmt.Errorf("read a customer's points: %w", err)
	}
	if len(accounts) == 0 {
		return nil, nil
	}
	moves, err := d.deps.CRUD.QueryEntityData(ctx, "LoyaltyLedger", plugincaps.QueryPageParams{
		Filters: map[string]any{"customer_id": customerID}, Sort: "-created_at", Limit: shownPointsMoves,
	})
	if err != nil {
		return nil, fmt.Errorf("read a customer's points: %w", err)
	}
	out := &plugincaps.CustomerPoints{
		Points: conv.ToFloat64(accounts[0]["total_points"]), Tier: strings.TrimSpace(conv.AsString(accounts[0]["tier"])),
		Changes: make([]plugincaps.CustomerPointsMove, 0, len(moves)),
	}
	for _, move := range moves {
		out.Changes = append(out.Changes, plugincaps.CustomerPointsMove{
			At: conv.ToTime(move["created_at"]), Points: conv.ToFloat64(move["points"]),
			Why: whyPointsMoved(conv.AsString(move["transaction_type"]), conv.AsString(move["reference_type"])),
		})
	}
	return out, nil
}

func whyPointsMoved(kind, reference string) string {
	switch kind {
	case "EARN":
		if reference == WelcomeReference {
			return "Welcome points"
		}
		return "Earned"
	case "REDEEM":
		return "Used"
	case returnTransactionType:
		return "Taken back for a return"
	case returnRestoreTransactionType:
		return "Given back for a return"
	}
	return "Corrected"
}
