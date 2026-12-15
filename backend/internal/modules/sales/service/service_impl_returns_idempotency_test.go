package service

import (
	"context"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// fakeFinancePost records posted entries as Journal rows in the mock repo.
type fakeFinancePost struct {
	plugincaps.FinancePostPort
	repo    plugincaps.CRUDPort
	mu      sync.Mutex
	entries []plugincaps.JournalEntryRequest
}

func (f *fakeFinancePost) PostJournalEntry(ctx context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	var debit, credit float64
	for _, l := range req.Lines {
		debit += l.Debit
		credit += l.Credit
	}
	if debit != credit {
		return plugincaps.JournalPostResult{ValidationErrors: []string{"unbalanced"}}, nil
	}
	id := uuid.NewString()
	if _, err := f.repo.Create(ctx, "JournalEntry", map[string]any{
		"id": id, "company_id": req.CompanyID, "reference_id": req.ReferenceID, "dedupe_key": req.DedupeKey, "total_debit": debit,
	}); err != nil {
		return plugincaps.JournalPostResult{}, err
	}
	f.mu.Lock()
	f.entries = append(f.entries, req)
	f.mu.Unlock()
	return plugincaps.JournalPostResult{EntryID: id, Posted: true}, nil
}

func (f *fakeFinancePost) GetAccount(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

// uniqueIdempotencyRepo enforces the idempotency_records unique key like Postgres.
type uniqueIdempotencyRepo struct {
	*testutil.MockEntityRepository
	mu   sync.Mutex
	keys map[string]bool
}

func newUniqueIdempotencyRepo() *uniqueIdempotencyRepo {
	return &uniqueIdempotencyRepo{MockEntityRepository: testutil.NewMockEntityRepository(), keys: map[string]bool{}}
}

func (r *uniqueIdempotencyRepo) Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error) {
	if entitypolicy.NormalizeEntity(entity) == "idempotencyrecord" {
		key := strings.TrimSpace(asStr(payload["tenant_id"]) + "\x00" + asStr(payload["company_id"]) + "\x00" + asStr(payload["key"]))
		r.mu.Lock()
		if r.keys[key] {
			r.mu.Unlock()
			return nil, apperr.Conflict("duplicate idempotency key")
		}
		r.keys[key] = true
		r.mu.Unlock()
	}
	return r.MockEntityRepository.Create(ctx, entity, payload)
}

func asStr(v any) string {
	s, _ := v.(string)
	return s
}
