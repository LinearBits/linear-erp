package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ProcessInvoiceAccounting creates double-entry journal entries for an invoice.
func (s *DefaultService) ProcessInvoiceAccounting(
	ctx context.Context,
	req types.ProcessInvoiceAccountingRequest,
) (*types.AccountingResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ProcessInvoiceAccounting")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "ProcessInvoiceAccounting")

	invoiceID := req.InvoiceID
	if invoiceID == "" {
		return nil, apperr.Validation("invoice_id is required")
	}

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	tenantID := resolved.TenantID
	companyID := resolved.CompanyID

	invoiceRaw, err := s.invoices.Get(ctx, invoiceID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil, err
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, "finance.accounting.get_invoice_failed", "finance.service.ProcessInvoiceAccounting", "get_invoice", err)
	}
	if invoiceRaw == nil || !rowInScope(invoiceRaw, tenantID, companyID) {
		return nil, apperr.NotFound("Invoice", invoiceID)
	}
	if invoiceIsPOSSale(invoiceRaw) {
		return &types.AccountingResponse{Success: true, Message: "POS sale invoice: the sale journal books its receivable, revenue and tax; no separate invoice journal"}, nil
	}
	if conv.ToBool(invoiceRaw["is_opening"]) {
		return &types.AccountingResponse{Success: true, Message: "opening balance: posted with the company's opening balances; no separate invoice journal"}, nil
	}
	var invoice types.Invoice
	if err := conv.ToStruct(invoiceRaw, &invoice); err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "finance.accounting.convert_invoice_failed", "finance.service.ProcessInvoiceAccounting", "convert_invoice", err)
	}
	if !invoiceStatusPostable(invoice.Status) {
		return nil, apperr.Validation(fmt.Sprintf("invoice status %q cannot be journaled; issue the invoice first", invoice.Status))
	}

	kind := invoicekind.Classify(invoice.InvoiceType)
	// Credit notes may be stored with negative amounts; the journal direction
	// comes from the document kind, the amounts are magnitudes.
	total := math.Abs(invoice.Total)
	taxAmount := math.Abs(invoice.Tax)
	if total <= 0 {
		return nil, apperr.Validation("invoice total must be non-zero to journal")
	}
	if taxAmount > total {
		return nil, apperr.Validation("invoice tax_amount cannot exceed total")
	}
	invoiceNumber := invoice.InvoiceNumber

	now := time.Now()
	postingDate, explicitDate := invoicePostingDate(invoiceRaw, now)
	// The journal's day, which is also the day the bill counts against a budget.
	journalDate := s.accountingDay(ctx, companyID, postingDate, explicitDate)

	// The ledger is kept in the company base currency: a foreign-currency
	// invoice posts at the rate in force on the journal's day; the invoice
	// keeps its own currency and amounts and records the rate.
	fx, err := s.documentFXFor(ctx, tenantID, companyID, invoice.Currency, journalDate, "Invoice "+invoiceNumber)
	if err != nil {
		return nil, err
	}
	total = fx.toBase(total)
	taxAmount = fx.toBase(taxAmount)

	var assets []codedAmount
	ledgerEntries, err := s.buildInvoiceJournalLines(ctx, tenantID, companyID, kind, invoiceRaw, &invoice, fx, total, taxAmount, &assets)
	if err != nil {
		return nil, err
	}
	var journalTotal float64
	for _, e := range ledgerEntries {
		journalTotal += e.Debit
	}

	var budgetReqs []plugincaps.BudgetCheckRequest
	if kind == invoicekind.Purchase {
		if budgetReqs, err = s.purchaseInvoiceBudgetRequests(ctx, tenantID, companyID, invoiceID, invoiceRaw, journalDate, total-taxAmount); err != nil {
			return nil, err
		}
	}
	var budgetWarnings []string

	journalID := uuid.New().String()

	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		journalID = uuid.New().String()

		// Lock the invoice and re-check its status: a void/cancel committed
		// after the unlocked read above must not be journaled, and a void
		// running now waits for this posting and then reverses it.
		lockedInvoices, _, lockErr := s.invoices.Repo().ListForUpdate(txCtx, "Invoice", map[string]any{
			"id": invoiceID, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
		}, 1, 0)
		if lockErr != nil {
			return fmt.Errorf("lock invoice: %w", lockErr)
		}
		if len(lockedInvoices) == 0 || lockedInvoices[0] == nil {
			return apperr.NotFound("Invoice", invoiceID)
		}
		invoiceRaw = lockedInvoices[0]
		if invoiceIsPOSSale(invoiceRaw) || conv.ToBool(invoiceRaw["is_opening"]) {
			return apperr.Conflict("invoice can no longer be journaled separately")
		}
		if err := conv.ToStruct(invoiceRaw, &invoice); err != nil {
			return fmt.Errorf("convert locked invoice: %w", err)
		}
		if !invoiceStatusPostable(invoice.Status) {
			return apperr.Validation(fmt.Sprintf("invoice status %q cannot be journaled; issue the invoice first", invoice.Status))
		}

		// Idempotency check: if a journal already exists for this invoice, reuse it and skip re-posting.
		existingInvoiceJournal, idempotencyErr := s.postedJournalByDedupeKey(txCtx, tenantID, companyID, documentJournalKey("invoice", invoiceID))
		if idempotencyErr != nil {
			return fmt.Errorf("idempotency check: %w", idempotencyErr)
		}
		if existingInvoiceJournal != nil {
			journalID = existingInvoiceJournal.ID
			// Posted by the save hook: report the budget position the
			// posting was checked against (over-budget warnings, "warn" mode).
			budgetWarnings = nil
			for _, req := range budgetReqs {
				res, budgetErr := s.checkBudget(txCtx, req)
				if budgetErr != nil {
					if !apperr.IsBadRequest(budgetErr) {
						logging.InfraEvent(txCtx, slog.LevelWarn, "finance.accounting.replay_budget_check_failed",
							logging.ErrorAttr(budgetErr),
							slog.String("invoice_id", invoiceID),
						)
					}
					continue
				}
				budgetWarnings = append(budgetWarnings, res...)
			}
			return nil
		}

		// Re-derive totals, tax, FX, dates, budget checks, and journal lines
		// from the locked invoice so concurrent updates between the initial
		// read and FOR UPDATE cannot cause stale postings.
		kind = invoicekind.Classify(invoice.InvoiceType)
		invoiceNumber = invoice.InvoiceNumber
		total = math.Abs(invoice.Total)
		taxAmount = math.Abs(invoice.Tax)
		if total <= 0 {
			return apperr.Validation("invoice total must be non-zero to journal")
		}
		if taxAmount > total {
			return apperr.Validation("invoice tax_amount cannot exceed total")
		}
		postingDate, explicitDate = invoicePostingDate(invoiceRaw, now)
		journalDate = s.accountingDay(txCtx, companyID, postingDate, explicitDate)
		fx, err = s.documentFXFor(txCtx, tenantID, companyID, invoice.Currency, journalDate, "Invoice "+invoiceNumber)
		if err != nil {
			return err
		}
		total = fx.toBase(total)
		taxAmount = fx.toBase(taxAmount)
		if kind == invoicekind.Purchase {
			if budgetReqs, err = s.purchaseInvoiceBudgetRequests(txCtx, tenantID, companyID, invoiceID, invoiceRaw, journalDate, total-taxAmount); err != nil {
				return err
			}
		} else {
			budgetReqs = nil
		}

		budgetWarnings = nil
		budgetCtx, decisions := logicinvoke.WithDecisions(txCtx)
		for _, req := range budgetReqs {
			warnings, err := s.checkBudget(budgetCtx, req)
			if err != nil {
				return err
			}
			budgetWarnings = append(budgetWarnings, warnings...)
		}
		if raw, ok := payloadAfterChecks(invoiceRaw["raw_payload"], decisions.List(), budgetWarnings); ok {
			if _, err := s.invoices.Repo().Update(txCtx, "Invoice", invoiceID, map[string]any{"raw_payload": raw}); err != nil {
				return fmt.Errorf("keep the bill's budget check: %w", err)
			}
		}
		// Rebuild journal lines inside the posting transaction using the locked
		// invoice; for a receipt's or PO's bill this also re-reads accrued and
		// prior-billed amounts under lock so concurrent bills cannot double-clear
		// the accrual.
		assets = nil
		rebuilt, err := s.buildInvoiceJournalLines(txCtx, tenantID, companyID, kind, invoiceRaw, &invoice, fx, total, taxAmount, &assets)
		if err != nil {
			return err
		}
		ledgerEntries, journalTotal = rebuilt, 0
		for _, e := range ledgerEntries {
			journalTotal += e.Debit
		}
		if fx.Foreign {
			ratePatch := map[string]any{"exchange_rate": fx.Rate}
			if _, err := s.invoices.Repo().Update(txCtx, "Invoice", invoiceID, ratePatch); err != nil {
				return fmt.Errorf("record invoice exchange rate: %w", err)
			}
			if err := crud.PublishUpdated(rulehooks.Settled(txCtx), "Invoice", invoiceID, invoiceRaw, ratePatch); err != nil {
				return fmt.Errorf("announce invoice exchange rate: %w", err)
			}
		}

		journal := &types.Journal{
			BaseModel: types.BaseModel{
				ID:        journalID,
				TenantID:  tenantID,
				CompanyID: companyID,
				CreatedAt: now,
				UpdatedAt: now,
			},
			JournalType:     "invoice",
			Status:          "posted",
			ReferenceType:   "invoice",
			ReferenceID:     invoiceID,
			DedupeKey:       documentJournalKey("invoice", invoiceID),
			ReferenceNumber: invoiceNumber,
			TotalDebit:      journalTotal,
			TotalCredit:     journalTotal,
			IsAutoGenerated: true,
			Description:     "Auto-generated journal for invoice " + invoiceNumber,
			Notes:           fx.note(),
			JournalDate:     &journalDate,
			CostSource:      plugincaps.CostSource{CostCenterID: crud.Stringify(invoiceRaw["cost_center_id"])},
		}
		entries := append([]types.TransactionLedger(nil), ledgerEntries...)
		stampLedgerLines(entries, journal)
		for i := range entries {
			entries[i].Status = "posted"
		}

		if err := s.persistJournal(txCtx, journal, entries); err != nil {
			return fmt.Errorf("create journal with entries: %w", err)
		}
		journalID = journal.ID
		switch kind {
		case invoicekind.Purchase:
			err = s.putBillAssetsInUse(txCtx, resolved, invoiceID, invoiceNumber, crud.Stringify(invoiceRaw["cost_center_id"]), journalDate, assets)
		case invoicekind.PurchaseCredit:
			err = s.adjustCreditedAssets(txCtx, resolved, invoiceRaw, assets, -1)
		}
		if err != nil {
			return err
		}
		if err := s.recordInvoiceTaxEntries(txCtx, kind, invoiceID, invoiceRaw, fx); err != nil {
			return err
		}
		// A journal posted here rather than by the save hook (a retry) still
		// spreads a deferred invoice's revenue; the schedule is kept once per document.
		if err := s.revenueScheduleAfterSave(txCtx, invoiceID, map[string]any{"status": invoice.Status}, false); err != nil {
			return err
		}

		if err := s.publishInvoiceEvent(txCtx, invoiceIssuedEvent(kind), invoiceRaw); err != nil {
			return fmt.Errorf("publish invoice issued event: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, s.LogInfraError(ctx, "invoice_accounting", err)
	}

	logging.LogAuditTrail(
		ctx, "finance.invoice_accounting.posted", "JournalEntry", journalID, "post_invoice_journal",
		slog.String("invoice_id", invoiceID),
		slog.Float64("total", total),
	)
	return &types.AccountingResponse{Success: true, JournalID: journalID, BudgetWarnings: budgetWarnings}, nil
}

