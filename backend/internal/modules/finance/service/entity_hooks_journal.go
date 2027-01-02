package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	//nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func journalStatusSealed(status string) bool {
	switch status {
	case "posted", "voided", "reversed":
		return true
	}
	return false
}

// journalDocDate is a generic journal's accounting date.
func journalDocDate(doc map[string]any) (time.Time, error) {
	raw := doc["journal_date"]
	if !dateValueProvided(raw) {
		return time.Now(), nil
	}
	if t := parseJournalDate(raw); !t.IsZero() {
		return t, nil
	}
	return time.Time{}, apperr.Validation("invalid journal_date")
}

// setDraftJournalTotals derives a journal document's totals from its lines,
// rounded to the minor units of the company currency (decimals).
func setDraftJournalTotals(doc map[string]any, decimals int) error {
	lines, err := journalLinesFromEntries(doc["entries"])
	if err != nil {
		return err
	}
	var debit, credit float64
	for _, l := range lines {
		debit += l.Debit
		credit += l.Credit
	}
	doc["total_debit"], doc["total_credit"] = money.Round(debit, decimals), money.Round(credit, decimals)
	return nil
}

// draftJournalDecimals are the decimals of the base currency of a journal
// document's company.
func (s *DefaultService) draftJournalDecimals(ctx context.Context, doc map[string]any) (int, error) {
	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(doc["tenant_id"]), crud.Stringify(doc["company_id"]))
	if err != nil {
		return 0, err
	}
	return s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
}

// journalBeforeCreate: the generic API creates draft journals only, dated
// (journal_date is required); a draft is posted by postJournal, through the
// one posting path.
func (s *DefaultService) journalBeforeCreate(ctx context.Context, data map[string]any) error {
	if status := lowerStatus(data["status"]); status != "" && status != "draft" {
		return apperr.Validation("a journal is created as a draft; post it with postJournal")
	}
	data["status"] = "draft"
	if !dateValueProvided(data["journal_date"]) {
		return apperr.Validation("journal_date is required").WithDetails(map[string]any{"field": "journal_date", "reason": "required"})
	}
	if _, err := journalDocDate(data); err != nil {
		return err
	}
	if strings.TrimSpace(crud.Stringify(data["journal_type"])) == "" {
		data["journal_type"] = "general"
	}
	for _, f := range journalServerFields {
		delete(data, f)
	}
	for _, f := range journalVoidStamps {
		delete(data, f)
	}
	delete(data, "recurring_last_amount")
	if err := checkDraftReversalDay(data); err != nil {
		return err
	}
	decimals, err := s.draftJournalDecimals(ctx, data)
	if err != nil {
		return err
	}
	return setDraftJournalTotals(data, decimals)
}

// checkDraftReversalDay: a draft may carry the day it reverses once posted.
func checkDraftReversalDay(doc map[string]any) error {
	if !dateValueProvided(doc["auto_reverse_on"]) {
		return nil
	}
	day := parseJournalDate(doc["auto_reverse_on"])
	if day.IsZero() {
		return apperr.Validation("invalid auto_reverse_on")
	}
	date, err := journalDocDate(doc)
	if err != nil {
		return err
	}
	return checkAutoReverseDay(day, date)
}

// journalIsSystemPosting reports whether a journal was posted automatically
// (every automatic posting has a dedupe key: an invoice, a payment, a
// reversal, payroll...). Its status belongs to its source: voiding it on the
// Journals page would drop it from the ledger while the invoice or payment
// still counts as posted.
func journalIsSystemPosting(row map[string]any) bool {
	return strings.TrimSpace(crud.Stringify(row["dedupe_key"])) != "" || conv.ToBool(row["is_auto_generated"])
}

