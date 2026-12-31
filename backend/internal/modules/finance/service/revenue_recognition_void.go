package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// revenueScheduleBeforeVoid runs in a void's transaction after the
// invoice's own journal is reversed (invoiceBeforeVoid). A deferred invoice
// cancels the months still to come and reverses those recognised; a credit
// note against one gives its share back: its lines are cancelled or
// reversed and its deferred revenue journal reversed.
func (s *DefaultService) revenueScheduleBeforeVoid(ctx context.Context, id string, merged map[string]any) error {
	newStatus := lowerStatus(merged["status"])
	if newStatus != "voided" && newStatus != "cancelled" {
		return nil
	}
	sourceType := ""
	switch invoicekind.Classify(crud.Stringify(merged["invoice_type"])) {
	case invoicekind.Sales:
		if invoiceDefersRevenue(merged) {
			sourceType = revenueSourceInvoice
		}
	case invoicekind.SalesCredit:
		if creditedID := strings.TrimSpace(crud.Stringify(merged["credited_invoice_id"])); creditedID != "" {
			original, err := hookRow(s.Repo().Get(ctx, "Invoice", creditedID))
			if err != nil {
				return err
			}
			if original != nil && invoiceDefersRevenue(original) {
				sourceType = revenueSourceCreditNote
			}
		}
	}
	if sourceType == "" {
		return nil
	}
	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(merged["tenant_id"]), crud.Stringify(merged["company_id"]))
	if err != nil {
		return err
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	store, err := s.revenueSchedules()
	if err != nil {
		return err
	}
	lines, err := store.RevenueScheduleLinesOfSource(ctx, tenantID, companyID, sourceType, id, true)
	if err != nil {
		return fmt.Errorf("lock revenue schedule: %w", err)
	}
	decimals, err := s.ledgerDecimals(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	number := crud.Stringify(merged["invoice_number"])
	noun := "invoice"
	voidKey := revenueScheduleVoidKey
	if sourceType == revenueSourceCreditNote {
		noun, voidKey = "credit note", revenueCreditScheduleVoid
	}
	date := s.voidDay(ctx, companyID)
	var ids []string
	type accounts struct{ revenue, deferred, costCenter string }
	recognised := map[accounts]int64{}
	var order []accounts
	costCenterByJournal := map[string]string{}
	costCenterByInvoice := map[string]string{}
	recognizedCostCenter := func(l types.RevenueScheduleLine) (string, error) {
		if l.JournalID != "" {
			if center, ok := costCenterByJournal[l.JournalID]; ok {
				return center, nil
			}
			jLines, err := s.journalLines(ctx, tenantID, companyID, l.JournalID)
			if err != nil {
				return "", err
			}
			for _, row := range jLines {
				if center := strings.TrimSpace(crud.Stringify(row["cost_center_id"])); center != "" {
					costCenterByJournal[l.JournalID] = center
					return center, nil
				}
			}
			costCenterByJournal[l.JournalID] = ""
		}
		if l.InvoiceID != "" {
			if center, ok := costCenterByInvoice[l.InvoiceID]; ok {
				return center, nil
			}
			if inv, err := hookRow(s.Repo().Get(ctx, "Invoice", l.InvoiceID)); err != nil {
				return "", err
			} else if inv != nil {
				center := strings.TrimSpace(crud.Stringify(inv["cost_center_id"]))
				costCenterByInvoice[l.InvoiceID] = center
				return center, nil
			}
			costCenterByInvoice[l.InvoiceID] = ""
		}
		return "", nil
	}
	for _, l := range lines {
		switch l.Status {
		case revenueLinePending:
			ids = append(ids, l.ID)
		case revenueLineRecognized:
			ids = append(ids, l.ID)
			center, err := recognizedCostCenter(l)
			if err != nil {
				return err
			}
			key := accounts{l.RevenueAccountID, l.DeferredAccountID, center}
			if _, seen := recognised[key]; !seen {
				order = append(order, key)
			}
			recognised[key] += money.ToMinor(l.Amount, decimals)
			if l.RecognitionDate.After(date) {
				date = l.RecognitionDate
			}
		}
	}
	reversalID := ""
	var entries []types.TransactionLedger
	for _, key := range order {
		amount := money.FromMinor(recognised[key], decimals)
		if amount == 0 {
			continue
		}
		// A recognised month moved revenue out of deferred revenue (a
		// credit note's month the other way); the reversal moves it back.
		debit, credit := types.TransactionLedger{AccountID: key.revenue, AccountType: "revenue", CostCenterID: key.costCenter},
			types.TransactionLedger{AccountID: key.deferred, AccountType: deferredRevenueSymbol, CostCenterID: key.costCenter}
		if amount < 0 {
			debit, credit = credit, debit
			amount = -amount
		}
		debit.Debit, credit.Credit = amount, amount
		debit.Notes = "Recognized revenue reversed: " + noun + " " + number + " voided"
		credit.Notes = debit.Notes
		entries = append(entries, debit, credit)
	}
	if len(entries) > 0 {
		journalID, err := s.postRevenueJournal(ctx, tenantID, companyID, revenueJournal{
			Type: "reversal", Key: documentJournalKey(voidKey, id),
			ReferenceID: id, ReferenceNumber: number, Date: date,
			Description: "Recognized revenue reversed for voided " + noun + " " + number,
			Entries:     entries,
		})
		if err != nil {
			return err
		}
		reversalID = journalID
	}
	if err := store.CloseRevenueScheduleLines(ctx, tenantID, companyID, ids, reversalID); err != nil {
		return fmt.Errorf("close revenue schedule: %w", err)
	}
	if sourceType == revenueSourceCreditNote {
		return s.reverseRevenueCredit(ctx, tenantID, companyID, id, number)
	}
	return nil
}

// reverseRevenueCredit reverses a voided credit note's deferred revenue
// journal: what it took off deferred revenue is deferred again.
func (s *DefaultService) reverseRevenueCredit(ctx context.Context, tenantID, companyID, noteID, number string) error {
	original, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, documentJournalKey(revenueCreditKey, noteID))
	if err != nil || original == nil {
		return err
	}
	if prior, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, documentJournalKey(revenueCreditVoidKey, noteID)); err != nil || prior != nil {
		return err
	}
	lines, err := s.reversalLinesForJournal(ctx, tenantID, companyID, original.ID)
	if err != nil || len(lines) == 0 {
		return err
	}
	date := s.voidDay(ctx, companyID)
	if original.JournalDate != nil && original.JournalDate.After(date) {
		date = *original.JournalDate
	}
	_, err = s.postRevenueJournal(ctx, tenantID, companyID, revenueJournal{
		Type: "reversal", Key: documentJournalKey(revenueCreditVoidKey, noteID),
		ReferenceID: noteID, ReferenceNumber: number, Date: date,
		Description: "Deferred revenue restored for voided credit note " + number,
		Entries:     lines,
	})
	return err
}