// invoiceIsPOSSale reports an invoice checkout issued for a POS sale. The sale
// journal (sales module, posted in the sale transaction) already books its
// tenders, revenue and tax, so journaling the invoice too would double-book.
func invoiceIsPOSSale(row map[string]any) bool {
	return strings.TrimSpace(crud.Stringify(row["sale_id"])) != ""
}

// invoiceEnforcesCreditLimit: an issued sales invoice is credit given, so it
// goes through the customer's credit limit like a sale on account. A POS
// sale's invoice was checked with its sale, and a sales order's invoice when
// the order was confirmed (or its credit approved).
func invoiceEnforcesCreditLimit(row map[string]any) bool {
	return !invoiceIsPOSSale(row) && strings.TrimSpace(crud.Stringify(row["sales_order_id"])) == "" &&
		invoicekind.Classify(crud.Stringify(row["invoice_type"])) == invoicekind.Sales
}

// invoiceAfterSave does, in an invoice's save transaction, what issuing it
// entails: it journals an issued invoice (a posting the ledger refuses —
// missing account, closed period, no exchange rate, budget over in "block"
// mode — refuses the save), ships a web sales invoice's goods, and refreshes
// the customer's or supplier's balance. Each step is idempotent per invoice.
// A POS sale's invoice is journaled with its sale.
func (s *DefaultService) invoiceAfterSave(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	row, err := s.Repo().Get(ctx, "Invoice", id)
	if err != nil {
		return fmt.Errorf("reload invoice: %w", err)
	}
	if row == nil {
		return nil
	}
	tenantID, companyID := crud.Stringify(row["tenant_id"]), crud.Stringify(row["company_id"])
	resolved, err := tenant.ResolveScope(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	if lowerStatus(row["status"]) == "draft" {
		return nil
	}
	// The credit limit is checked when an invoice is issued. A later write to
	// an issued one (its settlement restored by a voided payment or a
	// cancelled credit note, a cancel) gives no new credit and must land.
	refresh := func(enforce bool) error {
		return s.refreshPartyBalances(ctx, tenantID, companyID, crud.Stringify(row["customer_id"]), crud.Stringify(row["supplier_id"]), enforce && s.invoiceCreditLimitEnforced(ctx, row))
	}
	refreshBalances := func() error { return refresh(true) }
	if invoiceIsPOSSale(row) || !invoiceStatusPostable(crud.Stringify(row["status"])) {
		if err := refresh(false); err != nil {
			return err
		}
		return s.syncOrderPaymentStatus(ctx, tenantID, companyID, invoicedOrder(row), false)
	}
	base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	kind := invoicekind.Classify(crud.Stringify(row["invoice_type"]))
	// A zero total has no receivable or revenue to journal. Goods on a free
	// sales invoice still leave the warehouse (and their cost is posted).
	zero := money.ToMinor(conv.ToFloat64(row["total"]), money.Decimals(documentCurrency(row, base))) == 0
	if zero && !(kind == invoicekind.Sales && invoiceHasProductLines(row)) {
		if err := s.billInvoiceSources(ctx, kind, row); err != nil {
			return err
		}
		return refreshBalances()
	}
	existing, err := s.postedJournalByDedupeKey(ctx, tenantID, companyID, documentJournalKey("invoice", id))
	if err != nil {
		return err
	}
	if existing != nil {
		if err := refresh(false); err != nil {
			return err
		}
		if err := s.markLinkedSalesOrderInvoiced(ctx, row, false); err != nil {
			return err
		}
		return s.syncOrderPaymentStatus(ctx, tenantID, companyID, invoicedOrder(row), false)
	}
	// The customer before the goods, as confirming an order locks them.
	if (kind == invoicekind.Sales || kind == invoicekind.SalesCredit) && invoiceHasProductLines(row) {
		if err := s.lockInvoiceCustomer(ctx, row); err != nil {
			return err
		}
	}
	// Issued now: the goods ship with the posting, in one transaction.
	if kind == invoicekind.Sales && invoiceHasProductLines(row) {
		if err := s.invoiceStock.IssueInvoiceStock(ctx, row); err != nil {
			return fmt.Errorf("ship invoice goods: %w", err)
		}
	}
	// A sales credit note puts its lines marked restock (goods returned) back into stock.
	if kind == invoicekind.SalesCredit && invoiceHasProductLines(row) {
		if err := s.guardCreditNoteRestock(ctx, tenantID, companyID, row); err != nil {
			return err
		}
		if err := s.invoiceStock.RestockCreditNote(ctx, row); err != nil {
			return fmt.Errorf("restock returned goods: %w", err)
		}
	}
	if err := s.billInvoiceSources(ctx, kind, row); err != nil {
		return err
	}
	if !zero {
		if _, err = s.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{
			InvoiceID: id, TenantID: tenantID, CompanyID: companyID,
		}); err != nil {
			return err
		}
	}
	// What the customer paid ahead for this order settles it before the credit
	// limit is checked: it is not owed.
	if orderID := invoicedOrder(row); orderID != "" && !zero && documentCurrency(row, base) == base {
		if err := s.applyOrderDeposits(ctx, depositScope{
			tenantID: tenantID, companyID: companyID, base: base, decimals: money.Decimals(base),
		}, orderID); err != nil {
			return err
		}
	}
	if err := refreshBalances(); err != nil {
		return err
	}
	if !zero {
		// An issued invoice is settled from the credits already on the
		// customer's account; an issued credit note settles their open
		// invoices.
		if kind == invoicekind.Sales || kind == invoicekind.SalesCredit {
			if err := s.applyCustomerCredits(ctx, tenantID, companyID, crud.Stringify(row["customer_id"])); err != nil {
				return err
			}
		}
		// A bill is settled from the credit already with the supplier; a
		// supplier credit note settles their open bills.
		if kind == invoicekind.Purchase || kind == invoicekind.PurchaseCredit {
			if err := s.applySupplierCredits(ctx, tenantID, companyID, crud.Stringify(row["supplier_id"])); err != nil {
				return err
			}
		}
	}
	if err := s.markLinkedSalesOrderInvoiced(ctx, row, true); err != nil {
		return err
	}
	return s.syncOrderPaymentStatus(ctx, tenantID, companyID, invoicedOrder(row), false)
}

