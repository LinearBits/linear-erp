package service

import (
	"context"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// postJournal posts a balanced entry through the finance module, which writes
// the journal and its ledger lines. With finance off for the tenant the entry
// is deferred to finance's journal request ledger and no ID is returned yet.
func (s *DefaultService) postJournal(ctx context.Context, req plugincaps.JournalEntryRequest) (string, error) {
	res, err := s.financePost.PostJournalEntry(ctx, req)
	if err != nil {
		return "", err
	}
	if res.Deferred {
		return "", nil
	}
	if !res.Posted || res.EntryID == "" {
		return "", apperr.Validation("journal was not posted: " + strings.Join(res.ValidationErrors, "; "))
	}
	return res.EntryID, nil
}
