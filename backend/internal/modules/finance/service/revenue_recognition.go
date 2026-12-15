package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// revenueScheduleStore keeps deferred invoices' revenue schedules
// (revenue_schedule_lines); the Postgres finance repository implements it.
type revenueScheduleStore interface {
	InsertRevenueScheduleLines(ctx context.Context, lines []types.RevenueScheduleLine) (int, error)
	RevenueScheduleLinesOfInvoice(ctx context.Context, tenantID, companyID, invoiceID string, lock bool) ([]types.RevenueScheduleLine, error)
	RevenueScheduleLinesOfSource(ctx context.Context, tenantID, companyID, sourceType, sourceID string, lock bool) ([]types.RevenueScheduleLine, error)
	RevenueScheduleLinesOfInvoices(ctx context.Context, tenantID, companyID string, invoiceIDs []string) ([]types.RevenueScheduleLine, error)
	RevenueScheduleLinesFrom(ctx context.Context, tenantID, companyID string, from time.Time, limit int) ([]types.RevenueScheduleLine, error)
	RevenueScheduleTotals(ctx context.Context, tenantID, companyID string, invoiceIDs []string) (map[string]float64, error)
	LockRevenueScheduleLine(ctx context.Context, tenantID, companyID, id string) (*types.RevenueScheduleLine, error)
	MarkRevenueScheduleLineRecognized(ctx context.Context, tenantID, companyID, id, journalID string) error
	CloseRevenueScheduleLines(ctx context.Context, tenantID, companyID string, ids []string, reversalJournalID string) error
	DueRevenueScheduleLineIDs(ctx context.Context, tenantID, companyID string, day time.Time, limit int) ([]string, error)
}

var errNoRevenueSchedules = errors.New("finance: revenue schedules need the Postgres finance repository")

func (s *DefaultService) revenueSchedules() (revenueScheduleStore, error) {
	if store, ok := s.financeRepo.(revenueScheduleStore); ok {
		return store, nil
	}
	return nil, errNoRevenueSchedules
}

// Journal dedupe keys of the revenue schedule postings.
const (
	revenueRecognitionKey     = "revenue_recognition"       // one month recognised (per line)
	revenueCreditKey          = "revenue_credit"            // a credit note's share of deferred revenue
	revenueCreditVoidKey      = "revenue_credit_void"       // that share given back when the note is voided
	revenueScheduleVoidKey    = "revenue_schedule_void"     // an invoice's recognised months reversed at its void
	revenueCreditScheduleVoid = "revenue_credit_recognised" // a credit note's recognised months reversed at its void
)

// invoiceRevenueRecognitionNormalizeCreate checks the recognition fields of
// a new invoice (after it is priced, so its kind is known).
func invoiceRevenueRecognitionNormalizeCreate(data map[string]any) error {
	if !touchesRevenueRecognition(data) {
		return nil
	}
	return normalizeInvoiceRevenueRecognition(data, data)
}

// invoiceRevenueRecognitionNormalizeUpdate checks the recognition fields a
// save changes. They are fixed once the invoice is issued: its journal
// booked the revenue one way or the other.
func (s *DefaultService) invoiceRevenueRecognitionNormalizeUpdate(ctx context.Context, id string, patch map[string]any) error {
	if !touchesRevenueRecognition(patch) {
		return nil
	}
	old, err := hookRow(s.Repo().Get(ctx, "Invoice", id))
	if err != nil || old == nil {
		return err
	}
	merged := make(map[string]any, len(old)+len(patch))
	for k, v := range old {
		merged[k] = v
	}
	for k, v := range patch {
		merged[k] = v
	}
	if err := normalizeInvoiceRevenueRecognition(patch, merged); err != nil {
		return err
	}
	if status := lowerStatus(old["status"]); status == "" || status == "draft" {
		return nil
	}
	for _, field := range []string{"revenue_recognition", "service_period_start", "service_period_end"} {
		if _, ok := patch[field]; !ok {
			continue
		}
		before, after := revenueFieldValue(field, old[field]), revenueFieldValue(field, patch[field])
		if before != after {
			return apperr.Validation("an issued invoice's revenue recognition and service period cannot change; cancel it and issue a new one")
		}
	}
	return nil
}

func touchesRevenueRecognition(data map[string]any) bool {
	for _, field := range []string{"revenue_recognition", "service_period_start", "service_period_end"} {
		if _, ok := data[field]; ok {
			return true
		}
	}
	return false
}

func revenueFieldValue(field string, v any) string {
	if field == "revenue_recognition" {
		mode := strings.ToLower(strings.TrimSpace(crud.Stringify(v)))
		if mode == revenueRecognitionImmediate {
			return ""
		}
		return mode
	}
	if d, ok := parseServiceDate(v); ok {
		return d.Format(time.DateOnly)
	}
	return ""
}

