package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/taxreturn"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// earlierPeriodAdjustments is the output and input tax posted into periods
// already filed, after their returns were: a bill entered late, an invoice
// voided in its own month. No return shows it otherwise, so the return
// starting on start declares it. It is what the ledger holds for the earlier
// filed periods less what their returns declared, which a later return's own
// adjustments are part of, so each late posting is declared once. A return
// filed after one of a later period declares none: that one took what there
// was, and the next takes what has come since. Returns filed before
// settlements were booked declare nothing here and are left out.
// The ledger is read on the accounts those returns were settled on as well as
// on today's: after a change of tax account the earlier tax is still on the old.
func (s *DefaultReportService) earlierPeriodAdjustments(ctx context.Context, resolved tenant.ResolvedScope, start time.Time, decimals int) (output, input float64, err error) {
	profile, err := s.financeLookup.PostingAccounts(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return 0, 0, fmt.Errorf("posting accounts: %w", err)
	}
	outputs, inputs := map[string]bool{profile[postingOutputTax]: true}, map[string]bool{profile[postingInputTax]: true}
	var periods []taxreturn.Period
	pageSize := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.repo.List(ctx, "TaxReport", map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
			"deleted_at": nil, "__skip_total": true,
		}, pageSize, offset)
		if err != nil {
			return 0, 0, fmt.Errorf("list tax reports: %w", err)
		}
		for _, row := range rows {
			if conv.ToTime(row["submitted_at"]).IsZero() || crud.Stringify(row["report_type"]) == taxreturn.Withholding {
				continue
			}
			period := taxreturn.Period{Start: taxreturn.Day(conv.ToTime(row["period_start"])), End: taxreturn.Day(conv.ToTime(row["period_end"]))}
			if period.Start.After(start) {
				return 0, 0, nil
			}
			if !period.End.Before(start) {
				continue
			}
			periods = append(periods, period)
			output -= conv.ToFloat64(row["output_tax_due"])
			input -= conv.ToFloat64(row["input_tax_due"])
			settled, err := conv.JSONObject(row["raw_payload"])
			if err != nil {
				return 0, 0, fmt.Errorf("read tax report %s: %w", crud.Stringify(row["report_code"]), err)
			}
			outputs[crud.Stringify(settled[taxreturn.OutputAccountKey])] = true
			inputs[crud.Stringify(settled[taxreturn.InputAccountKey])] = true
		}
		if int32(len(rows)) < pageSize {
			break
		}
	}
	if len(periods) == 0 {
		return 0, 0, nil
	}
	accounts := slices.Concat(slices.Collect(maps.Keys(outputs)), slices.Collect(maps.Keys(inputs)))
	for _, p := range taxreturn.Merge(periods) {
		sources, err := s.taxLedgerSources(ctx, resolved, p.Start.Format(time.DateOnly), p.End.Format(time.DateOnly), accounts...)
		if err != nil {
			return 0, 0, err
		}
		for _, src := range sources {
			switch {
			case outputs[src.AccountID]:
				output += src.Credit - src.Debit
			case inputs[src.AccountID]:
				input += src.Debit - src.Credit
			}
		}
	}
	return money.Round(output, decimals), money.Round(input, decimals), nil
}

// taxLedgerSources sums the tax accounts' posted lines over a window per
// source document, without the entries that settle or pay a filed return: they
// move tax already declared, and counted in the period they are dated in they
// would lower the next return by what the last one paid.
func (s *DefaultReportService) taxLedgerSources(ctx context.Context, resolved tenant.ResolvedScope, from, to string, accounts ...string) ([]plugincaps.FinanceLedgerSourceRow, error) {
	accounts = slices.DeleteFunc(slices.Clone(accounts), func(id string) bool { return id == "" })
	rows, err := s.financeLookup.AggregateLedgerSources(ctx, resolved.TenantID, resolved.CompanyID, from, to, accounts)
	if err != nil {
		return nil, fmt.Errorf("aggregate tax ledger: %w", err)
	}
	return slices.DeleteFunc(rows, func(row plugincaps.FinanceLedgerSourceRow) bool { return taxreturn.IsSettlement(row.Source) }), nil
}
