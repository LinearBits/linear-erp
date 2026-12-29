package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// openingBalanceReference is the journal and reference type of opening
// balances.
const openingBalanceReference = "opening_balance"

// PostOpeningBalances posts the company's draft in one transaction, dated the
// cutover date: every open document becomes an issued invoice, bill or credit
// that is settled like any other, and one journal carries the rest of the
// trial balance. No revenue, expense or tax is posted for them, no goods
// move and no order, credit limit or approval is involved. Posting a posted
// set again answers with it.
func (s *DefaultService) PostOpeningBalances(ctx context.Context, req types.PostOpeningBalancesRequest) (*types.OpeningBalances, error) {
	ctx = s.ContextWithOp(ctx, "PostOpeningBalances")
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.ID)
	posted := false
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		posted = false
		row, err := s.liveOpeningBalance(txCtx, resolved, true)
		if err != nil {
			return err
		}
		if row == nil || crud.Stringify(row["id"]) != id {
			return apperr.NotFound(openingBalanceEntity, id)
		}
		if lowerStatus(row["status"]) == "posted" {
			return nil
		}
		if conv.ToInt(row["revision"]) != req.Revision {
			return errOpeningBalancesChanged
		}
		posted = true
		return s.postOpeningBalance(txCtx, resolved, row, req.AcceptDifference)
	})
	if err != nil {
		return nil, err
	}
	if posted {
		logging.LogAuditTrail(ctx, "finance.opening_balances.posted", openingBalanceEntity, id, "post", slog.String("company_id", resolved.CompanyID))
		s.invalidateOpeningBalanceLists(ctx)
	}
	return s.openingBalances(ctx, resolved)
}

func (s *DefaultService) invalidateOpeningBalanceLists(ctx context.Context) {
	for _, entity := range []string{"Invoice", "JournalEntry", "Customer", "Vendor"} {
		s.InvalidateList(context.WithoutCancel(ctx), entity)
	}
}

func (s *DefaultService) postOpeningBalance(ctx context.Context, resolved tenant.ResolvedScope, row map[string]any, acceptDifference bool) error {
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return err
	}
	set := &types.OpeningBalances{Currency: base}
	if err := readOpeningBalance(row, set); err != nil {
		return err
	}
	plan, err := s.planOpeningBalances(ctx, resolved, set)
	if err != nil {
		return err
	}
	if len(plan.check.Problems) > 0 {
		return apperr.Validation(plan.check.Problems[0].Message)
	}
	if plan.check.Difference != 0 && !acceptDifference {
		return apperr.Validation(fmt.Sprintf("The debits and credits differ by %s. Correct them, or confirm that the difference goes to opening balance equity.", plan.amount(max(plan.check.Difference, -plan.check.Difference))))
	}
	if len(plan.open) > 0 {
		if s.authz == nil {
			return apperr.ServiceUnavailable("authorization is unavailable")
		}
		if err := s.authz.CheckPermission(ctx, "invoice", plugincaps.ActionCreate); err != nil {
			return err
		}
	}
	for series, last := range plan.series {
		if _, err := docnumber.NextFrom(ctx, s.deps.DB, resolved.TenantID, resolved.CompanyID, series, last); err != nil {
			return err
		}
	}
	parties := map[string]map[string]bool{types.SideReceivable: {}, types.SidePayable: {}}
	for _, doc := range plan.open {
		if err := s.postOpeningDocument(ctx, resolved, set.ID, plan, doc); err != nil {
			return fmt.Errorf("opening document %s: %w", doc.Number, err)
		}
		parties[doc.Side][doc.PartyID] = true
	}
	if err := s.refreshOpeningParties(ctx, resolved, parties); err != nil {
		return err
	}
	patch := map[string]any{
		"status": "posted", "posted_at": time.Now().UTC(), "posted_by_id": conv.NullIfEmpty(tenant.FromContext(ctx).UserID),
	}
	if len(plan.entries) > 0 {
		journal := s.openingJournal(resolved, plan.cutover, plan.entries)
		journal.ReferenceType, journal.ReferenceID = openingBalanceReference, set.ID
		journal.DedupeKey = documentJournalKey(openingBalanceReference, set.ID)
		journal.Description = "Opening balances on " + set.CutoverDate
		if err := s.persistJournal(ctx, journal, plan.entries); err != nil {
			return err
		}
		patch["journal_id"] = journal.ID
	}
	posted, err := s.Repo().Update(ctx, openingBalanceEntity, set.ID, patch)
	if err != nil {
		return fmt.Errorf("mark opening balances posted: %w", err)
	}
	if err := crud.PublishStatusChange(ctx, openingBalanceEntity, set.ID, row, posted); err != nil {
		return err
	}
	return s.recordAudit(ctx, resolved.TenantID, resolved.CompanyID, openingBalanceEntity, set.ID, "post", map[string]any{
		"cutover_date": set.CutoverDate, "documents": len(plan.open), "lines": len(plan.lines),
		"debit": plan.check.Debit, "credit": plan.check.Credit, "difference": plan.check.Difference,
	})
}

