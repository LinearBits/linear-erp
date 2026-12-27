package service

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/taxreturn"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const postingWithholdingPayable = "withholding_tax_payable"

// withholdingFigures is what a withholding return declares: everything the
// ledger holds as deducted from suppliers up to the last day of the period,
// less what earlier filed returns declared. What was deducted before the
// period and never declared, such as a payment entered late, is the return's
// adjustment, so all of it is declared once.
func (s *DefaultReportService) withholdingFigures(ctx context.Context, resolved tenant.ResolvedScope, start, end time.Time) (map[string]any, error) {
	profile, err := s.financeLookup.PostingAccounts(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, fmt.Errorf("posting accounts: %w", err)
	}
	if profile[postingWithholdingPayable] == "" {
		return nil, apperr.Validation("Choose the account of withholding tax owed for suppliers first (Settings, Finance, Default accounts).")
	}
	accounts := []string{profile[postingWithholdingPayable]}
	var declared float64
	pageSize := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.repo.List(ctx, "TaxReport", map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "report_type": taxreturn.Withholding,
			"deleted_at": nil, "__skip_total": true,
		}, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list withholding returns: %w", err)
		}
		for _, row := range rows {
			if conv.ToTime(row["submitted_at"]).IsZero() {
				continue
			}
			if taxreturn.Day(conv.ToTime(row["period_start"])).After(end) {
				return nil, apperr.Conflict(fmt.Sprintf("Return %s is for a later period and already declares what was deducted before it.", crud.Stringify(row["report_code"])))
			}
			declared += conv.ToFloat64(row["output_tax_due"])
			settled, err := conv.JSONObject(row["raw_payload"])
			if err != nil {
				return nil, fmt.Errorf("read tax report %s: %w", crud.Stringify(row["report_code"]), err)
			}
			if account := crud.Stringify(settled[taxreturn.OutputAccountKey]); account != "" {
				accounts = append(accounts, account)
			}
		}
		if int32(len(rows)) < pageSize {
			break
		}
	}
	withheld := func(from string) (float64, error) {
		sources, err := s.taxLedgerSources(ctx, resolved, from, end.Format(time.DateOnly), accounts...)
		if err != nil {
			return 0, err
		}
		var total float64
		for _, src := range sources {
			total += src.Credit - src.Debit
		}
		return total, nil
	}
	everything, err := withheld("")
	if err != nil {
		return nil, err
	}
	inPeriod, err := withheld(start.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	decimals, err := s.companyDecimals(ctx, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	due, own := money.Round(everything-declared, decimals), money.Round(inPeriod, decimals)
	return map[string]any{
		"total_sales": 0.0, "taxable_sales": 0.0, "tax_collected": own, "total_purchases": 0.0, "tax_paid": 0.0, "net_tax": own,
		"adjustment_output_tax": money.Round(due-own, decimals), "adjustment_input_tax": 0.0,
		"output_tax_due": due, "input_tax_due": 0.0, "amount_due": due,
	}, nil
}
