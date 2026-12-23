package plugincaps

import (
	"context"
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// JournalSideEffectConfig describes an optional GL posting after a workflow step.
type JournalSideEffectConfig struct {
	CompanyID     string
	Description   string
	DedupeKey     string
	ReferenceType string
	ReferenceID   string
	// ReferenceNumber is the document's number, shown on the journal.
	ReferenceNumber string
	Date            time.Time
	Lines           []JournalLine
	CostSource      CostSource
}

// JournalSideEffectResult holds the posted entry id when finance posting succeeds.
type JournalSideEffectResult struct {
	EntryID string
}

// PostJournalSideEffect posts a journal entry when finance port and amount lines are available.
func PostJournalSideEffect(
	ctx context.Context,
	fin FinancePostPort,
	cfg JournalSideEffectConfig,
) (JournalSideEffectResult, error) {
	if fin == nil || len(cfg.Lines) == 0 {
		return JournalSideEffectResult{}, nil
	}
	var total float64
	for _, line := range cfg.Lines {
		total += line.Debit + line.Credit
	}
	if total <= 0 {
		return JournalSideEffectResult{}, nil
	}

	post, err := fin.PostJournalEntry(ctx, JournalEntryRequest{
		CompanyID:       cfg.CompanyID,
		Description:     cfg.Description,
		DedupeKey:       cfg.DedupeKey,
		ReferenceType:   cfg.ReferenceType,
		ReferenceID:     cfg.ReferenceID,
		ReferenceNumber: cfg.ReferenceNumber,
		Date:            cfg.Date,
		Lines:           cfg.Lines,
		CostSource:      cfg.CostSource,
	})
	if err != nil {
		logging.LogInfraFailure(ctx, "plugincaps.journal_side_effect.post_failed", "plugincaps.PostJournalSideEffect", "post_journal_entry", err)
		return JournalSideEffectResult{}, err
	}
	if post.Posted {
		return JournalSideEffectResult{EntryID: post.EntryID}, nil
	}
	// A rejected posting (unbalanced, closed period, unknown account) must fail
	// the caller's step; returning nil committed the stock/workflow change with
	// no ledger entry.
	msg := "journal was not posted"
	if len(post.ValidationErrors) > 0 {
		msg += ": " + strings.Join(post.ValidationErrors, "; ")
	}
	return JournalSideEffectResult{}, apperr.Validation(msg)
}