// openingLedgerLine is a ledger line for a net debit, or a net credit when
// the amount is below zero.
func openingLedgerLine(account string, net float64) types.TransactionLedger {
	if net < 0 {
		return types.TransactionLedger{AccountID: account, Credit: -net, Amount: -net, TransactionType: "credit"}
	}
	return types.TransactionLedger{AccountID: account, Debit: net, Amount: net, TransactionType: "debit"}
}

func (s *DefaultService) openingJournal(resolved tenant.ResolvedScope, day time.Time, entries []types.TransactionLedger) *types.Journal {
	now := time.Now()
	journal := &types.Journal{
		BaseModel: types.BaseModel{
			ID: uuid.NewString(), TenantID: resolved.TenantID, CompanyID: resolved.CompanyID, CreatedAt: now, UpdatedAt: now,
		},
		JournalType: openingBalanceReference, Status: "posted", JournalDate: &day, IsAutoGenerated: true,
	}
	for _, e := range entries {
		journal.TotalDebit += e.Debit
		journal.TotalCredit += e.Credit
	}
	stampLedgerLines(entries, journal)
	return journal
}

// postOpeningDocument writes an open document as an issued invoice, bill or
// credit and journals its open amount against opening balance equity. The
// row is written past the invoice hooks, which would price, number, ship and
// tax it as a new one; its journal has an invoice journal's key, so the hooks
// find it posted and a void reverses it.
func (s *DefaultService) postOpeningDocument(ctx context.Context, resolved tenant.ResolvedScope, setID string, plan *openingPlan, doc openingInvoice) error {
	id := uuid.NewString()
	row := map[string]any{
		"id": id, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
		"invoice_type": invoicekind.Type(doc.kind), "status": "sent", "payment_status": "unpaid",
		"currency": doc.fx.Currency, "subtotal": doc.Amount, "tax": 0.0, "discount": 0.0,
		"total": doc.Amount, "amount_paid": 0.0, "balance_due": doc.Amount,
		"invoice_date": doc.date, "issued_at": doc.date, "due_at": doc.due,
		"items": []map[string]any{{
			"description": "Open balance of " + doc.Number + " on " + plan.cutover.Format(time.DateOnly),
			"quantity":    1, "unit_price": doc.Amount, "subtotal": doc.Amount, "tax_amount": 0,
		}},
		"is_opening": true, "opening_balance_id": setID,
		"created_by_id": conv.NullIfEmpty(tenant.FromContext(ctx).UserID),
	}
	if doc.fx.Foreign {
		row["exchange_rate"] = doc.fx.Rate
	}
	entry := types.TransactionLedger{AccountID: plan.control[doc.Side], AccountType: openingSideSymbols[doc.Side], Debit: doc.base}
	if doc.Side == types.SidePayable {
		row["supplier_id"], row["supplier_name"], row["supplier_invoice_ref"] = doc.PartyID, doc.PartyName, doc.Number
		entry.SupplierID = doc.PartyID
		if err := s.numberInvoice(ctx, row, doc.kind); err != nil {
			return err
		}
	} else {
		row["customer_id"], row["customer_name"], row["invoice_number"] = doc.PartyID, doc.PartyName, doc.Number
		entry.CustomerID = doc.PartyID
	}
	if _, err := s.invoices.Repo().Create(ctx, "Invoice", row); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	if err := crud.PublishCreated(rulehooks.Settled(ctx), "Invoice", id, row); err != nil {
		return fmt.Errorf("announce opening document %s: %w", doc.Number, err)
	}

	number := conv.AsString(row["invoice_number"])
	entry.Amount, entry.Notes = doc.base, "Opening balance of "+doc.Number
	equity := types.TransactionLedger{AccountID: plan.equity, AccountType: plugincaps.OpeningBalanceEquityAccount, Credit: doc.base, Amount: doc.base, Notes: entry.Notes}
	if doc.kind == invoicekind.SalesCredit || doc.kind == invoicekind.Purchase {
		entry.Debit, entry.Credit = entry.Credit, entry.Debit
		equity.Debit, equity.Credit = equity.Credit, equity.Debit
	}
	entries := []types.TransactionLedger{entry, equity}
	journal := s.openingJournal(resolved, plan.cutover, entries)
	journal.ReferenceType, journal.ReferenceID, journal.ReferenceNumber = "invoice", id, number
	journal.DedupeKey = documentJournalKey("invoice", id)
	journal.Description, journal.Notes = "Opening balance of "+doc.Number, doc.fx.note()
	return s.persistJournal(ctx, journal, entries)
}