// journalBeforeUpdate lets the generic API edit a draft (not its
// server-owned fields) and void or cancel a manual posted journal while its
// period is open; posting goes through postJournal and reversing through
// reverseJournal.
func (s *DefaultService) journalBeforeUpdate(ctx context.Context, id string, merged map[string]any) error {
	old, err := hookRow(s.Repo().Get(ctx, "JournalEntry", id))
	if err != nil {
		return err
	}
	if old == nil {
		// Missing rows surface from the update itself.
		return nil
	}
	oldStatus := lowerStatus(old["status"])
	newStatus := lowerStatus(merged["status"])
	if oldStatus == journalStatusPending {
		if !rowChanged(old, merged, customfields.Column) {
			return nil
		}
		if err := s.refusePendingJournalEdit(ctx, id); err != nil {
			return err
		}
		return apperr.Conflict("post this journal again to send it for approval")
	}
	if journalStatusSealed(oldStatus) {
		if journalContentChanged(old, merged) {
			return apperr.Conflict("a posted journal cannot be edited; reverse it with a new journal")
		}
		keepJournalServerFields(old, merged)
		merged["auto_reverse_on"] = old["auto_reverse_on"]
		if newStatus == oldStatus {
			return nil
		}
		if journalIsSystemPosting(old) {
			return apperr.Conflict("this journal was posted by its source document; void or reverse that document instead")
		}
		if newStatus == "reversed" {
			return apperr.Conflict("reverse a posted journal with reverseJournal, which posts the reversing entry")
		}
		if oldStatus == "posted" && newStatus == "voided" {
			// Voiding removes the journal from every balance of its period, so
			// that period must still be open.
			resolved, err := tenant.ResolveScope(ctx, crud.Stringify(old["tenant_id"]), crud.Stringify(old["company_id"]))
			if err != nil {
				return err
			}
			date, err := journalDocDate(old)
			if err != nil {
				return err
			}
			return s.validatePostingPeriodOpen(ctx, resolved.TenantID, resolved.CompanyID, date)
		}
		return apperr.Conflict(fmt.Sprintf("journal status %s cannot change to %s", oldStatus, newStatus))
	}
	switch newStatus {
	case "posted":
		return apperr.Validation("post a draft journal with postJournal")
	case "draft", "cancelled":
	default:
		return apperr.Validation(fmt.Sprintf("a draft journal cannot become %s", newStatus))
	}
	keepJournalServerFields(old, merged)
	if err := checkDraftReversalDay(merged); err != nil {
		return err
	}
	decimals, err := s.draftJournalDecimals(ctx, old)
	if err != nil {
		return err
	}
	return setDraftJournalTotals(merged, decimals)
}

// journalVoidStamps are written by the server with a void, never by a client.
var journalVoidStamps = []string{"voided", "voided_at", "voided_by_id"}

// journalNormalizeUpdate keeps the void stamps in step with the status: a
// journal voided by its status carries voided, voided_at and voided_by_id (it
// used to keep voided=false beside ledger lines marked voided), and no other
// update may set them. They are put on the patch here because an update
// writes only the fields its patch names; whether the void is allowed is
// decided afterwards (journalBeforeUpdate), and a refused one saves nothing.
func (s *DefaultService) journalNormalizeUpdate(ctx context.Context, patch map[string]any) error {
	for _, f := range journalVoidStamps {
		delete(patch, f)
	}
	switch lowerStatus(patch["status"]) {
	case "voided":
		patch["voided"], patch["voided_at"] = true, time.Now()
		patch["voided_by_id"] = tenant.FromContext(ctx).UserID
		patch["is_recurring"] = false
	case "cancelled":
		patch["is_recurring"] = false
	}
	// The last copy's amount goes with the lines it was worked out from.
	delete(patch, "recurring_last_amount")
	if _, ok := patch["entries"]; !ok {
		return nil
	}
	patch["recurring_last_amount"] = nil
	// New lines carry their totals with them: an update writes only the fields
	// its patch names, so the draft kept the totals of its first save.
	lines, err := journalLinesFromEntries(patch["entries"])
	if err != nil {
		return err
	}
	var debit, credit float64
	for _, l := range lines {
		debit += l.Debit
		credit += l.Credit
	}
	patch["total_debit"], patch["total_credit"] = debit, credit
	return nil
}

// keepJournalServerFields puts the stored server-owned fields back over
// whatever an update sent for them, on a draft and on a posted journal alike.
func keepJournalServerFields(old, merged map[string]any) {
	status := lowerStatus(merged["status"])
	for _, f := range journalServerFields {
		// Voiding or cancelling clears is_recurring in journalNormalizeUpdate; keep that false.
		if f == "is_recurring" && (status == "voided" || status == "cancelled") {
			continue
		}
		merged[f] = old[f]
	}
	if !journalContentChanged(old, merged) {
		merged["recurring_last_amount"] = old["recurring_last_amount"]
	}
}

