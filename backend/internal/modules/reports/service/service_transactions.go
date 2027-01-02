package service

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// postedJournalStatuses are the journal states whose lines are in the ledger
// (finance postedLedgerJoin).
var postedJournalStatuses = []string{"posted", "reversed"}

// GetTransactionReport returns the ledger lines of posted journals dated in
// the report window.
func (s *DefaultReportService) GetTransactionReport(
	ctx context.Context,
	req types.ReportRequest,
) (*types.TransactionReportResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetTransactionReport")
	defer span.End()
	ctx = logging.WithOperation(ctx, "reports", "GetTransactionReport")
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	scope, resolved, err := s.buildScopeFilters(ctx, req)
	if err != nil {
		return nil, logging.LogAndReturn(
			ctx,
			"reports.transactions.scope_filter_failed",
			fmt.Errorf("build scope filters: %w", err),
		)
	}
	if resolved.CompanyID == "" {
		return nil, apperr.Validation("company_id is required")
	}

	// A journal's date is its accounting day (a DATE in the company's
	// timezone), as in finance AggregateLedgers.
	journalFilters := map[string]any{"status": map[string]any{"$in": postedJournalStatuses}}
	for k, v := range scope {
		journalFilters[k] = v
	}
	loc := s.companyLocation(ctx, resolved.CompanyID)
	rng := map[string]any{}
	if from, ok := dayStart(req.DateFrom, loc); ok {
		rng["$gte"] = from.Format(time.DateOnly)
	}
	if to, ok := dayStart(req.DateTo, loc); ok {
		rng["$lte"] = to.Format(time.DateOnly)
	}
	if len(rng) > 0 {
		journalFilters["journal_date"] = rng
	}
	journals, incomplete, err := s.listAll(ctx, "JournalEntry", journalFilters)
	if err != nil {
		return nil, logging.LogAndReturn(
			ctx,
			"reports.transactions.list_journals_failed",
			fmt.Errorf("list journals: %w", err),
		)
	}
	journalIDs := make([]any, 0, len(journals))
	journalTypes := make(map[string]string, len(journals))
	for _, j := range journals {
		if id := crud.Stringify(j["id"]); id != "" {
			journalIDs = append(journalIDs, id)
			journalTypes[id] = crud.Stringify(j["journal_type"])
		}
	}

	maxRows := reportMaxRows
	transactions := make([]map[string]any, 0)
	for start := 0; start < len(journalIDs); start += productLookupChunk {
		end := min(start+productLookupChunk, len(journalIDs))
		lineFilters := map[string]any{"journal_id": map[string]any{"$in": journalIDs[start:end]}}
		for k, v := range scope {
			lineFilters[k] = v
		}
		lines, capped, err := s.listAll(ctx, "TransactionLedger", lineFilters)
		if err != nil {
			return nil, logging.LogAndReturn(
				ctx,
				"reports.transactions.list_failed",
				fmt.Errorf("list transactions: %w", err),
			)
		}
		for _, line := range lines {
			line["journal_type"] = journalTypes[crud.Stringify(line["journal_id"])]
		}
		transactions = append(transactions, lines...)
		if capped || int64(len(transactions)) >= maxRows {
			if int64(len(transactions)) > maxRows {
				transactions = transactions[:maxRows]
			}
			incomplete = true
			break
		}
	}

	resp := &types.TransactionReportResponse{
		Rows:       transactions,
		Total:      int64(len(transactions)),
		Incomplete: incomplete,
		DateFrom:   req.DateFrom,
		DateTo:     req.DateTo,
	}

	return resp, nil
}