func (s *DefaultService) refreshOpeningParties(ctx context.Context, resolved tenant.ResolvedScope, parties map[string]map[string]bool) error {
	for id := range parties[types.SideReceivable] {
		if err := s.refreshPartyBalances(ctx, resolved.TenantID, resolved.CompanyID, id, "", false); err != nil {
			return err
		}
	}
	for id := range parties[types.SidePayable] {
		if err := s.refreshPartyBalances(ctx, resolved.TenantID, resolved.CompanyID, "", id, false); err != nil {
			return err
		}
	}
	return nil
}

// ReverseOpeningBalances takes posted opening balances back: every journal is
// mirrored on the cutover date and the opening documents are removed, so no
// day keeps them, and the figures go into a new draft to correct. It is
// refused once a payment or credit has been applied to one of the documents,
// and while the cutover date's fiscal period is closed.
func (s *DefaultService) ReverseOpeningBalances(ctx context.Context, req types.ReverseOpeningBalancesRequest) (*types.OpeningBalances, error) {
	ctx = s.ContextWithOp(ctx, "ReverseOpeningBalances")
	id, reason := strings.TrimSpace(req.ID), strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, apperr.Validation("Say why the opening balances are taken back.")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		row, err := s.liveOpeningBalance(txCtx, resolved, true)
		if err != nil {
			return err
		}
		if row == nil || crud.Stringify(row["id"]) != id {
			return apperr.NotFound(openingBalanceEntity, id)
		}
		if lowerStatus(row["status"]) != "posted" {
			return apperr.Conflict("These opening balances are not posted.")
		}
		return s.reverseOpeningBalance(txCtx, resolved, row, reason)
	})
	if err != nil {
		return nil, err
	}
	logging.LogAuditTrail(ctx, "finance.opening_balances.reversed", openingBalanceEntity, id, "reverse", slog.String("company_id", resolved.CompanyID))
	s.invalidateOpeningBalanceLists(ctx)
	return s.openingBalances(ctx, resolved)
}

