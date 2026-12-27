package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RecognizeDueRevenue recognises a company's schedule lines due by its
// local day at now, each in its own transaction: Dr deferred revenue, Cr the
// line's revenue account (a credit note's line the other way), dated the
// line's recognition day, or the company's today when that day's period is
// closed. A line is recognised once (its journal's dedupe key and the line's
// status, checked under its lock), so a rerun or a concurrent run adds
// nothing. It returns the number of lines recognised.
func (s *DefaultService) RecognizeDueRevenue(ctx context.Context, tenantID, companyID string, now time.Time) (int, error) {
	store, err := s.revenueSchedules()
	if err != nil {
		return 0, err
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	today := localAccountingDay(now, s.companyLocation(ctx, companyID))
	const page = 200
	recognised, failed := 0, 0
	skip := map[string]bool{}
	for {
		limit := page + len(skip)
		ids, err := store.DueRevenueScheduleLineIDs(ctx, tenantID, companyID, today, limit)
		if err != nil {
			return recognised, fmt.Errorf("list due revenue: %w", err)
		}
		for _, id := range ids {
			if skip[id] {
				continue
			}
			done, err := s.recognizeRevenueLine(ctx, store, tenantID, companyID, id, today)
			if err != nil {
				failed++
				skip[id] = true
				logging.InfraEvent(ctx, slog.LevelError, "finance.revenue_recognition.line_failed",
					logging.ErrorAttr(err),
					slog.String("tenant_id", tenantID),
					slog.String("company_id", companyID),
					slog.String("line_id", id),
				)
				continue
			}
			if done {
				recognised++
			} else {
				// Held by another run, or no longer due.
				skip[id] = true
			}
		}
		// A full page always recognises or skips at least page lines, so this ends.
		if len(ids) < limit {
			break
		}
	}
	if failed > 0 {
		return recognised, fmt.Errorf("%d revenue schedule line(s) could not be recognized", failed)
	}
	return recognised, nil
}

func (s *DefaultService) recognizeRevenueLine(ctx context.Context, store revenueScheduleStore, tenantID, companyID, id string, today time.Time) (bool, error) {
	done := false
	err := s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		done = false
		line, err := store.LockRevenueScheduleLine(txCtx, tenantID, companyID, id)
		if err != nil {
			return fmt.Errorf("lock revenue schedule line: %w", err)
		}
		if line == nil || line.Status != revenueLinePending || line.RecognitionDate.After(today) {
			return nil
		}
		// A month whose period is closed is recognised on the company's today.
		date := line.RecognitionDate
		if _, err := s.checkPostingPeriod(txCtx, tenantID, companyID, date); err != nil {
			if !apperr.IsBadRequest(err) {
				return err
			}
			date = today
		}
		number, center := "", ""
		if invoice, err := hookRow(s.Repo().Get(txCtx, "Invoice", line.InvoiceID)); err != nil {
			return err
		} else if invoice != nil {
			number, center = crud.Stringify(invoice["invoice_number"]), crud.Stringify(invoice["cost_center_id"])
		}
		amount := math.Abs(line.Amount)
		period := line.PeriodStart.Format(time.DateOnly) + " – " + line.PeriodEnd.Format(time.DateOnly)
		debit := types.TransactionLedger{AccountID: line.DeferredAccountID, AccountType: deferredRevenueSymbol, Debit: amount}
		credit := types.TransactionLedger{AccountID: line.RevenueAccountID, AccountType: "revenue", Credit: amount}
		note := "Revenue recognized for invoice " + number + " (" + period + ")"
		if line.Amount < 0 {
			debit = types.TransactionLedger{AccountID: line.RevenueAccountID, AccountType: "revenue", Debit: amount}
			credit = types.TransactionLedger{AccountID: line.DeferredAccountID, AccountType: deferredRevenueSymbol, Credit: amount}
			note = "Credited revenue for invoice " + number + " (" + period + ")"
		}
		debit.Notes, credit.Notes = note, note
		debit.CostCenterID, credit.CostCenterID = center, center
		journalID, err := s.postRevenueJournal(txCtx, tenantID, companyID, revenueJournal{
			Type: "revenue_recognition", Key: documentJournalKey(revenueRecognitionKey, line.ID),
			ReferenceID: line.InvoiceID, ReferenceNumber: number, Date: date,
			Description: note,
			Entries:     []types.TransactionLedger{debit, credit},
		})
		if err != nil {
			return err
		}
		if err := store.MarkRevenueScheduleLineRecognized(txCtx, tenantID, companyID, line.ID, journalID); err != nil {
			return fmt.Errorf("mark revenue schedule line recognized: %w", err)
		}
		done = true
		return nil
	})
	return done, err
}

// GetRevenueSchedule reads a revenue schedule: one invoice's, a
// subscription's invoices', or the company's from a day on.
func (s *DefaultService) GetRevenueSchedule(ctx context.Context, req types.GetRevenueScheduleRequest) (*types.RevenueSchedule, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if resolved.CompanyID == "" {
		return nil, apperr.Validation("select a company to read its revenue schedule")
	}
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	store, err := s.revenueSchedules()
	if err != nil {
		return nil, err
	}
	limit := req.Limit
	if limit <= 0 || limit > 500 {
		limit = 120
	}
	out := &types.RevenueSchedule{Lines: []types.RevenueScheduleLine{}}
	if out.Currency, err = s.companyBaseCurrency(ctx, tenantID, companyID); err != nil {
		return nil, err
	}
	var invoiceIDs []string
	switch {
	case strings.TrimSpace(req.InvoiceID) != "":
		invoiceIDs = []string{strings.TrimSpace(req.InvoiceID)}
	case strings.TrimSpace(req.SubscriptionID) != "":
		rows, err := s.Repo().ListData(ctx, "Invoice", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "subscription_id": strings.TrimSpace(req.SubscriptionID),
			"revenue_recognition": revenueRecognitionDeferred, "__skip_total": true, "__fields": []string{"id"},
		}, 500, 0)
		if err != nil {
			return nil, err
		}
		invoiceIDs = []string{}
		for _, r := range rows {
			invoiceIDs = append(invoiceIDs, crud.Stringify(r["id"]))
		}
	}
	var lines []types.RevenueScheduleLine
	if invoiceIDs != nil {
		if lines, err = store.RevenueScheduleLinesOfInvoices(ctx, tenantID, companyID, invoiceIDs); err != nil {
			return nil, err
		}
		if len(lines) > limit {
			lines = lines[:limit]
		}
	} else {
		from := localAccountingDay(time.Now(), s.companyLocation(ctx, companyID)).AddDate(0, -1, 0)
		if d, ok := parseServiceDate(req.From); ok {
			from = d
		}
		if lines, err = store.RevenueScheduleLinesFrom(ctx, tenantID, companyID, from, limit); err != nil {
			return nil, err
		}
	}
	totals, err := store.RevenueScheduleTotals(ctx, tenantID, companyID, invoiceIDs)
	if err != nil {
		return nil, err
	}
	decimals := money.Decimals(out.Currency)
	out.Deferred = money.Round(totals[revenueLinePending], decimals)
	out.Recognized = money.Round(totals[revenueLineRecognized], decimals)
	out.Cancelled = money.Round(totals[revenueLineCancelled]+totals[revenueLineReversed], decimals)
	if lines != nil {
		out.Lines = lines
	}
	return out, nil
}
