package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// negativeStockCostAccount takes the cost difference on oversold units: they
// were sold, and their cost of goods sold was booked at the old cost.
const negativeStockCostAccount = "cost_of_goods_sold"

// postNegativeStockCostVariance keeps the inventory account equal to the
// stock valuation when a receipt fills oversold stock. The oversold units left
// the inventory account at the old average cost, and the receipt debits it at
// its own cost, but the units on hand afterwards are valued at the receipt's
// cost only: variance (oversold units filled × (receipt cost − old cost)) is
// moved between the inventory account and cost of goods sold. Once per
// movement; without the finance plugin nothing is posted.
func (s *DefaultService) postNegativeStockCostVariance(ctx context.Context, scope tenant.ResolvedScope, cmd stockMutationCommand, variance float64) error {
	if s.finance == nil || variance == 0 {
		return nil
	}
	repo := s.deps.CRUD
	decimals, err := plugincaps.CompanyDecimals(ctx, repo, scope.CompanyID)
	if err != nil {
		return err
	}
	amount := money.Round(variance, decimals)
	if amount == 0 {
		return nil
	}
	accounts, err := plugincaps.InventoryAccounts(ctx, repo, scope.TenantID, scope.CompanyID, []string{cmd.ProductID})
	if err != nil {
		return fmt.Errorf("classify received product: %w", err)
	}
	desc := "Cost difference on oversold stock received"
	if number := strings.TrimSpace(cmd.ReferenceNumber); number != "" {
		desc += " (" + number + ")"
	}
	var lines []plugincaps.JournalLine
	if amount > 0 {
		lines = plugincaps.InventoryJournalLines([]plugincaps.ProductValue{{ProductID: cmd.ProductID, Value: amount}},
			accounts, amount, decimals, false, desc)
		lines = append(lines, plugincaps.JournalLine{AccountID: negativeStockCostAccount, Debit: amount, Description: desc})
	} else {
		lines = plugincaps.InventoryJournalLines([]plugincaps.ProductValue{{ProductID: cmd.ProductID, Value: -amount}},
			accounts, -amount, decimals, true, desc)
		lines = append(lines, plugincaps.JournalLine{AccountID: negativeStockCostAccount, Credit: -amount, Description: desc})
	}
	_, err = plugincaps.PostJournalSideEffect(ctx, s.finance, plugincaps.JournalSideEffectConfig{
		CompanyID:     scope.CompanyID,
		Description:   desc,
		DedupeKey:     strings.Join([]string{"inventory-oversold-cost", cmd.ReferenceType, cmd.ReferenceID, cmd.ProductID, cmd.VariantID, cmd.WarehouseID}, ":"),
		ReferenceType: cmd.ReferenceType,
		ReferenceID:   cmd.ReferenceID,
		Lines:         lines,
		CostSource:    plugincaps.CostSource{WarehouseID: cmd.WarehouseID},
	})
	return err
}