func (s *DefaultService) reverseOpeningBalance(ctx context.Context, resolved tenant.ResolvedScope, row map[string]any, reason string) error {
	id, cutover := crud.Stringify(row["id"]), conv.ToTime(row["cutover_date"])
	documents, err := s.lockOpeningInvoices(ctx, resolved, id)
	if err != nil {
		return err
	}
	journals, err := s.openingDocumentJournals(ctx, resolved, documents)
	if err != nil {
		return err
	}
	if own := crud.Stringify(row["journal_id"]); own != "" {
		journals = append(journals, own)
	}
	now := time.Now().UTC()
	actor := conv.NullIfEmpty(tenant.FromContext(ctx).UserID)
	parties := map[string]map[string]bool{types.SideReceivable: {}, types.SidePayable: {}}
	for _, doc := range documents {
		if customer := crud.Stringify(doc["customer_id"]); customer != "" {
			parties[types.SideReceivable][customer] = true
		}
		if supplier := crud.Stringify(doc["supplier_id"]); supplier != "" {
			parties[types.SidePayable][supplier] = true
		}
		// Deleting the document frees its number for the corrected set.
		patch := map[string]any{"deleted_at": now}
		if invoiceStatusPostable(lowerStatus(doc["status"])) {
			patch["status"], patch["voided_at"], patch["voided_by_id"], patch["void_reason"] = "voided", now, actor, reason
		}
		docID := crud.Stringify(doc["id"])
		if _, err := s.invoices.Repo().Update(ctx, "Invoice", docID, patch); err != nil {
			return fmt.Errorf("remove opening document %s: %w", openingInvoiceNumber(doc), err)
		}
		if err := crud.PublishStatusChange(rulehooks.Settled(ctx), "Invoice", docID, doc, patch); err != nil {
			return fmt.Errorf("announce removed opening document %s: %w", openingInvoiceNumber(doc), err)
		}
	}
	patch := map[string]any{"status": "reversed", "reversed_at": now, "reversed_by_id": actor, "reverse_reason": reason}
	lines, err := s.mirroredOpeningLines(ctx, resolved, journals)
	if err != nil {
		return err
	}
	if len(lines) > 0 {
		reversal, err := s.postReversal(ctx, resolved.TenantID, resolved.CompanyID, lines, reversalPosting{
			created: now, date: cutover, referenceType: openingBalanceReference, referenceID: id,
			key:         documentJournalKey(openingBalanceReference+"_reversal", id),
			description: "Opening balances taken back", reason: reason, lineNote: "Opening balances taken back",
		})
		if err != nil {
			return err
		}
		patch["reversal_journal_id"] = reversal.ID
	} else if _, err := s.checkPostingPeriod(ctx, resolved.TenantID, resolved.CompanyID, cutover); err != nil {
		return err
	}
	if err := s.refreshOpeningParties(ctx, resolved, parties); err != nil {
		return err
	}
	reversed, err := s.Repo().Update(ctx, openingBalanceEntity, id, patch)
	if err != nil {
		return fmt.Errorf("mark opening balances reversed: %w", err)
	}
	if err := crud.PublishStatusChange(ctx, openingBalanceEntity, id, row, reversed); err != nil {
		return err
	}
	draft, err := s.Repo().Create(ctx, openingBalanceEntity, map[string]any{
		"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "status": "draft", "revision": 1,
		"cutover_date": cutover.Format(time.DateOnly), "lines": row["lines"], "documents": row["documents"],
		"created_by_id": actor,
	})
	if err != nil {
		return fmt.Errorf("keep the opening balances as a draft: %w", err)
	}
	// The company's rules decided about taking them back; the draft follows.
	if err := crud.PublishCreated(rulehooks.Settled(ctx), openingBalanceEntity, crud.Stringify(draft["id"]), draft); err != nil {
		return err
	}
	return s.recordAudit(ctx, resolved.TenantID, resolved.CompanyID, openingBalanceEntity, id, "reverse", map[string]any{
		"cutover_date": cutover.Format(time.DateOnly), "documents": len(documents), "reason": reason,
	})
}

// openingInvoiceNumber is the number the document had in the old books.
func openingInvoiceNumber(doc map[string]any) string {
	if ref := crud.Stringify(doc["supplier_invoice_ref"]); ref != "" {
		return ref
	}
	return crud.Stringify(doc["invoice_number"])
}

