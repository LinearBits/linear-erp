package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const (
	defaultReviewDays  = 90
	minReviewDays      = 30
	maxReviewDays      = 365
	defaultReviewFlags = 100
	maxReviewFlags     = 500
	// reviewHistoryDays is how far before the window journals are read to
	// learn what each account usually takes.
	reviewHistoryDays = 365
)

var (
	reviewJournalFields = []string{"id", "journal_number", "description", "status", "journal_date", "posted_at", "created_at", "posted_by", "is_auto_generated", "dedupe_key", "journal_type", "voided", "reference_type", "reference_id"}
	reviewLineFields    = []string{"id", "journal_id", "account_id", "debit", "credit"}
	reviewAccountFields = []string{"id", "account_code", "account_name"}
)

// LedgerReviewRequest is the payload of getLedgerAnomalies. Left out, the
// review covers the last 90 days and lists the 100 journals that most need a
// second look.
type LedgerReviewRequest struct {
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
	// Days is the length of the window ending today (30 to 365).
	Days int `json:"days"`
	// Limit caps the journals listed (1 to 500).
	Limit int `json:"limit"`
}

// LedgerReview is the posted journals of a window worth a second look.
type LedgerReview struct {
	AsOf    string         `json:"as_of"`
	From    string         `json:"from"`
	Days    int            `json:"days"`
	Summary AnomalySummary `json:"summary"`
	// Flags come most pressing first, cut to the limit.
	Flags []LedgerFlag `json:"flags"`
	// Benford is nil when the window holds too few amounts to test.
	Benford   *BenfordTest `json:"benford"`
	Truncated bool         `json:"truncated"`
	// Incomplete: the ledger holds more than one review reads, so part of
	// the window or of its history was left out.
	Incomplete bool `json:"incomplete"`
}

// GetLedgerAnomalies reads the posted journals of the window against the
// year before it and puts forward the ones worth a second look (see
// DetectAnomalies), with a first-digit test of the window's amounts (see
// BenfordOf). It reads; it changes no journal, and a journal it lists is a
// question, not an error.
func (s *DefaultReportService) GetLedgerAnomalies(ctx context.Context, req LedgerReviewRequest) (*LedgerReview, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetLedgerAnomalies")
	defer span.End()
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	days, limit := req.Days, req.Limit
	if days == 0 {
		days = defaultReviewDays
	}
	if days < minReviewDays || days > maxReviewDays {
		return nil, apperr.Validation(fmt.Sprintf("days must be from %d to %d", minReviewDays, maxReviewDays))
	}
	if limit == 0 {
		limit = defaultReviewFlags
	}
	if limit < 1 || limit > maxReviewFlags {
		return nil, apperr.Validation(fmt.Sprintf("limit must be from 1 to %d", maxReviewFlags))
	}
	ctx = logging.WithOperation(ctx, "reports", "GetLedgerAnomalies")
	scope, resolved, err := s.buildScopeFilters(ctx, types.ReportRequest{TenantID: req.TenantID, CompanyID: req.CompanyID})
	if err != nil {
		return nil, err
	}
	if resolved.CompanyID == "" {
		return nil, apperr.Validation("company_id is required")
	}
	loc := s.companyLocation(ctx, resolved.CompanyID)
	today := calendarDay(time.Now(), loc)
	// The window is days long with today its last day.
	from := today.AddDate(0, 0, 1-days)
	out := &LedgerReview{AsOf: today.Format(time.DateOnly), From: from.Format(time.DateOnly), Days: days, Flags: []LedgerFlag{}}

	// The window first: it is what is judged. Its history is read after, and
	// is the part to go short when the ledger is larger than one review reads.
	var journals []LedgerJournal
	for _, span := range []map[string]any{
		{"$gte": from.Format(time.DateOnly), "$lte": today.Format(time.DateOnly)},
		{"$gte": from.AddDate(0, 0, -reviewHistoryDays).Format(time.DateOnly), "$lt": from.Format(time.DateOnly)},
	} {
		read, capped, err := s.reviewJournals(ctx, scope, span, loc)
		if err != nil {
			return nil, err
		}
		journals = append(journals, read...)
		out.Incomplete = out.Incomplete || capped
	}

	MarkUndone(journals)
	flags, summary := DetectAnomalies(journals, from, today)
	out.Summary, out.Benford = summary, BenfordOf(journals, from, today)
	if len(flags) > limit {
		flags, out.Truncated = flags[:limit], true
	}
	if err := s.nameLedgerAccounts(ctx, scope, flags); err != nil {
		return nil, err
	}
	out.Flags = flags
	return out, nil
}

