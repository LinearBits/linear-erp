package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/salesperson"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Commission on a sales invoice. The invoice names its salesperson, and the
// rule that covers them says whether an invoice earns when it is issued or
// when it is paid in full. A till sale's own invoice earns nothing: the sale
// did. Each credit note takes back its share, and an invoice that is cancelled,
// or no longer paid where payment is what earns, takes back the rest.
//
// Nothing here depends on which event came first or how often: every event of
// an invoice or of a credit note against it locks the invoice and makes its
// entries what the documents say they are.

const entityInvoice = "Invoice"

// invoiceEntryTypes are the entries an invoice writes itself.
var invoiceEntryTypes = []string{
	commissionstypes.EntryTypeInvoice, commissionstypes.EntryTypeCreditClawback, commissionstypes.EntryTypeVoidClawback,
}

// invoiceEvents are the events after which an invoice's commission can differ:
// it is issued, paid, cancelled, or its payment is taken back.
var invoiceEvents = []events.Type{
	events.InvoiceCreated, events.InvoicePaid, events.InvoiceVoided, events.CreditNoteIssued, events.EntityStatusChanged,
}

func (s *Service) onInvoiceChanged(ctx context.Context, evt events.Event) error {
	if evt.EntityID == "" || conv.AsString(evt.Payload["entity_type"]) != entityInvoice {
		return nil
	}
	on, err := events.PluginEnabledForEvent(ctx, "commissions", s.deps.PluginEnabled, evt)
	if err != nil {
		return err
	}
	ctx = eventScopeContext(ctx, evt)
	scope := tenant.FromContext(ctx)
	id := evt.EntityID
	invoice, err := s.scopedInvoice(ctx, scope, id)
	if err == nil && invoice != nil && invoicekind.Classify(conv.AsString(invoice["invoice_type"])) == invoicekind.SalesCredit {
		if id = strings.TrimSpace(conv.AsString(invoice["credited_invoice_id"])); id == "" {
			return nil
		}
		invoice, err = s.scopedInvoice(ctx, scope, id)
	}
	// The salesperson is fixed when an invoice is issued, so one that names
	// nobody never earned anything either.
	if err == nil && invoice != nil && invoiceSalesperson(invoice) != "" {
		err = s.reconcileInvoice(ctx, scope, id, on)
	}
	if err != nil {
		logCommissionFailure(ctx, "commissions.invoice_failed", "on_invoice_changed", "reconcile", "", err)
	}
	return err
}

// scopedInvoice reads an invoice of the scope's company, nil when there is none.
func (s *Service) scopedInvoice(ctx context.Context, scope tenant.Scope, id string) (map[string]any, error) {
	invoice, err := s.deps.CRUD.Get(ctx, entityInvoice, id)
	if apperr.IsNotFound(err) || err == nil && !rowInScope(invoice, scope) {
		return nil, nil
	}
	return invoice, err
}

// invoiceSalesperson is who an invoice earns commission for, if it can earn
// any: a customer's invoice, not a till sale's, nor one brought over from the
// books kept before.
func invoiceSalesperson(invoice map[string]any) string {
	if invoicekind.Classify(conv.AsString(invoice["invoice_type"])) != invoicekind.Sales ||
		strings.TrimSpace(conv.AsString(invoice["sale_id"])) != "" || conv.ToBool(invoice["is_opening"]) {
		return ""
	}
	return strings.TrimSpace(conv.AsString(invoice[salesperson.Field]))
}

// documentIssued reports an invoice or credit note that is in the books.
func documentIssued(doc map[string]any) bool {
	switch strings.ToLower(strings.TrimSpace(conv.AsString(doc["status"]))) {
	case "sent", "partially_paid", "paid", "overdue":
		return conv.ToTime(doc["deleted_at"]).IsZero()
	}
	return false
}

// invoiceEarns reports whether an invoice, as it stands, earns by a rule that
// pays on earnOn.
func invoiceEarns(invoice map[string]any, earnOn string) bool {
	return documentIssued(invoice) &&
		(earnOn != commissionstypes.EarnOnPaid || strings.EqualFold(strings.TrimSpace(conv.AsString(invoice["status"])), "paid"))
}