// invoicedOrder is the sales order a sales invoice bills, "" for any other.
func invoicedOrder(row map[string]any) string {
	if invoicekind.Classify(crud.Stringify(row["invoice_type"])) != invoicekind.Sales {
		return ""
	}
	return strings.TrimSpace(crud.Stringify(row["sales_order_id"]))
}

// markLinkedSalesOrderInvoiced records an issued sales invoice on its sales
// order (syncSalesOrderBilling): the order is invoiced once its invoices bill
// every line, and processing while part of it is still open. strict refuses an
// order that is not confirmed or processing; a replay of an invoice that is
// already journaled only repairs the order's record.
func (s *DefaultService) markLinkedSalesOrderInvoiced(ctx context.Context, row map[string]any, strict bool) error {
	if invoicekind.Classify(crud.Stringify(row["invoice_type"])) != invoicekind.Sales {
		return nil
	}
	orderID := strings.TrimSpace(crud.Stringify(row["sales_order_id"]))
	if orderID == "" {
		return nil
	}
	order, err := s.Repo().Get(ctx, "SalesOrder", orderID)
	if err != nil {
		return fmt.Errorf("load sales order: %w", err)
	}
	if order == nil {
		if !strict {
			return nil
		}
		return apperr.Validation("the invoice's sales order was not found")
	}
	switch strings.ToLower(strings.TrimSpace(crud.Stringify(order["status"]))) {
	case "confirmed", "processing", "invoiced":
		return s.syncSalesOrderBilling(ctx, order, "", crud.Stringify(row["id"]), false)
	}
	if !strict {
		return nil
	}
	return apperr.Conflict("only a confirmed or processing sales order can be invoiced")
}