func (s *DefaultService) journalAfterUpdate(ctx context.Context, id string, patch map[string]any) error {
	if lowerStatus(patch["status"]) != "voided" {
		return nil
	}
	return s.markJournalLinesVoided(ctx, id)
}

// markJournalLinesVoided stamps a voided journal's ledger lines, so line-level
// consumers (transaction listings, exports) drop them like the balance
// queries, which exclude them through the journal's status.
func (s *DefaultService) markJournalLinesVoided(ctx context.Context, journalID string) error {
	journal, err := hookRow(s.Repo().Get(ctx, "JournalEntry", journalID))
	if err != nil {
		return err
	}
	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(journal["tenant_id"]), crud.Stringify(journal["company_id"]))
	if err != nil {
		return err
	}
	lines, err := s.journalLines(ctx, resolved.TenantID, resolved.CompanyID, journalID)
	if err != nil {
		return err
	}
	for _, l := range lines {
		if _, err := s.Repo().Update(ctx, "TransactionLedger", crud.Stringify(l["id"]), map[string]any{"status": "voided"}); err != nil {
			return fmt.Errorf("void journal line: %w", err)
		}
	}
	// A statement line matched to one of them is unmatched again: the ledger
	// line no longer counts, so the statement line is not reconciled.
	return s.unmatchLinesOfJournal(ctx, resolved, journalID)
}

// journalLines are all ledger lines of a journal.
func (s *DefaultService) journalLines(ctx context.Context, tenantID, companyID, journalID string) ([]map[string]any, error) {
	filters := map[string]any{"journal_id": journalID, "__skip_total": true}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	const page = 500
	var out []map[string]any
	for offset := int32(0); ; offset += page {
		rows, _, err := s.Repo().List(ctx, "TransactionLedger", filters, page, offset)
		if err != nil {
			return nil, fmt.Errorf("load journal lines: %w", err)
		}
		out = append(out, rows...)
		if len(rows) < page {
			return out, nil
		}
	}
}

func (s *DefaultService) journalBeforeDelete(ctx context.Context, id string) error {
	old, err := hookRow(s.Repo().Get(ctx, "JournalEntry", id))
	if err != nil {
		return err
	}
	if old == nil {
		return nil
	}
	if journalStatusSealed(lowerStatus(old["status"])) {
		return apperr.Conflict("a posted journal cannot be deleted; reverse it with a new journal")
	}
	if lowerStatus(old["status"]) == journalStatusPending {
		return s.refusePendingJournalEdit(ctx, id)
	}
	return nil
}

// journalContentChanged reports whether an update touches a posted journal's
// accounting content (lines, totals, date, reference).
func journalContentChanged(old, merged map[string]any) bool {
	oldLines, oldErr := journalLinesFromEntries(old["entries"])
	newLines, newErr := journalLinesFromEntries(merged["entries"])
	if oldErr != nil || newErr != nil || len(oldLines) != len(newLines) {
		return true
	}
	for i := range oldLines {
		if oldLines[i].AccountID != newLines[i].AccountID ||
			math.Abs(oldLines[i].Debit-newLines[i].Debit) > 1e-9 ||
			math.Abs(oldLines[i].Credit-newLines[i].Credit) > 1e-9 {
			return true
		}
	}
	for _, f := range []string{"total_debit", "total_credit"} {
		if old[f] == nil && merged[f] == nil {
			continue
		}
		before, beforeOK := conv.AsFloat64(old[f])
		after, afterOK := conv.AsFloat64(merged[f])
		if !beforeOK || !afterOK || math.Abs(before-after) > 1e-9 {
			return true
		}
	}
	for _, f := range []string{"reference_type", "reference_id", "company_id"} {
		if crud.Stringify(old[f]) != crud.Stringify(merged[f]) {
			return true
		}
	}
	oldDate, newDate := parseJournalDate(old["journal_date"]), parseJournalDate(merged["journal_date"])
	return oldDate.IsZero() != newDate.IsZero() || oldDate.Format("2006-01-02") != newDate.Format("2006-01-02")
}
