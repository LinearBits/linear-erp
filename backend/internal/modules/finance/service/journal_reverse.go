package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// journalReversalReference links a reversing entry to the journal it reverses.
const journalReversalReference = "journal_reversal"

// PostJournal posts a draft manual journal: its lines must balance, post to
// active accounts of the company and fall in an open period. It takes the
// next number of the company's journal series. A journal an active
// journal_entry approval chain covers (by its total) is routed to the chain
// instead and waits, pending, for its approvers (see journal_approval.go).
// Posting a posted journal again answers with it.
func (s *DefaultService) PostJournal(ctx context.Context, req types.PostJournalRequest) (*types.AccountingResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.PostJournal")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "PostJournal")

	return s.postJournal(ctx, req.JournalID, nil)
}

// postJournal is PostJournal. claim, when set, runs under the journal's lock
// before anything is checked, and leaves the journal alone (a nil answer) by
// returning false.
func (s *DefaultService) postJournal(ctx context.Context, journalID string, claim func(context.Context) (bool, error)) (*types.AccountingResponse, error) {
	journalID = strings.TrimSpace(journalID)
	if journalID == "" {
		return nil, apperr.Validation("journal_id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out *types.AccountingResponse
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		out = nil
		draft, err := s.lockJournal(txCtx, resolved, journalID)
		if err != nil {
			return err
		}
		if claim != nil {
			if ok, err := claim(txCtx); err != nil || !ok {
				return err
			}
		}
		switch st := lowerStatus(draft["status"]); st {
		case "draft":
		case "posted":
			out = &types.AccountingResponse{Success: true, JournalID: journalID, Message: "journal already posted"}
			return nil
		case journalStatusPending:
			// A pending journal whose request was withdrawn is routed again.
			if err := s.refusePendingJournalEdit(txCtx, journalID); err != nil {
				return err
			}
		default:
			return apperr.Validation(fmt.Sprintf("only a draft journal can be posted (status %q)", st))
		}
		prepared, err := s.prepareDraftJournal(txCtx, resolved, draft)
		if err != nil {
			return err
		}
		routed, err := s.routeJournalApproval(txCtx, draft, prepared.journal.TotalDebit)
		if err != nil {
			return err
		}
		if routed {
			out = &types.AccountingResponse{Success: true, JournalID: journalID, Message: journalStatusPending}
			return nil
		}
		if err := s.postPreparedJournal(txCtx, prepared); err != nil {
			return err
		}
		out = &types.AccountingResponse{Success: true, JournalID: journalID, Message: prepared.journal.JournalNumber}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.InvalidateList(context.WithoutCancel(ctx), "JournalEntry")
	return out, nil
}

// lockJournal reads a journal of the caller's company under a row lock.
func (s *DefaultService) lockJournal(txCtx context.Context, resolved tenant.ResolvedScope, journalID string) (map[string]any, error) {
	rows, _, err := s.Repo().ListForUpdate(txCtx, "JournalEntry", map[string]any{
		"id": journalID, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock journal: %w", err)
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("JournalEntry", journalID)
	}
	return rows[0], nil
}

// preparedJournal is a draft journal checked for posting: its header as it
// will be stamped and its ledger lines.
type preparedJournal struct {
	journal *types.Journal
	lines   []types.TransactionLedger
}

// prepareDraftJournal checks a draft (or pending) journal for posting: its
// lines balance in whole minor units, post to active accounts of the company,
// and its date falls in an open period.
func (s *DefaultService) prepareDraftJournal(txCtx context.Context, resolved tenant.ResolvedScope, draft map[string]any) (preparedJournal, error) {
	journalID := crud.Stringify(draft["id"])
	lines, err := journalLinesFromEntries(draft["entries"])
	if err != nil {
		return preparedJournal{}, err
	}
	decimals, err := s.ledgerDecimals(txCtx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return preparedJournal{}, err
	}
	if err := verifyLedgerEntriesBalanced(lines, decimals); err != nil {
		return preparedJournal{}, err
	}
	if err := s.validateJournalAccounts(txCtx, resolved.TenantID, resolved.CompanyID, lines); err != nil {
		return preparedJournal{}, err
	}
	if err := s.checkLineCostCenters(txCtx, resolved.TenantID, resolved.CompanyID, lines); err != nil {
		return preparedJournal{}, err
	}
	postingDate, err := journalDocDate(draft)
	if err != nil {
		return preparedJournal{}, err
	}
	date := s.accountingDay(txCtx, resolved.CompanyID, postingDate, dateValueProvided(draft["journal_date"]))
	if err := s.validatePostingPeriodOpen(txCtx, resolved.TenantID, resolved.CompanyID, date); err != nil {
		return preparedJournal{}, err
	}
	var debit, credit float64
	for _, l := range lines {
		debit += l.Debit
		credit += l.Credit
	}
	journal := &types.Journal{
		BaseModel:     types.BaseModel{ID: journalID, TenantID: resolved.TenantID, CompanyID: resolved.CompanyID},
		JournalType:   crud.Stringify(draft["journal_type"]),
		Status:        "posted",
		ReferenceType: "journal",
		ReferenceID:   journalID,
		TotalDebit:    money.Round(debit, decimals),
		TotalCredit:   money.Round(credit, decimals),
		PostedBy:      tenant.FromContext(txCtx).UserID,
		JournalDate:   &date,
	}
	stampLedgerLines(lines, journal)
	description := crud.Stringify(draft["description"])
	for i := range lines {
		applyLedgerEntrySide(&lines[i])
		lines[i].Status = "posted"
		if strings.TrimSpace(lines[i].Notes) == "" {
			// A line without its own memo reads as the journal's description in the ledger.
			lines[i].Notes = description
		}
	}
	return preparedJournal{journal: journal, lines: lines}, nil
}

// postPreparedJournal posts a prepared draft or pending journal and publishes
// journal.posted, in the caller's posting transaction.
func (s *DefaultService) postPreparedJournal(txCtx context.Context, p preparedJournal) error {
	if err := s.financeRepo.PostDraftJournal(txCtx, p.journal, p.lines); err != nil {
		return err
	}
	j := p.journal
	return events.PublishDomainEvent(txCtx, s.deps.EventBus, s.deps.Outbox, events.JournalPosted,
		j.TenantID, j.CompanyID, j.ID, "JournalEntry", map[string]any{
			"id":             j.ID,
			"journal_number": j.JournalNumber,
			"journal_type":   j.JournalType,
			"journal_date":   j.JournalDate.Format(time.DateOnly),
			"total":          j.TotalDebit,
			"posted_by":      j.PostedBy,
		})
}

// ReverseJournal reverses a posted manual journal with a mirror entry dated
// the reversal date (today by default), which must fall in an open period,
// and marks the original reversed. Both stay posted in the ledger and
// immutable; the original's period is not touched, so a journal of a closed
// period is corrected this way. System journals are reversed through their
// source document (void the invoice or payment). Reversing twice returns the
// first reversal.
func (s *DefaultService) ReverseJournal(ctx context.Context, req types.ReverseJournalRequest) (*types.AccountingResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ReverseJournal")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "ReverseJournal")
	return s.reverseJournal(ctx, req, false)
}

// reverseJournal is ReverseJournal. scheduled is the daily job reversing a
// journal on the day set for it: it leaves the journal alone (a nil answer)
// when that day has changed, and lets it go on repeating. A person reversing
// it takes its schedule away.
func (s *DefaultService) reverseJournal(ctx context.Context, req types.ReverseJournalRequest, scheduled bool) (*types.AccountingResponse, error) {
	journalID := strings.TrimSpace(req.JournalID)
	if journalID == "" {
		return nil, apperr.Validation("journal_id is required")
	}
	rawDate := strings.TrimSpace(req.ReversalDate)
	var date time.Time
	if rawDate != "" {
		d, err := time.Parse("2006-01-02", rawDate)
		if err != nil {
			return nil, apperr.Validation("reversal_date must be a YYYY-MM-DD date")
		}
		date = d
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}

	var out *types.AccountingResponse
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		out = nil
		original, err := s.lockJournal(txCtx, resolved, journalID)
		if err != nil {
			return err
		}
		if scheduled {
			day := parseJournalDate(original["auto_reverse_on"])
			if day.IsZero() || day.Format("2006-01-02") != rawDate || lowerStatus(original["status"]) != "posted" {
				return nil
			}
		}
		prior, err := s.financeRepo.GetJournalByDedupeKey(txCtx, resolved.TenantID, resolved.CompanyID, documentJournalKey(journalReversalReference, journalID))
		if err != nil {
			return fmt.Errorf("reversal lookup: %w", err)
		}
		if prior != nil {
			out = &types.AccountingResponse{Success: true, JournalID: prior.ID, Message: "journal already reversed"}
			return nil
		}
		if rawDate == "" {
			date = localAccountingDay(time.Now(), s.companyLocation(txCtx, resolved.CompanyID))
		}
		if st := lowerStatus(original["status"]); st != "posted" {
			return apperr.Validation(fmt.Sprintf("only a posted journal can be reversed (status %q)", st))
		}
		if journalIsSystemPosting(original) {
			return apperr.Conflict("this journal was posted by its source document; void or reverse that document instead")
		}
		orig, err := journalDocDate(original)
		if err != nil {
			return err
		}
		if date.Format("2006-01-02") < orig.Format("2006-01-02") {
			return apperr.Validation("a journal cannot be reversed before its own date")
		}
		lines, err := s.reversalLinesForJournal(txCtx, resolved.TenantID, resolved.CompanyID, journalID)
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			return apperr.Validation("the journal has no ledger lines to reverse")
		}
		number := crud.Stringify(original["journal_number"])
		reason := strings.TrimSpace(req.Reason)
		reversal, err := s.postReversal(txCtx, resolved.TenantID, resolved.CompanyID, lines, reversalPosting{
			created: time.Now(), date: date, referenceType: "journal", referenceID: journalID,
			number: number, key: documentJournalKey(journalReversalReference, journalID),
			description: "Reversal of journal " + number, reason: reason, lineNote: "Reversal of " + number,
		})
		if err != nil {
			return err
		}
		reversed := map[string]any{"status": "reversed", "schedule_problem": nil}
		if !scheduled {
			reversed["auto_reverse_on"], reversed["is_recurring"] = nil, false
		}
		if _, err := s.Repo().Update(txCtx, "JournalEntry", journalID, reversed); err != nil {
			return fmt.Errorf("mark journal reversed: %w", err)
		}
		if err := events.PublishDomainEvent(txCtx, s.deps.EventBus, s.deps.Outbox, events.JournalReversed,
			resolved.TenantID, resolved.CompanyID, journalID, "JournalEntry", map[string]any{
				"id":                  journalID,
				"journal_number":      number,
				"reversal_journal_id": reversal.ID,
				"reversal_date":       date.Format(time.DateOnly),
				"total":               reversal.TotalDebit,
				"reason":              reason,
			}); err != nil {
			return err
		}
		out = &types.AccountingResponse{Success: true, JournalID: reversal.ID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.InvalidateList(context.WithoutCancel(ctx), "JournalEntry")
	return out, nil
}

type reversalPosting struct {
	created, date                           time.Time
	referenceType, referenceID, number, key string
	description, reason, lineNote           string
}

func (s *DefaultService) postReversal(ctx context.Context, tenantID, companyID string, lines []types.TransactionLedger, p reversalPosting) (*types.Journal, error) {
	journal := &types.Journal{
		BaseModel: types.BaseModel{
			ID: uuid.New().String(), TenantID: tenantID, CompanyID: companyID,
			CreatedAt: p.created, UpdatedAt: p.created,
		},
		JournalType: "reversal", Status: "posted", JournalDate: &p.date,
		ReferenceType: p.referenceType, ReferenceID: p.referenceID, ReferenceNumber: p.number,
		IsAutoGenerated: p.referenceType != "journal", DedupeKey: p.key,
		Description: p.description, Notes: p.reason, PostedBy: tenant.FromContext(ctx).UserID,
	}
	stampLedgerLines(lines, journal)
	for i := range lines {
		journal.TotalDebit += lines[i].Debit
		if p.lineNote != "" {
			lines[i].Notes = p.lineNote
		}
		if p.referenceType == "journal" {
			// A manual reversal gets its own journal number when written.
			lines[i].ReferenceNumber = ""
		}
	}
	journal.TotalCredit = journal.TotalDebit
	if err := s.persistJournal(ctx, journal, lines); err != nil {
		return nil, err
	}
	return journal, nil
}
