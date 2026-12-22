package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// withSavepoint runs fn in a savepoint of the caller's transaction, so a
// posting that fails half-way (a statement error aborts a Postgres
// transaction) is rolled back alone and the sale carries on. A statement
// error fn swallowed still leaves the savepoint aborted: releasing it then
// fails, and the savepoint is rolled back too, so the caller's transaction
// is never left aborted.
func withSavepoint(ctx context.Context, fn func(context.Context) error) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return fn(ctx)
	}
	name := fmt.Sprintf("sales_sp_%d", savepointSeq.Add(1))
	if _, err := tx.Exec(ctx, "SAVEPOINT "+name); err != nil {
		return fmt.Errorf("begin savepoint: %w", err)
	}
	rollback := func(cause error) error {
		if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT "+name); rbErr != nil {
			return errors.Join(cause, fmt.Errorf("rollback savepoint: %w", rbErr))
		}
		return cause
	}
	if err := fn(ctx); err != nil {
		return rollback(err)
	}
	if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT "+name); err != nil {
		return rollback(fmt.Errorf("release savepoint: %w", err))
	}
	return nil
}

var savepointSeq atomic.Uint64

// tryPostJournal posts through finance's single posting path inside a
// savepoint. It reports the journal id (empty when the lines net to nothing)
// or why the ledger refused the posting.
// saleJournalSources are the journals sales asks finance for.
var saleJournalSources = []string{types.JournalSourceSale, types.JournalSourceSaleVoid, types.JournalSourceReturn}

// submitJournal hands one journal to finance's journal request ledger, which
// posts it now or keeps it and retries; when finance is not reachable (not
// built, or off for the tenant) the request goes on the outbox in this
// transaction instead (internal/platform/journalpost).
//
// strict: when the ledger refuses the journal (a closed fiscal period, a
// missing posting account) the record it books is refused with it, as an
// invoice is, instead of being booked with its journal left waiting. A sale
// or return rung up at the till now is strict; one an offline till queued
// already happened, so its journal is kept. Finance being off keeps it too.
func (s *DefaultService) submitJournal(ctx context.Context, source, sourceID, number string, req plugincaps.JournalEntryRequest, strict bool) (plugincaps.JournalRequestOutcome, error) {
	out, err := journalpost.Submit(ctx, s.deps.Registry, s.outbox, plugincaps.JournalRequest{
		SourceType: source, SourceID: sourceID, SourceNumber: number, Entry: req, Strict: strict,
	})
	if err != nil && strict && apperr.HTTPStatus(err) >= 400 && apperr.HTTPStatus(err) < 500 {
		return out, apperr.Validation(fmt.Sprintf("This %s cannot be booked: %s", source, apperr.ClientMessage(err)))
	}
	if err != nil {
		return out, fmt.Errorf("submit %s journal: %w", source, err)
	}
	if out.Pending {
		logging.InfraEvent(ctx, slog.LevelWarn, "sales.journal.posting_deferred",
			slog.String("reason", out.LastError),
			slog.String("source", source),
			slog.String("source_id", sourceID),
			slog.String("source_number", number),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindDomain)),
		)
	}
	return out, nil
}

func (s *DefaultService) postOrQueueJournal(ctx context.Context, source, sourceID, number string, req plugincaps.JournalEntryRequest, strict bool) error {
	_, err := s.submitJournal(ctx, source, sourceID, number, req, strict)
	return err
}

func (s *DefaultService) postSaleJournal(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) error {
	cogs, err := s.saleCOGS(ctx, repo, p)
	if err != nil {
		return err
	}
	lines := saleJournalLines(p, cogs)
	if len(lines) == 0 {
		return nil
	}
	date := p.Now
	if date.IsZero() {
		date = time.Now()
	}
	return s.postOrQueueJournal(ctx, types.JournalSourceSale, p.SaleID, p.InvoiceNumber, plugincaps.JournalEntryRequest{
		CompanyID:       p.CompanyID,
		Date:            companyFiscalDateAt(ctx, repo, p.CompanyID, date),
		Description:     "POS sale " + p.InvoiceNumber,
		Lines:           lines,
		DedupeKey:       saleJournalKey(p.SaleID),
		ReferenceType:   "sale",
		ReferenceID:     p.SaleID,
		ReferenceNumber: p.InvoiceNumber,
		JournalType:     "sale",
		CostSource:      plugincaps.CostSource{RegisterID: p.RegisterID, WarehouseID: p.WarehouseID},
	}, p.QueuedAt == nil)
}