// invoiceReconciliation is one invoice, locked, with the entries it has.
type invoiceReconciliation struct {
	s        *Service
	scope    tenant.Scope
	invoice  map[string]any
	id       string
	rows     []map[string]any
	loc      *time.Location
	now      time.Time
	decimals int
	gifts    *giftCardProducts
}

// reconcileInvoice makes an invoice's entries what its documents say. With
// commissions off (on is false) an invoice that never earned is left alone.
func (s *Service) reconcileInvoice(ctx context.Context, scope tenant.Scope, id string, on bool) error {
	decimals, err := s.companyDecimals(ctx)
	if err != nil {
		return err
	}
	r := &invoiceReconciliation{
		s: s, scope: scope, id: id, now: s.deps.Now(ctx), decimals: decimals,
		loc:   companyday.Location(ctx, s.deps.CRUD, scope.CompanyID),
		gifts: newGiftCardProducts(s.deps.CRUD, scope, decimals),
	}
	// Read committed, so that after waiting for the lock it reads the entries its
	// holder wrote.
	return db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		own := map[string]any{"tenant_id": scope.TenantID, "company_id": scope.CompanyID}
		locked, _, err := s.deps.CRUD.ListForUpdate(ctx, entityInvoice, withFilter(own, "id", id), 1, 0)
		if err != nil || len(locked) == 0 {
			return err
		}
		// A list may leave the lines out, and the gift card share needs them.
		if r.invoice, err = s.deps.CRUD.Get(ctx, entityInvoice, id); err != nil {
			return err
		}
		if r.rows, err = s.lockEntries(ctx, withFilter(own, "invoice_id", id)); err != nil || !on && len(r.rows) == 0 {
			return err
		}
		return r.run(ctx)
	})
}

func withFilter(own map[string]any, field string, value any) map[string]any {
	out := make(map[string]any, len(own)+1)
	for k, v := range own {
		out[k] = v
	}
	out[field] = value
	return out
}

// lockEntries locks every entry matching filters, in the order of their ids.
func (s *Service) lockEntries(ctx context.Context, filters map[string]any) ([]map[string]any, error) {
	rows, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, err := s.deps.CRUD.ListForUpdate(ctx, entityCommissionEntry, pagination.SkipTotal(filters), limit, offset)
		return page, err
	})
	slices.SortFunc(rows, func(a, b map[string]any) int {
		return strings.Compare(conv.AsString(a["id"]), conv.AsString(b["id"]))
	})
	return rows, err
}

// run lets a rule of the company judge what the invoice earns. What takes it
// back again follows from the documents.
func (r *invoiceReconciliation) run(ctx context.Context) error {
	follows := rulehooks.Settled(ctx)
	standing, attempts, closed := standingInvoiceEntry(r.rows)
	if standing != nil && !invoiceEarns(r.invoice, standing.EarnOn) {
		taken, err := r.takeBack(follows, *standing)
		if err != nil {
			return err
		}
		if taken {
			standing = nil
		}
	}
	if standing == nil {
		if closed || !documentIssued(r.invoice) {
			return nil
		}
		earned, err := r.earn(ctx, attempts)
		if err != nil || earned == nil {
			return err
		}
		standing = earned
	}
	return r.applyCreditNotes(follows, *standing)
}

// standingInvoiceEntry finds the entry an invoice's commission now rests on:
// the one not voided nor taken back. attempts counts every one it ever had.
// closed reports that a manager voided one of them, or what took it back, by
// hand: no later event decides that again.
func standingInvoiceEntry(rows []map[string]any) (standing *entryView, attempts int, closed bool) {
	takenBack := map[string]bool{}
	for _, row := range rows {
		e, _ := viewEntry(row)
		switch e.Type {
		case commissionstypes.EntryTypeInvoice:
			attempts++
			closed = closed || voidedByHand(row)
		case commissionstypes.EntryTypeVoidClawback:
			takenBack[e.SourceEntryID] = true
			closed = closed || voidedByHand(row) && e.CreditNoteID == ""
		}
	}
	for _, row := range rows {
		if e, live := viewEntry(row); live && e.Type == commissionstypes.EntryTypeInvoice && !takenBack[e.ID] {
			standing = &e
		}
	}
	return standing, attempts, closed
}