// revenueScheduleAfterSave runs in an invoice's save transaction, after the
// invoice is journaled: an issued deferred invoice gets its schedule, an
// issued credit note against one takes its share of what is still deferred.
// Both are idempotent per document.
func (s *DefaultService) revenueScheduleAfterSave(ctx context.Context, id string, saved map[string]any, created bool) error {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	if created {
		// A new invoice that neither spreads its revenue nor credits an
		// invoice has nothing to schedule.
		if !invoiceDefersRevenue(saved) && strings.TrimSpace(crud.Stringify(saved["credited_invoice_id"])) == "" {
			return nil
		}
	} else if _, statusChanged := saved["status"]; !statusChanged {
		return nil
	}
	row, err := hookRow(s.Repo().Get(ctx, "Invoice", id))
	if err != nil || row == nil {
		return err
	}
	if !invoiceStatusPostable(crud.Stringify(row["status"])) || invoiceIsPOSSale(row) {
		return nil
	}
	tenantID, companyID := crud.Stringify(row["tenant_id"]), crud.Stringify(row["company_id"])
	resolved, err := tenant.ResolveScope(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	switch invoicekind.Classify(crud.Stringify(row["invoice_type"])) {
	case invoicekind.Sales:
		if invoiceDefersRevenue(row) {
			return s.scheduleDeferredInvoice(ctx, resolved.TenantID, resolved.CompanyID, row)
		}
	case invoicekind.SalesCredit:
		creditedID := strings.TrimSpace(crud.Stringify(row["credited_invoice_id"]))
		if creditedID == "" {
			return nil
		}
		original, err := hookRow(s.Repo().Get(ctx, "Invoice", creditedID))
		if err != nil || original == nil || !invoiceDefersRevenue(original) {
			return err
		}
		return s.creditDeferredRevenue(ctx, resolved.TenantID, resolved.CompanyID, row, original)
	}
	return nil
}

// scheduleDeferredInvoice spreads what an issued deferred invoice's journal
// credited to deferred revenue over its service period.
func (s *DefaultService) scheduleDeferredInvoice(ctx context.Context, tenantID, companyID string, row map[string]any) error {
	id := crud.Stringify(row["id"])
	journal, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, documentJournalKey("invoice", id))
	if err != nil {
		return fmt.Errorf("invoice journal lookup: %w", err)
	}
	if journal == nil {
		return nil
	}
	store, err := s.revenueSchedules()
	if err != nil {
		return err
	}
	existing, err := store.RevenueScheduleLinesOfSource(ctx, tenantID, companyID, revenueSourceInvoice, id, false)
	if err != nil {
		return fmt.Errorf("load revenue schedule: %w", err)
	}
	if len(existing) > 0 {
		return nil
	}
	deferredAccount, err := s.postingAccount(ctx, tenantID, companyID, deferredRevenueSymbol)
	if err != nil {
		return err
	}
	revenueAccount, err := s.postingAccount(ctx, tenantID, companyID, "sales_revenue")
	if err != nil {
		return err
	}
	lines, err := s.journalLines(ctx, tenantID, companyID, journal.ID)
	if err != nil {
		return err
	}
	var deferred float64
	for _, l := range lines {
		if crud.Stringify(l["account_id"]) == deferredAccount {
			deferred += conv.ToFloat64(l["credit"]) - conv.ToFloat64(l["debit"])
		}
	}
	decimals, err := s.ledgerDecimals(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	if money.ToMinor(deferred, decimals) <= 0 {
		return nil
	}
	start, end, ok := invoiceServicePeriod(row)
	if !ok {
		return apperr.Validation("an invoice that spreads its revenue names the service period it bills")
	}
	schedule, err := buildInvoiceRevenueSchedule(tenantID, companyID, id, start, end, deferred, decimals, revenueAccount, deferredAccount)
	if err != nil {
		return err
	}
	if _, err := store.InsertRevenueScheduleLines(ctx, schedule); err != nil {
		return fmt.Errorf("save revenue schedule: %w", err)
	}
	return nil
}

// creditDeferredRevenue takes an issued credit note's share of a deferred
// invoice's revenue off the months still to come. The note credits share
// (its total over what the invoice bills less its other credit notes) of
// the revenue: that share of what is still deferred comes off deferred
// revenue now (Dr deferred revenue, Cr sales returns, beside the note's own
// journal), and the rest of the note stays a sales return, the part of the
// months already recognised. The months still to come lose the same amount.
func (s *DefaultService) creditDeferredRevenue(ctx context.Context, tenantID, companyID string, note, original map[string]any) error {
	noteID, invoiceID := crud.Stringify(note["id"]), crud.Stringify(original["id"])
	noteJournal, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, documentJournalKey("invoice", noteID))
	if err != nil {
		return fmt.Errorf("credit note journal lookup: %w", err)
	}
	if noteJournal == nil {
		return nil
	}
	if prior, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, documentJournalKey(revenueCreditKey, noteID)); err != nil || prior != nil {
		return err
	}
	store, err := s.revenueSchedules()
	if err != nil {
		return err
	}
	if existing, err := store.RevenueScheduleLinesOfSource(ctx, tenantID, companyID, revenueSourceCreditNote, noteID, false); err != nil || len(existing) > 0 {
		return err
	}
	schedule, err := store.RevenueScheduleLinesOfInvoice(ctx, tenantID, companyID, invoiceID, true)
	if err != nil {
		return fmt.Errorf("lock revenue schedule: %w", err)
	}
	decimals, err := s.ledgerDecimals(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	pending := pendingRevenueMonths(schedule, decimals)
	if len(pending) == 0 {
		return nil
	}
	returnsAccount, err := s.postingAccount(ctx, tenantID, companyID, "sales_returns")
	if err != nil {
		return err
	}
	// What the note's journal booked as a sales return, in the company currency.
	noteLines, err := s.journalLines(ctx, tenantID, companyID, noteJournal.ID)
	if err != nil {
		return err
	}
	var returned float64
	for _, l := range noteLines {
		if crud.Stringify(l["account_id"]) == returnsAccount {
			returned += conv.ToFloat64(l["debit"]) - conv.ToFloat64(l["credit"])
		}
	}
	returnedMinor := money.ToMinor(returned, decimals)
	if returnedMinor <= 0 {
		return nil
	}
	otherCredits, _, _, err := s.creditedSoFar(ctx, tenantID, companyID, invoiceID, noteID)
	if err != nil {
		return err
	}
	share := 1.0
	if open := math.Abs(conv.ToFloat64(original["total"])) - otherCredits; open > 0 {
		share = math.Abs(conv.ToFloat64(note["total"])) / open
	}
	lines, taken := creditNoteRevenueLines(tenantID, companyID, invoiceID, noteID, pending, share, decimals)
	takenMinor := money.ToMinor(taken, decimals)
	if takenMinor > returnedMinor {
		// Never more than the note returned: its exchange rate can differ
		// from the invoice's.
		var deferred int64
		for _, m := range pending {
			if m.Minor > 0 {
				deferred += m.Minor
			}
		}
		lines, taken = creditNoteRevenueLines(tenantID, companyID, invoiceID, noteID, pending, float64(returnedMinor)/float64(deferred), decimals)
		if money.ToMinor(taken, decimals) > returnedMinor {
			return apperr.Conflict("the credit note's share of deferred revenue does not fit its sales return")
		}
	}
	if len(lines) == 0 {
		return nil
	}
	var entries []types.TransactionLedger
	byDeferred := map[string]int64{}
	var order []string
	for _, l := range lines {
		if _, seen := byDeferred[l.DeferredAccountID]; !seen {
			order = append(order, l.DeferredAccountID)
		}
		byDeferred[l.DeferredAccountID] -= money.ToMinor(l.Amount, decimals)
	}
	number := crud.Stringify(note["invoice_number"])
	for _, account := range order {
		amount := money.FromMinor(byDeferred[account], decimals)
		entries = append(entries, types.TransactionLedger{
			AccountID: account, AccountType: deferredRevenueSymbol, Debit: amount,
			Notes: "Deferred revenue credited by credit note " + number,
		})
	}
	entries = append(entries, types.TransactionLedger{
		AccountID: returnsAccount, AccountType: "sales_returns", Credit: taken,
		Notes: "Part of credit note " + number + " still deferred on invoice " + crud.Stringify(original["invoice_number"]),
	})
	date := s.voidDay(ctx, companyID)
	if noteJournal.JournalDate != nil {
		date = *noteJournal.JournalDate
	}
	if _, err := s.postRevenueJournal(ctx, tenantID, companyID, revenueJournal{
		Type: "revenue_recognition", Key: documentJournalKey(revenueCreditKey, noteID),
		ReferenceID: noteID, ReferenceNumber: number, Date: date,
		Description: "Deferred revenue credited by credit note " + number,
		Entries:     entries,
	}); err != nil {
		return err
	}
	if _, err := store.InsertRevenueScheduleLines(ctx, lines); err != nil {
		return fmt.Errorf("save credit note revenue schedule: %w", err)
	}
	return nil
}