// reviewJournals reads the posted journals dated in span with their ledger
// lines. capped is true when there were more than one read holds.
func (s *DefaultReportService) reviewJournals(ctx context.Context, scope map[string]any, span map[string]any, loc *time.Location) ([]LedgerJournal, bool, error) {
	filters := map[string]any{
		"status": map[string]any{"$in": postedJournalStatuses}, "journal_date": span, "__fields": reviewJournalFields,
	}
	for k, v := range scope {
		filters[k] = v
	}
	rows, capped, err := s.listAll(ctx, "JournalEntry", filters)
	if err != nil {
		return nil, false, err
	}
	journals := make([]LedgerJournal, 0, len(rows))
	index := make(map[string]int, len(rows))
	ids := make([]any, 0, len(rows))
	for _, row := range rows {
		id := crud.Stringify(row["id"])
		date, dated := rowDay(row, loc, "journal_date")
		if id == "" || !dated || conv.ToBool(row["voided"]) {
			continue
		}
		journal := LedgerJournal{
			ID: id, Number: crud.Stringify(row["journal_number"]), Date: date,
			Description: strings.TrimSpace(crud.Stringify(row["description"])),
			PostedBy:    crud.Stringify(row["posted_by"]),
			Manual:      !conv.ToBool(row["is_auto_generated"]) && strings.TrimSpace(crud.Stringify(row["dedupe_key"])) == "",
			Reversal: strings.EqualFold(crud.Stringify(row["journal_type"]), "reversal") ||
				strings.EqualFold(crud.Stringify(row["status"]), "reversed"),
		}
		journal.Posted, _ = rowDay(row, loc, "posted_at", "created_at")
		if kind, ref := strings.ToLower(strings.TrimSpace(crud.Stringify(row["reference_type"]))), strings.TrimSpace(crud.Stringify(row["reference_id"])); kind != "" && ref != "" {
			if strings.EqualFold(crud.Stringify(row["journal_type"]), "reversal") {
				journal.Undoes = kind + ":" + ref
			} else {
				journal.Document = kind + ":" + ref
			}
		}
		index[id] = len(journals)
		journals = append(journals, journal)
		ids = append(ids, id)
	}
	var read int64
	for chunk := range slices.Chunk(ids, productLookupChunk) {
		lineFilters := map[string]any{"journal_id": map[string]any{"$in": chunk}, "__fields": reviewLineFields}
		for k, v := range scope {
			lineFilters[k] = v
		}
		lines, more, err := s.listAll(ctx, "TransactionLedger", lineFilters)
		if err != nil {
			return nil, false, err
		}
		for _, line := range lines {
			if i, ok := index[crud.Stringify(line["journal_id"])]; ok {
				journals[i].Lines = append(journals[i].Lines, LedgerLine{
					AccountID: crud.Stringify(line["account_id"]),
					Debit:     conv.ToFloat64(line["debit"]), Credit: conv.ToFloat64(line["credit"]),
				})
			}
		}
		read += int64(len(lines))
		capped = capped || more
		// Past ten times the row limit the review has what it can use.
		if read > 10*reportMaxRows {
			return journals, true, nil
		}
	}
	return journals, capped, nil
}

// nameLedgerAccounts fills in the names of the accounts the reasons point at. An
// account deleted since keeps its id without a name.
func (s *DefaultReportService) nameLedgerAccounts(ctx context.Context, scope map[string]any, flags []LedgerFlag) error {
	seen := map[string]bool{}
	var ids []any
	for _, flag := range flags {
		for _, reason := range flag.Reasons {
			for _, id := range []string{reason.AccountID, reason.OtherAccountID} {
				if id != "" && !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.lookup(ctx, scope, "Account", "id", ids, reviewAccountFields)
	if err != nil {
		return err
	}
	names := make(map[string]string, len(rows))
	for _, row := range rows {
		code, name := strings.TrimSpace(crud.Stringify(row["account_code"])), strings.TrimSpace(crud.Stringify(row["account_name"]))
		names[crud.Stringify(row["id"])] = strings.TrimSpace(code + " " + name)
	}
	for i := range flags {
		for r := range flags[i].Reasons {
			reason := &flags[i].Reasons[r]
			reason.AccountName, reason.OtherAccountName = names[reason.AccountID], names[reason.OtherAccountID]
		}
	}
	return nil
}