// voidedByHand reports an entry a manager voided, not an event.
func voidedByHand(row map[string]any) bool {
	return strings.EqualFold(strings.TrimSpace(conv.AsString(row["status"])), "voided") &&
		strings.TrimSpace(conv.AsString(row["voided_by_id"])) != ""
}

// base is what a document counts for commission: its goods and services before
// tax, without gift cards, in the company's currency at the invoice's rate.
func (r *invoiceReconciliation) base(ctx context.Context, doc map[string]any) (float64, error) {
	gifts, err := returnGiftCardNet(ctx, r.gifts, doc)
	if err != nil {
		return 0, err
	}
	rate := conv.ToFloat64(r.invoice["exchange_rate"])
	if rate <= 0 {
		rate = 1
	}
	net := conv.ToFloat64(doc["total"]) - conv.ToFloat64(doc["tax"]) - gifts
	return money.Round(max(net, 0)*rate, r.decimals), nil
}

// day is the company's day of a document's date, today when it has none.
func (r *invoiceReconciliation) day(value any) time.Time {
	if at := conv.ToTime(value); !at.IsZero() {
		return companyday.OfDocument(at, r.loc)
	}
	return companyday.Date(r.now, r.loc)
}

// held is what the invoice's entries pay as they stand, less what took it back.
func (r *invoiceReconciliation) held() float64 {
	sum := 0.0
	for _, row := range r.rows {
		if e, live := viewEntry(row); live && slices.Contains(invoiceEntryTypes, e.Type) {
			sum += e.Amount
		}
	}
	return money.Round(sum, r.decimals)
}

// earn writes the invoice's commission, or nothing when no rule pays for it as
// it stands. attempt makes the entry of an invoice paid again after its payment
// was taken back a new one, for what the salesperson did not keep of the last.
func (r *invoiceReconciliation) earn(ctx context.Context, attempt int) (*entryView, error) {
	base, err := r.base(ctx, r.invoice)
	if err != nil || base <= 0 {
		return nil, err
	}
	employeeID := invoiceSalesperson(r.invoice)
	calcCtx, decisions := logicinvoke.WithDecisions(ctx)
	calc, err := r.s.calculate(calcCtx, commissionCalcInput{
		EmployeeID: employeeID, InvoiceID: r.id, SalesChannel: salesChannelInvoice, Base: base,
		EffectiveDay: r.day(r.invoice["invoice_date"]), Decimals: r.decimals,
	})
	calc.Amount = money.Round(calc.Amount-max(r.held(), 0), r.decimals)
	if err != nil || calc.Amount <= 0 || !invoiceEarns(r.invoice, calc.EarnOn) {
		return nil, err
	}
	earned := r.day(r.invoice["invoice_date"])
	if calc.EarnOn == commissionstypes.EarnOnPaid {
		earned = r.day(r.invoice["paid_at"])
	}
	payload := r.payload(commissionstypes.EntryTypeInvoice, employeeID, calc.Amount, earned)
	payload["commission_base"], payload["earn_on"] = base, calc.EarnOn
	payload["event_key"] = fmt.Sprintf("invoice:%s:%d", r.id, attempt+1)
	calc.describe(payload)
	if raw, ok := logicinvoke.PayloadWithDecisions(nil, decisions.List()); ok {
		payload["raw_payload"] = raw
	}
	return r.create(ctx, payload)
}

func (r *invoiceReconciliation) payload(entryType, employeeID string, amount float64, earned time.Time) map[string]any {
	return map[string]any{
		"employee_id": employeeID, "commission_amount": amount, "status": "pending", "entry_type": entryType,
		"invoice_id": r.id, "earned_date": earned.Format(time.DateOnly),
		"tenant_id": r.scope.TenantID, "company_id": r.scope.CompanyID,
	}
}

func (r *invoiceReconciliation) create(ctx context.Context, payload map[string]any) (*entryView, error) {
	created, err := r.s.bookEntry(ctx, payload)
	if err != nil || created == nil {
		return nil, err
	}
	r.rows = append(r.rows, created)
	e, _ := viewEntry(created)
	return &e, nil
}

