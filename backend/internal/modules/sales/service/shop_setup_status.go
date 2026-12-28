package service

import (
	"context"

	"errors"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetShopSetupStatus tells the till what the shop's setup leaves undone
// that changes what a sale books: no default tax zone (lines without a rate
// of their own are sold without tax), and sale journals the ledger refused
// (queued until the posting accounts, period or rate are fixed), with the
// latest refusal.
func (s *DefaultService) GetShopSetupStatus(ctx context.Context, _ struct{}) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, apperr.Validation("a company is required")
	}
	table, err := s.taxCalc.TaxRates(ctx)
	if err != nil {
		return nil, saleTaxError(ctx, err)
	}
	out := map[string]any{
		"tax_zone_configured":   table.HasDefaultZone,
		"pending_sale_journals": int64(0),
		"journal_error":         "",
	}
	port, err := s.journalRequests(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return out, nil // no accounting: nothing waits for the ledger here
	}
	if err != nil {
		return nil, err
	}
	rows, total, err := port.ListRequests(ctx, saleJournalSources, types.JournalPostingPending, 1, 0)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "sales.shop_setup.journal_queue_failed", "sales.service", "get_shop_setup_status", err)
	}
	out["pending_sale_journals"] = total
	if len(rows) > 0 {
		out["journal_error"] = rows[0].LastError
	}
	return out, nil
}