// revenueJournal is one automatic revenue schedule posting.
type revenueJournal struct {
	Type, Key, ReferenceID, ReferenceNumber, Description string
	Date                                                 time.Time
	Entries                                              []types.TransactionLedger
}

// postRevenueJournal posts j once per dedupe key and returns its id.
func (s *DefaultService) postRevenueJournal(ctx context.Context, tenantID, companyID string, j revenueJournal) (string, error) {
	var total float64
	for i := range j.Entries {
		j.Entries[i].TenantID, j.Entries[i].CompanyID = tenantID, companyID
		j.Entries[i].Status = "posted"
		total += j.Entries[i].Debit
	}
	now := time.Now()
	date := j.Date
	journal := &types.Journal{
		BaseModel: types.BaseModel{
			ID: uuid.New().String(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now,
		},
		JournalType:     j.Type,
		Status:          "posted",
		ReferenceType:   "invoice",
		ReferenceID:     j.ReferenceID,
		DedupeKey:       j.Key,
		ReferenceNumber: j.ReferenceNumber,
		TotalDebit:      total,
		TotalCredit:     total,
		IsAutoGenerated: true,
		Description:     j.Description,
		JournalDate:     &date,
	}
	stampLedgerLines(j.Entries, journal)
	if err := s.persistJournal(ctx, journal, j.Entries); err != nil {
		return "", err
	}
	return journal.ID, nil
}