// chainOf lists what rests on an invoice's entry: itself, what credit notes
// took back from it, and what a cancelled credit note gave back of that.
func chainOf(rows []map[string]any, primaryID string) []entryView {
	in := map[string]bool{primaryID: true}
	var out []entryView
	for _, sourceTypes := range [][]string{
		{commissionstypes.EntryTypeInvoice}, {commissionstypes.EntryTypeCreditClawback}, {commissionstypes.EntryTypeVoidClawback},
	} {
		for _, row := range rows {
			e, live := viewEntry(row)
			if !live || !slices.Contains(sourceTypes, e.Type) || !in[e.ID] && !in[e.SourceEntryID] {
				continue
			}
			in[e.ID] = true
			out = append(out, e)
		}
	}
	return out
}

// takeBack undoes an invoice's commission, as far as the clawback rule says:
// what is not paid out is voided, and what is comes back as one entry against
// the salesperson's next pay. A part of it comes back as such an entry alone.
// It reports whether anything was taken: if not, the commission stands.
func (r *invoiceReconciliation) takeBack(ctx context.Context, primary entryView) (bool, error) {
	cause, reason, at := clawbackCauseInvoiceCancelled, "invoice cancelled", r.day(r.invoice["voided_at"])
	if documentIssued(r.invoice) {
		cause, reason, at = clawbackCauseInvoiceUnpaid, "invoice no longer paid", r.day(nil)
	}
	chain := chainOf(r.rows, primary.ID)
	held := 0.0
	for _, e := range chain {
		held += e.Amount
	}
	var policy clawbackPolicyResult
	if held = money.Round(held, r.decimals); held > 0 {
		policy = evaluateCommissionClawbackPolicy(ctx, clawbackCase{
			cause: cause, reason: conv.AsString(r.invoice["void_reason"]), days: daysBetween(r.day(r.invoice["invoice_date"]), at),
			paid: primary.Settled(), amount: held, value: primary.Base,
		})
		if share := policy.share(); share < 100 {
			part := money.Round(held*share/100, r.decimals)
			if part <= 0 {
				return false, r.s.keepCommission(ctx, r.row(primary.ID), reason, policy)
			}
			return true, r.reverse(ctx, primary, -part, reason, policy)
		}
	}
	settled := 0.0
	for _, e := range chain {
		if e.Settled() {
			settled += e.Amount
			continue
		}
		if err := r.s.voidOpenEntry(ctx, r.row(e.ID), r.now, r.decimals, reason); err != nil {
			return false, err
		}
	}
	if settled = money.Round(settled, r.decimals); settled == 0 {
		return true, nil
	}
	return true, r.reverse(ctx, primary, -settled, reason, policy)
}

// reverse writes the entry that gives back amount of a paid one.
func (r *invoiceReconciliation) reverse(ctx context.Context, of entryView, amount float64, reason string, policy clawbackPolicyResult) error {
	payload := r.payload(commissionstypes.EntryTypeVoidClawback, of.EmployeeID, amount, companyday.Date(r.now, r.loc))
	payload["source_entry_id"], payload["adjustment_reason"] = of.ID, reason
	policy.sign(payload)
	setIfNotEmpty(payload, "credit_note_id", of.CreditNoteID)
	payload["event_key"] = "void:" + of.ID
	_, err := r.create(ctx, payload)
	return err
}

func (r *invoiceReconciliation) row(id string) map[string]any {
	for _, row := range r.rows {
		if conv.AsString(row["id"]) == id {
			return row
		}
	}
	return nil
}