// lockInvoiceCustomer locks the invoice's customer: the balance and the credits
// that change with it.
func (s *DefaultService) lockInvoiceCustomer(ctx context.Context, invoice map[string]any) error {
	customerID := strings.TrimSpace(crud.Stringify(invoice["customer_id"]))
	if customerID == "" {
		return nil
	}
	if _, _, err := s.Repo().ListForUpdate(ctx, "Customer", map[string]any{"id": customerID, "__skip_total": true}, 1, 0); err != nil {
		return fmt.Errorf("lock customer: %w", err)
	}
	return nil
}

// lockLinkedSalesOrder locks the sales order the invoice bills; nil when it
// bills none.
func (s *DefaultService) lockLinkedSalesOrder(ctx context.Context, invoice map[string]any) (map[string]any, error) {
	orderID := strings.TrimSpace(crud.Stringify(invoice["sales_order_id"]))
	if orderID == "" {
		return nil, nil
	}
	orders, _, err := s.Repo().ListForUpdate(ctx, "SalesOrder", map[string]any{"id": orderID}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock sales order: %w", err)
	}
	if len(orders) == 0 {
		return nil, nil
	}
	return orders[0], nil
}

// reopenLinkedSalesOrder takes a voided or cancelled invoice off its sales
// order: what it billed is open again, the order goes back to processing (or
// confirmed when no invoice bills it any more) and its open lines' stock is
// held again. The orders list can invoice it again.
func (s *DefaultService) reopenLinkedSalesOrder(ctx context.Context, invoice map[string]any) error {
	if invoicekind.Classify(crud.Stringify(invoice["invoice_type"])) != invoicekind.Sales {
		return nil
	}
	order, err := s.lockLinkedSalesOrder(ctx, invoice)
	if err != nil || order == nil {
		return err
	}
	if companyID := strings.TrimSpace(crud.Stringify(invoice["company_id"])); companyID != "" {
		if other := strings.TrimSpace(crud.Stringify(order["company_id"])); other != "" && other != companyID {
			return nil
		}
	}
	switch strings.ToLower(strings.TrimSpace(crud.Stringify(order["status"]))) {
	case "invoiced", "processing":
		return s.syncSalesOrderBilling(ctx, order, crud.Stringify(invoice["id"]), "", true)
	}
	return nil
}