// postedSaleJournalLines returns the ledger lines of the sale's posted
// journal, or nil when it never reached the ledger.
// reverseSaleJournal undoes the sale's journal: finance cancels it while it is
// still a pending request, or posts the mirror entry once it posted. Finance
// serializes this with any retry of the sale journal by its dedupe key.
func (s *DefaultService) reverseSaleJournal(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, saleID, number string) error {
	if repo == nil {
		return nil
	}
	_ = tenantID
	if _, err := journalpost.Reverse(ctx, s.deps.Registry, s.outbox, plugincaps.JournalReversal{
		DedupeKey:    saleJournalKey(saleID),
		ReversalKey:  saleVoidJournalKey(saleID),
		CompanyID:    companyID,
		SourceType:   types.JournalSourceSaleVoid,
		SourceID:     saleID,
		SourceNumber: number,
		Description:  "Void of POS sale " + number,
		Date:         companyFiscalDate(ctx, repo, companyID),
		LinePrefix:   "Void: ",
		// The reversal stays linked to the sale it reverses, as before.
		ReferenceType: "sale",
	}); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.void.journal_reverse_failed", "sales.service", "reverse_sale_journal", err)
	}
	return nil
}

// ListPendingSaleJournalsRequest pages the queued sale journals.
type ListPendingSaleJournalsRequest struct {
	Status string `json:"status,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

func (s *DefaultService) journalRequests(ctx context.Context) (plugincaps.JournalRequestsPort, error) {
	if s.deps.Registry == nil {
		return nil, fmt.Errorf("no registry: %w", plugincaps.ErrCapabilityUnavailable)
	}
	return pluginkit.Resolve[plugincaps.JournalRequestsPort](ctx, s.deps.Registry, plugincaps.CapJournalRequests)
}

// ListPendingSaleJournals lists the company's sale journals the ledger has
// not taken (status pending by default), from finance's request ledger.
func (s *DefaultService) ListPendingSaleJournals(ctx context.Context, req ListPendingSaleJournalsRequest) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, apperr.Validation("a company is required")
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	switch status {
	case "":
		status = types.JournalPostingPending
	case "all":
		status = ""
	case types.JournalPostingPending, types.JournalPostingPosted, types.JournalPostingCancelled:
	default:
		return nil, apperr.Validation("status must be pending, posted, cancelled or all")
	}
	port, err := s.journalRequests(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return map[string]any{"items": []plugincaps.JournalRequestRecord{}, "total": int64(0)}, nil
	}
	if err != nil {
		return nil, err
	}
	rows, total, err := port.ListRequests(ctx, saleJournalSources, status, req.Limit, req.Offset)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "sales.journal.queue_list_failed", "sales.service", "list_pending_sale_journals", err)
	}
	if rows == nil {
		rows = []plugincaps.JournalRequestRecord{}
	}
	return map[string]any{"items": rows, "total": total}, nil
}

// RetryPendingSaleJournalsRequest bounds one retry pass.
type RetryPendingSaleJournalsRequest struct {
	Limit int `json:"limit,omitempty"`
}

// RetryPendingSaleJournals re-posts the company's pending sale, void and
// return journals (after the chart of accounts, period or rate was fixed).
// Finance retries them on its own schedule as well.
func (s *DefaultService) RetryPendingSaleJournals(ctx context.Context, req RetryPendingSaleJournalsRequest) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, apperr.Validation("a company is required")
	}
	port, err := s.journalRequests(ctx)
	if err != nil {
		if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			return nil, apperr.Conflict("accounting is not available for this workspace")
		}
		return nil, err
	}
	retried, posted, err := port.RetryPending(ctx, saleJournalSources, req.Limit)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "sales.journal.retry_failed", "sales.service", "retry_pending_sale_journals", err)
	}
	return map[string]any{"posted": posted, "cancelled": 0, "still_pending": retried - posted}, nil
}