// lockOpeningInvoices locks the set's invoices and bills and refuses the
// reversal when one of them has been paid or credited.
func (s *DefaultService) lockOpeningInvoices(ctx context.Context, resolved tenant.ResolvedScope, setID string) ([]map[string]any, error) {
	var documents []map[string]any
	pageSize := int32(pagination.InternalScanBatch)
	for more := true; more; {
		filters := map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "opening_balance_id": setID,
			"deleted_at": nil, "__skip_total": true,
		}
		if n := len(documents); n > 0 {
			filters["id"] = map[string]any{"$gt": crud.Stringify(documents[n-1]["id"])}
		}
		rows, _, err := s.invoices.Repo().ListForUpdate(ctx, "Invoice", filters, pageSize, 0)
		if err != nil {
			return nil, fmt.Errorf("lock opening documents: %w", err)
		}
		documents, more = append(documents, rows...), int32(len(rows)) == pageSize
	}
	numbers := make(map[string]string, len(documents))
	ids := make([]string, 0, len(documents))
	for _, doc := range documents {
		if !invoiceStatusPostable(lowerStatus(doc["status"])) {
			continue
		}
		if conv.ToFloat64(doc["amount_paid"]) > 0.00005 {
			return nil, apperr.Conflict(fmt.Sprintf("A payment or credit is applied to %s. Void it first, then take the opening balances back.", openingInvoiceNumber(doc)))
		}
		id := crud.Stringify(doc["id"])
		numbers[id] = openingInvoiceNumber(doc)
		ids = append(ids, id)
	}
	credited := ""
	for _, batch := range batches(ids) {
		if err := s.eachRow(ctx, resolved, "Invoice", map[string]any{"credited_invoice_id": map[string]any{"$in": batch}, "deleted_at": nil},
			[]string{"id", "status", "credited_invoice_id"}, func(note map[string]any) {
				if creditCounts(invoiceStatusOf(note)) {
					credited = numbers[crud.Stringify(note["credited_invoice_id"])]
				}
			}); err != nil {
			return nil, err
		}
	}
	if credited != "" {
		return nil, apperr.Conflict(fmt.Sprintf("A credit note was issued against %s. Cancel it first, then take the opening balances back.", credited))
	}
	return documents, nil
}

// openingDocumentJournals are the journals of the documents that still stand:
// one that was cancelled before has its reversal already.
func (s *DefaultService) openingDocumentJournals(ctx context.Context, resolved tenant.ResolvedScope, documents []map[string]any) ([]string, error) {
	var keys, journals []string
	for _, doc := range documents {
		if invoiceStatusPostable(lowerStatus(doc["status"])) {
			keys = append(keys, documentJournalKey("invoice", crud.Stringify(doc["id"])))
		}
	}
	for _, batch := range batches(keys) {
		if err := s.eachRow(ctx, resolved, "JournalEntry", map[string]any{"dedupe_key": map[string]any{"$in": batch}, "deleted_at": nil},
			[]string{"id"}, func(row map[string]any) { journals = append(journals, crud.Stringify(row["id"])) }); err != nil {
			return nil, err
		}
	}
	if len(journals) != len(keys) {
		return nil, fmt.Errorf("%d of %d opening documents have a journal", len(journals), len(keys))
	}
	return journals, nil
}

// mirroredOpeningLines is the journal that takes the given ones back: what
// they left on each account, by customer and supplier, on the other side.
func (s *DefaultService) mirroredOpeningLines(ctx context.Context, resolved tenant.ResolvedScope, journals []string) ([]types.TransactionLedger, error) {
	decimals, err := s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	type key struct{ account, customer, supplier string }
	net := map[key]float64{}
	var order []key
	for _, batch := range batches(journals) {
		if err := s.eachRow(ctx, resolved, "TransactionLedger", map[string]any{"journal_id": map[string]any{"$in": batch}, "deleted_at": nil},
			[]string{"id", "account_id", "customer_id", "supplier_id", "debit", "credit"}, func(row map[string]any) {
				k := key{crud.Stringify(row["account_id"]), crud.Stringify(row["customer_id"]), crud.Stringify(row["supplier_id"])}
				if _, seen := net[k]; !seen {
					order = append(order, k)
				}
				net[k] += conv.ToFloat64(row["debit"]) - conv.ToFloat64(row["credit"])
			}); err != nil {
			return nil, err
		}
	}
	lines := make([]types.TransactionLedger, 0, len(order))
	for _, k := range order {
		if v := money.Round(net[k], decimals); v != 0 {
			line := openingLedgerLine(k.account, -v)
			line.CustomerID, line.SupplierID = k.customer, k.supplier
			lines = append(lines, line)
		}
	}
	return lines, nil
}