// invoiceHasProductLines reports an invoice with goods (lines of products),
// as opposed to one only for services described in words.
func invoiceHasProductLines(row map[string]any) bool {
	for _, item := range conv.ExtractItems(row["items"]) {
		if line, ok := item.(map[string]any); ok && strings.TrimSpace(crud.Stringify(line["product_id"])) != "" {
			return true
		}
	}
	return false
}

// invoiceStatusPostable: drafts are not issued yet and cancelled/voided
// invoices must never reach the ledger.
func invoiceStatusPostable(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "draft", "cancelled", "voided":
		return false
	}
	return true
}

// invoicePostingDate dates the journal on the invoice date (a sale's invoice,
// which has none, on its creation), not on the day the accounting call
// happens to run. The bool distinguishes a calendar date from a timestamp.
func invoicePostingDate(raw map[string]any, fallback time.Time) (time.Time, bool) {
	if t := parseJournalDate(raw["invoice_date"]); !t.IsZero() {
		return t, true
	}
	if t := parseJournalDate(raw["created_at"]); !t.IsZero() {
		return t, false
	}
	return fallback, false
}

// rowInScope reports whether a loaded row belongs to the caller's tenant and
// company (empty scope columns are treated as matching).
func rowInScope(row map[string]any, tenantID, companyID string) bool {
	if t := crud.Stringify(row["tenant_id"]); t != "" && tenantID != "" && t != tenantID {
		return false
	}
	if c := crud.Stringify(row["company_id"]); c != "" && companyID != "" && c != companyID {
		return false
	}
	return true
}