// applyCreditNotes takes back, for each issued credit note against the invoice,
// its share of the commission, and gives back what a credit note cancelled
// since had taken.
func (r *invoiceReconciliation) applyCreditNotes(ctx context.Context, primary entryView) error {
	notes, err := r.creditNotes(ctx)
	if err != nil {
		return err
	}
	// An invoice paid again after a part of its commission was taken back pays
	// it by two entries: a credit note takes its share of both.
	remaining, whole, returned := r.held(), r.held(), map[string]bool{}
	for _, e := range chainOf(r.rows, primary.ID) {
		if e.ID != primary.ID {
			whole -= e.Amount
		}
	}
	for _, row := range r.rows {
		if e, _ := viewEntry(row); e.Type == commissionstypes.EntryTypeVoidClawback {
			returned[e.SourceEntryID] = true
		}
	}
	// taken are the credit notes that are done with: they took their share, or
	// a manager decided they take none.
	attempts, taken := map[string]int{}, map[string]bool{}
	for _, row := range slices.Clone(r.rows) {
		e, live := viewEntry(row)
		if e.Type != commissionstypes.EntryTypeCreditClawback || e.SourceEntryID != primary.ID {
			continue
		}
		attempts[e.CreditNoteID]++
		switch {
		case voidedByHand(row):
			taken[e.CreditNoteID] = true
			continue
		case !live || returned[e.ID]:
			continue
		case notes.issued(e.CreditNoteID):
			taken[e.CreditNoteID] = true
			continue
		}
		remaining -= e.Amount
		if e.Settled() {
			err = r.reverse(ctx, e, -e.Amount, "credit note cancelled", clawbackPolicyResult{})
		} else {
			err = r.s.voidOpenEntry(ctx, row, r.now, r.decimals, "credit note cancelled")
		}
		if err != nil {
			return err
		}
	}
	share := func(net float64) float64 {
		return money.Round(whole*min(net/primary.Base, 1), r.decimals)
	}
	credited := 0.0
	for _, note := range notes {
		before := credited
		credited += note.base
		if taken[note.id] || primary.Base <= 0 {
			continue
		}
		amount := money.Round(min(share(credited)-share(before), remaining), r.decimals)
		if amount <= 0 {
			continue
		}
		policy := evaluateCommissionClawbackPolicy(ctx, clawbackCase{
			cause: clawbackCauseCreditNote, reason: note.reason, days: daysBetween(r.day(r.invoice["invoice_date"]), r.day(note.date)),
			paid: primary.Settled(), amount: amount, value: note.base,
		})
		if amount = money.Round(amount*policy.share()/100, r.decimals); amount <= 0 {
			if err := r.s.keepCommission(ctx, r.row(primary.ID), note.label(), policy); err != nil {
				return err
			}
			continue
		}
		payload := r.payload(commissionstypes.EntryTypeCreditClawback, primary.EmployeeID, -amount, r.day(note.date))
		payload["source_entry_id"], payload["credit_note_id"] = primary.ID, note.id
		payload["adjustment_reason"] = note.label()
		payload["event_key"] = fmt.Sprintf("credit:%s:%s:%d", note.id, primary.ID, attempts[note.id]+1)
		policy.sign(payload)
		if _, err := r.create(ctx, payload); err != nil {
			return err
		}
		remaining -= amount
	}
	return nil
}

type creditNote struct {
	id, number, reason string
	base               float64
	date, created      time.Time
}

func (n creditNote) label() string {
	if n.number != "" {
		return "credit note " + n.number
	}
	return "credit note"
}

type creditNotes []creditNote

func (list creditNotes) issued(id string) bool {
	return slices.ContainsFunc(list, func(n creditNote) bool { return n.id == id })
}

// creditNotes lists the issued credit notes against the invoice, oldest first.
func (r *invoiceReconciliation) creditNotes(ctx context.Context) (creditNotes, error) {
	rows, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, err := r.s.deps.CRUD.List(ctx, entityInvoice, pagination.SkipTotal(map[string]any{
			"tenant_id": r.scope.TenantID, "company_id": r.scope.CompanyID, "credited_invoice_id": r.id,
			"__fields": []string{"id", "tenant_id", "company_id", "invoice_type", "status", "total", "tax", "items", "invoice_number", "invoice_date", "notes", "created_at", "deleted_at"},
		}), limit, offset)
		return page, err
	})
	if err != nil {
		return nil, err
	}
	var out creditNotes
	for _, row := range rows {
		if !rowInScope(row, r.scope) || !documentIssued(row) ||
			invoicekind.Classify(conv.AsString(row["invoice_type"])) != invoicekind.SalesCredit {
			continue
		}
		base, err := r.base(ctx, row)
		if err != nil {
			return nil, err
		}
		if base <= 0 {
			continue
		}
		out = append(out, creditNote{
			id: strings.TrimSpace(conv.AsString(row["id"])), number: strings.TrimSpace(conv.AsString(row["invoice_number"])),
			reason: strings.TrimSpace(conv.AsString(row["notes"])), base: base,
			date: conv.ToTime(row["invoice_date"]), created: conv.ToTime(row["created_at"]),
		})
	}
	slices.SortFunc(out, func(a, b creditNote) int {
		return cmp.Or(a.created.Compare(b.created), strings.Compare(a.id, b.id))
	})
	return out, nil
}
