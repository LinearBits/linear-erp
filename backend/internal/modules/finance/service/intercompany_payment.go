package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const (
	intercompanyReference = "intercompany_payment"
	dueFromSymbol         = "intercompany_receivable"
	dueToSymbol           = "intercompany_payable"
)

// sisterPaymentKey marks the save or void of a supplier payment that a payment
// between companies makes; its value is the account of what is due to the other
// company, which stands where a payment names its cash or bank account.
type sisterPaymentKey struct{}

func paysThroughSister(ctx context.Context, account map[string]any) bool {
	due, _ := ctx.Value(sisterPaymentKey{}).(string)
	return due != "" && due == crud.Stringify(account["id"])
}

// refuseSisterPaymentVoid keeps both sides of a payment between companies
// together: the supplier payment it made is taken back with it.
func (s *DefaultService) refuseSisterPaymentVoid(ctx context.Context, tenantID, companyID, paymentID string) error {
	if ctx.Value(sisterPaymentKey{}) != nil {
		return nil
	}
	id, err := s.financeRepo.IntercompanyPaymentOf(ctx, tenantID, companyID, paymentID)
	if err != nil {
		return fmt.Errorf("look for the payment between companies: %w", err)
	}
	if id != "" {
		return apperr.Conflict("Another company of the workspace paid this. Take it back under Finance, Between companies, so both sets of books change together.")
	}
	return nil
}

type sisterPaymentInput struct {
	kind, account, bill, partnerAccount string
	amount                              float64
	currency                            string
	date                                time.Time
	reference, notes, key               string
}

func parseSisterPayment(req types.RecordSisterPaymentRequest) (sisterPaymentInput, error) {
	in := sisterPaymentInput{
		kind: strings.TrimSpace(req.Kind), account: strings.TrimSpace(req.AccountID), bill: strings.TrimSpace(req.BillID),
		partnerAccount: strings.TrimSpace(req.PartnerAccountID), amount: req.Amount, currency: normalizeCurrencyCode(req.Currency),
		reference: strings.TrimSpace(req.Reference), notes: strings.TrimSpace(req.Notes), key: strings.TrimSpace(req.IdempotencyKey),
	}
	switch in.kind {
	case types.SisterPaysBill:
		if in.bill == "" {
			return in, apperr.Validation("Choose the bill that was paid.")
		}
		in.partnerAccount = ""
	case types.SisterPaysExpense:
		if in.partnerAccount == "" {
			return in, apperr.Validation("Choose the expense account of the other company.")
		}
		in.bill = ""
	case types.SisterSendsMoney, types.SisterPaysBack:
		if in.partnerAccount == "" {
			return in, apperr.Validation("Choose the account the money arrives in.")
		}
		in.bill = ""
	default:
		return in, apperr.Validation("kind must be bill, expense, advance or repayment")
	}
	switch {
	case in.account == "":
		return in, apperr.Validation("Choose the account the money leaves.")
	case !(in.amount > 0) || math.IsInf(in.amount, 0):
		return in, apperr.Validation("amount must be positive")
	case in.key == "":
		return in, apperr.Validation("idempotency_key is required")
	case len([]rune(in.reference)) > 200 || len([]rune(in.notes)) > 2000:
		return in, apperr.Validation("Keep the reference under 200 characters and the note under 2000.")
	}
	if raw := strings.TrimSpace(req.Date); raw != "" {
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			return in, apperr.Validation("date must be a YYYY-MM-DD date")
		}
		in.date = d
	}
	return in, nil
}

// sides are the two companies of a payment: who paid, and for whom.
type sides struct{ payer, receiver companyDesk }

func (s *DefaultService) requireBothBooks(both sides, action, kind string) error {
	for _, d := range []companyDesk{both.payer, both.receiver} {
		if err := s.requireAt(d, action, "journalentry"); err != nil {
			return err
		}
	}
	if kind == types.SisterPaysBill {
		return s.requireAt(both.receiver, action, "payment")
	}
	return nil
}

// RecordSisterPayment books money the company at work paid for another company
// of the workspace, or paid back to it, in both sets of books in one
// transaction. The payer books what it paid as due from the other company; the
// other books its bill, expense or money received against what is due to the
// payer. Paying back clears both. A retry with the same idempotency key answers
// with the first payment.
func (s *DefaultService) RecordSisterPayment(ctx context.Context, req types.RecordSisterPaymentRequest) (*types.SisterPayment, error) {
	ctx = s.ContextWithOp(ctx, "RecordSisterPayment")
	in, err := parseSisterPayment(req)
	if err != nil {
		return nil, err
	}
	own, err := s.ownDesk(ctx)
	if err != nil {
		return nil, err
	}
	there, err := s.sisterDesk(ctx, own, req.CompanyID)
	if err != nil {
		return nil, err
	}
	both := sides{payer: own, receiver: there}
	if err := s.requireBothBooks(both, plugincaps.ActionCreate, in.kind); err != nil {
		return nil, err
	}
	var p *types.IntercompanyPayment
	var repeated bool
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		p, repeated, err = s.recordIntercompanyPayment(txCtx, sides{payer: own.in(txCtx), receiver: there.in(txCtx)}, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !repeated {
		s.afterSisterPayment(ctx, both, p, "record_sister_payment")
	}
	out, err := s.sisterPaymentViews(ctx, own, []types.IntercompanyPayment{*p})
	if err != nil {
		return nil, err
	}
	out[0].AlreadyRecorded = repeated
	return &out[0], nil
}

func (s *DefaultService) afterSisterPayment(ctx context.Context, both sides, p *types.IntercompanyPayment, action string) {
	for _, d := range []companyDesk{both.payer, both.receiver} {
		for _, entity := range []string{"JournalEntry", "Payment", "Invoice"} {
			s.InvalidateList(context.WithoutCancel(d.ctx), entity)
		}
	}
	logging.LogAuditTrail(ctx, "finance.intercompany_payment.recorded", "IntercompanyPayment", p.ID, action, slog.String("journal_id", p.JournalID))
}

func intercompanyPaymentID(tenantID, companyID, key string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(tenantID+"|"+companyID+"|intercompany-payment|"+key)).String()
}

func (s *DefaultService) recordIntercompanyPayment(ctx context.Context, both sides, in sisterPaymentInput) (*types.IntercompanyPayment, bool, error) {
	payer, receiver := both.payer, both.receiver
	if err := s.financeRepo.LockIntercompany(ctx, payer.tenantID); err != nil {
		return nil, false, err
	}
	id := intercompanyPaymentID(payer.tenantID, payer.id, in.key)
	existing, err := s.financeRepo.LockIntercompanyPayment(ctx, payer.tenantID, id)
	if err != nil {
		return nil, false, fmt.Errorf("load payment: %w", err)
	}
	if existing != nil {
		same, err := s.sameSisterPayment(both, existing, in)
		if err != nil {
			return nil, false, err
		}
		if !same {
			return nil, false, apperr.Conflict("idempotency_key already belongs to a different payment")
		}
		return existing, true, nil
	}

	var bill map[string]any
	if in.kind == types.SisterPaysBill {
		if bill, err = s.sisterBill(both, in); err != nil {
			return nil, false, err
		}
		in.currency = documentCurrency(bill, receiver.currency)
	}
	if in.currency == "" {
		in.currency = payer.currency
	}
	decimals := money.Decimals(in.currency)
	if _, whole := ledgerMinor(in.amount, decimals); !whole {
		return nil, false, apperr.Validation(fmt.Sprintf("amount must be a whole number of %s minor units (%d decimals)", in.currency, decimals))
	}
	in.amount = money.Round(in.amount, decimals)
	today := localAccountingDay(time.Now(), s.companyLocation(payer.ctx, payer.id))
	if in.date.IsZero() {
		in.date = today
	}
	if in.date.After(today) {
		return nil, false, apperr.Validation("The payment date is in the future. Use today or an earlier date.")
	}
	account, err := s.transferAccount(payer.ctx, payer.tenantID, payer.id, in.account)
	if err != nil {
		return nil, false, err
	}
	if err := s.refuseSisterPaymentForApproval(both, in); err != nil {
		return nil, false, err
	}

	p := &types.IntercompanyPayment{
		ID: id, TenantID: payer.tenantID, CompanyID: payer.id, PartnerCompanyID: receiver.id, Kind: in.kind, Status: types.SisterPaymentPosted,
		Date: in.date, Amount: in.amount, Currency: in.currency, AccountID: crud.Stringify(account["id"]), BillID: in.bill,
		Reference: in.reference, Notes: in.notes, CreatedByID: payer.user, CreatedAt: time.Now(),
	}
	if p.Number, err = allocatePaymentNumber(payer.ctx, s.deps.DB, p.TenantID, payer.id, docnumber.IntercompanyPaymentSeries, docnumber.IntercompanyPaymentPrefix); err != nil {
		return nil, false, fmt.Errorf("payment number: %w", err)
	}
	if p.PartnerNumber, err = allocatePaymentNumber(receiver.ctx, s.deps.DB, p.TenantID, receiver.id, docnumber.IntercompanyPaymentSeries, docnumber.IntercompanyPaymentPrefix); err != nil {
		return nil, false, fmt.Errorf("payment number: %w", err)
	}
	if in.kind == types.SisterPaysBack {
		err = s.postRepayment(both, p, account, in)
	} else {
		err = s.postPaidForSister(both, p, account, in)
	}
	if err != nil {
		return nil, false, err
	}
	if err := s.financeRepo.InsertIntercompanyPayment(ctx, p); err != nil {
		return nil, false, fmt.Errorf("record payment between companies: %w", err)
	}
	// Each company's log and workflows say what happened in its own books, and
	// not which company the other one is.
	for _, side := range []struct {
		desk            companyDesk
		number, journal string
		paid            bool
	}{{payer, p.Number, p.JournalID, true}, {receiver, p.PartnerNumber, p.PartnerJournalID, false}} {
		if err := s.recordAudit(side.desk.ctx, p.TenantID, side.desk.id, "IntercompanyPayment", p.ID, "record_sister_payment", map[string]any{
			"number": side.number, "kind": p.Kind, "paid": side.paid, "journal_id": side.journal, "amount": p.Amount, "currency": p.Currency,
		}); err != nil {
			return nil, false, err
		}
		if err := crud.PublishCreated(side.desk.ctx, sisterPaymentEntity, p.ID, sisterPaymentEvent(p, side.desk.id)); err != nil {
			return nil, false, err
		}
	}
	return p, false, nil
}

const sisterPaymentEntity = "IntercompanyPayment"

// sisterPaymentEvent is a payment between companies as the workflows of one of
// the two hear of it: its own number, account and journals, and the bill and
// payment of the one that owed. paid says whether it is the one that paid.
func sisterPaymentEvent(p *types.IntercompanyPayment, companyID string) map[string]any {
	event := map[string]any{
		"id": p.ID, "tenant_id": p.TenantID, "company_id": companyID, "status": p.Status, "kind": p.Kind, "paid": companyID == p.CompanyID,
		"payment_date": p.Date.Format(time.DateOnly), "amount": p.Amount, "currency": p.Currency, "reference": p.Reference, "notes": p.Notes,
		"payment_number": p.Number, "account_id": p.AccountID, "base_amount": p.BaseAmount, "journal_id": p.JournalID,
		"void_journal_id": conv.NullIfEmpty(p.VoidJournalID), "void_reason": p.VoidReason, "voided_at": p.VoidedAt,
		"bill_id": nil, "payment_id": nil,
	}
	if companyID != p.CompanyID {
		event["payment_number"], event["account_id"], event["base_amount"] = p.PartnerNumber, conv.NullIfEmpty(p.PartnerAccountID), p.PartnerBaseAmount
		event["journal_id"], event["void_journal_id"] = p.PartnerJournalID, conv.NullIfEmpty(p.PartnerVoidJournalID)
		event["bill_id"], event["payment_id"] = conv.NullIfEmpty(p.BillID), conv.NullIfEmpty(p.PartnerPaymentID)
	}
	return event
}

// sameSisterPayment compares a request sent again with the payment its key
// recorded: the date and the reference only where it gives them.
func (s *DefaultService) sameSisterPayment(both sides, p *types.IntercompanyPayment, in sisterPaymentInput) (bool, error) {
	minor := func(v float64) int64 { return money.ToMinor(v, money.Decimals(p.Currency)) }
	if p.PartnerCompanyID != both.receiver.id || p.Kind != in.kind || p.BillID != in.bill || minor(p.Amount) != minor(in.amount) ||
		(in.currency != "" && in.currency != p.Currency) || (in.reference != "" && in.reference != p.Reference) ||
		(!in.date.IsZero() && in.date.Format(time.DateOnly) != p.Date.Format(time.DateOnly)) {
		return false, nil
	}
	same, err := namesAccount(both.payer.ctx, s.Repo(), in.account, p.AccountID)
	if err != nil || !same || p.Kind == types.SisterPaysBill {
		return same, err
	}
	return namesAccount(both.receiver.ctx, s.Repo(), in.partnerAccount, p.PartnerAccountID)
}

// sisterBill locks the bill of the other company a payment settles.
func (s *DefaultService) sisterBill(both sides, in sisterPaymentInput) (map[string]any, error) {
	there := both.receiver
	bill, err := s.lockInvoiceRow(there.ctx, there.tenantID, there.id, in.bill)
	if err != nil {
		return nil, err
	}
	if bill == nil || invoicekind.Classify(crud.Stringify(bill["invoice_type"])) != invoicekind.Purchase {
		return nil, apperr.NotFound("Invoice", in.bill)
	}
	number := firstNonBlank(crud.Stringify(bill["invoice_number"]), "The bill")
	if !invoiceStatusAcceptsPayment(crud.Stringify(bill["status"])) {
		return nil, apperr.Validation(fmt.Sprintf("%s is %s and cannot be paid.", number, invoiceStatusOf(bill)))
	}
	back, err := s.sisterLinkTo(there, both.payer.id)
	if err != nil {
		return nil, err
	}
	if back.SupplierID != "" && back.SupplierID == crud.Stringify(bill["supplier_id"]) {
		return nil, apperr.Validation(number + " is a bill from the company you work in. Record what it pays you as a customer payment instead.")
	}
	if exceedsAlloc(in.amount, conv.ToFloat64(bill["balance_due"]), bill) {
		return nil, apperr.Validation(fmt.Sprintf("Only %s %.*f is left to pay on %s.", documentCurrency(bill, there.currency),
			allocDecimals(bill), conv.ToFloat64(bill["balance_due"]), number))
	}
	return bill, nil
}

// refuseSisterPaymentForApproval refuses to pay a supplier or a cost for the
// other company when either one's supplier payment approvals cover the amount:
// what is booked in both companies at once cannot wait in the inbox of one. The
// money can be sent to the other company, which then pays through its own.
func (s *DefaultService) refuseSisterPaymentForApproval(both sides, in sisterPaymentInput) error {
	if in.kind != types.SisterPaysBill && in.kind != types.SisterPaysExpense {
		return nil
	}
	for _, d := range []companyDesk{both.payer, both.receiver} {
		chain, _, err := approvalchain.MatchAmount(d.ctx, s.Repo(), approvalchain.RecordSupplierPayment, func() (float64, error) {
			return s.approvalAmount(d.ctx, d.tenantID, d.id, in.currency, in.amount, 0, "The payment")
		})
		if err != nil {
			return err
		}
		if chain != nil {
			return apperr.Validation(fmt.Sprintf(
				"Payments of this amount wait for approval in %s, and a payment booked in two companies cannot wait. Send the money to %s and pay it there.",
				d.name, both.receiver.name))
		}
	}
	return nil
}

func sisterNote(text string, p *types.IntercompanyPayment) string {
	if p.Reference != "" {
		text += " (" + p.Reference + ")"
	}
	return text
}

func (s *DefaultService) dueAccounts(both sides, payerSymbol, receiverSymbol string) (payer, receiver string, err error) {
	if payer, err = s.postingAccount(both.payer.ctx, both.payer.tenantID, both.payer.id, payerSymbol); err != nil {
		return "", "", err
	}
	receiver, err = s.postingAccount(both.receiver.ctx, both.receiver.tenantID, both.receiver.id, receiverSymbol)
	return payer, receiver, err
}

// postPaidForSister books a payment for the other company: due from it in the
// payer's books, due to the payer in its own.
func (s *DefaultService) postPaidForSister(both sides, p *types.IntercompanyPayment, account map[string]any, in sisterPaymentInput) error {
	payer, receiver := both.payer, both.receiver
	var err error
	if p.DueAccountID, p.PartnerDueAccountID, err = s.dueAccounts(both, dueFromSymbol, dueToSymbol); err != nil {
		return err
	}
	fx, err := s.documentFXFor(payer.ctx, p.TenantID, payer.id, p.Currency, p.Date, "Payment "+p.Number)
	if err != nil {
		return err
	}
	if p.BaseAmount = fx.toBase(p.Amount); p.BaseAmount <= 0 {
		return apperr.Validation("The amount is too small to post in the company currency.")
	}
	if p.JournalID, err = s.postSisterJournal(payer, p, p.Number, "Paid for a sister company", fx, []types.TransactionLedger{
		{AccountID: p.DueAccountID, AccountType: dueFromSymbol, Debit: p.BaseAmount, Notes: sisterNote("Paid for a sister company", p)},
		{AccountID: p.AccountID, AccountType: accountSubtype(account), Credit: p.BaseAmount, Notes: sisterNote("Paid for a sister company", p)},
	}); err != nil {
		return err
	}
	if p.Kind == types.SisterPaysBill {
		return s.settleSisterBill(receiver, p)
	}
	var debit map[string]any
	text := "Paid by a sister company"
	if p.Kind == types.SisterSendsMoney {
		text = "Money from a sister company"
		debit, err = s.transferAccount(receiver.ctx, p.TenantID, receiver.id, in.partnerAccount)
	} else {
		debit, err = s.activeChartAccount(receiver.ctx, p.TenantID, receiver.id, in.partnerAccount, "expense account")
		if err == nil && !strings.EqualFold(crud.Stringify(debit["account_type"]), "expense") {
			err = apperr.Validation("Choose an expense account of the other company.")
		}
	}
	if err != nil {
		return err
	}
	p.PartnerAccountID = crud.Stringify(debit["id"])
	if fx, err = s.documentFXFor(receiver.ctx, p.TenantID, receiver.id, p.Currency, p.Date, "Payment "+p.PartnerNumber); err != nil {
		return err
	}
	if p.PartnerBaseAmount = fx.toBase(p.Amount); p.PartnerBaseAmount <= 0 {
		return apperr.Validation("The amount is too small to post in the currency of the other company.")
	}
	p.PartnerJournalID, err = s.postSisterJournal(receiver, p, p.PartnerNumber, text, fx, []types.TransactionLedger{
		{AccountID: p.PartnerAccountID, AccountType: accountSubtype(debit), Debit: p.PartnerBaseAmount, Notes: sisterNote(text, p)},
		{AccountID: p.PartnerDueAccountID, AccountType: dueToSymbol, Credit: p.PartnerBaseAmount, Notes: sisterNote(text, p)},
	})
	return err
}

// settleSisterBill pays the bill with a supplier payment of the company it
// belongs to, out of what is now due to the payer instead of a bank account.
func (s *DefaultService) settleSisterBill(there companyDesk, p *types.IntercompanyPayment) error {
	ctx := context.WithValue(there.ctx, sisterPaymentKey{}, p.PartnerDueAccountID)
	data := map[string]any{
		"tenant_id": p.TenantID, "company_id": there.id, "payment_type": "disbursement", "reference_type": "invoice", "reference_id": p.BillID,
		"amount": p.Amount, "currency": p.Currency, "payment_method": "bank_transfer", "payment_account_id": p.PartnerDueAccountID,
		"status": "completed", "paid_at": p.Date,
	}
	if there.user != "" {
		data["created_by_id"] = there.user
	}
	created, err := s.payments.Create(ctx, data)
	if err != nil {
		return err
	}
	p.PartnerPaymentID = crud.Stringify(created["id"])
	journal, err := s.postedPaymentJournal(ctx, p.TenantID, there.id, p.PartnerPaymentID)
	if err != nil {
		return err
	}
	if journal == nil {
		return apperr.Conflict("The bill's payment was not posted.")
	}
	p.PartnerJournalID = journal.ID
	lines, err := s.journalLines(ctx, p.TenantID, there.id, journal.ID)
	if err != nil {
		return err
	}
	for _, l := range lines {
		if crud.Stringify(l["account_id"]) == p.PartnerDueAccountID {
			p.PartnerBaseAmount += conv.ToFloat64(l["credit"]) - conv.ToFloat64(l["debit"])
		}
	}
	p.PartnerBaseAmount = money.Round(p.PartnerBaseAmount, money.MaxDecimals)
	return nil
}

// postRepayment pays back what the other company paid for this one. Both due
// accounts are relieved at what they carry the amount at; a rate that moved
// since is each company's exchange gain or loss.
func (s *DefaultService) postRepayment(both sides, p *types.IntercompanyPayment, account map[string]any, in sisterPaymentInput) error {
	payer, receiver := both.payer, both.receiver
	owed, err := s.financeRepo.IntercompanyOwed(payer.ctx, p.TenantID, receiver.id, payer.id)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(owed, func(o repository.IntercompanyOwed) bool { return o.Currency == p.Currency })
	decimals := money.Decimals(p.Currency)
	if at < 0 || owed[at].Amount <= 0 {
		return apperr.Validation(fmt.Sprintf("Nothing is owed to %s in %s.", receiver.name, p.Currency))
	}
	balance := owed[at]
	if money.ToMinor(p.Amount, decimals) > money.ToMinor(balance.Amount, decimals) {
		return apperr.Validation(fmt.Sprintf("Only %s %.*f is owed to %s.", p.Currency, decimals, balance.Amount, receiver.name))
	}
	if p.DueAccountID, p.PartnerDueAccountID, err = s.dueAccounts(both, dueToSymbol, dueFromSymbol); err != nil {
		return err
	}
	arrives, err := s.transferAccount(receiver.ctx, p.TenantID, receiver.id, in.partnerAccount)
	if err != nil {
		return err
	}
	p.PartnerAccountID = crud.Stringify(arrives["id"])
	share := func(carried float64, fx documentFX) float64 {
		if money.ToMinor(p.Amount, decimals) == money.ToMinor(balance.Amount, decimals) {
			return fx.roundBase(carried)
		}
		return fx.roundBase(carried * p.Amount / balance.Amount)
	}
	fx, err := s.documentFXFor(payer.ctx, p.TenantID, payer.id, p.Currency, p.Date, "Payment "+p.Number)
	if err != nil {
		return err
	}
	p.BaseAmount = share(balance.DebtorBase, fx)
	paid := fx.toBase(p.Amount)
	lines := []types.TransactionLedger{
		{AccountID: p.DueAccountID, AccountType: dueToSymbol, Debit: p.BaseAmount, Notes: sisterNote("Paid back to a sister company", p)},
		{AccountID: p.AccountID, AccountType: accountSubtype(account), Credit: paid, Notes: sisterNote("Paid back to a sister company", p)},
	}
	if lines, err = s.withExchangeLine(payer, lines, fx.roundBase(p.BaseAmount-paid)); err != nil {
		return err
	}
	if p.JournalID, err = s.postSisterJournal(payer, p, p.Number, "Paid back to a sister company", fx, lines); err != nil {
		return err
	}
	if fx, err = s.documentFXFor(receiver.ctx, p.TenantID, receiver.id, p.Currency, p.Date, "Payment "+p.PartnerNumber); err != nil {
		return err
	}
	p.PartnerBaseAmount = share(balance.CreditorAmount, fx)
	received := fx.toBase(p.Amount)
	lines = []types.TransactionLedger{
		{AccountID: p.PartnerAccountID, AccountType: accountSubtype(arrives), Debit: received, Notes: sisterNote("Paid back by a sister company", p)},
		{AccountID: p.PartnerDueAccountID, AccountType: dueFromSymbol, Credit: p.PartnerBaseAmount, Notes: sisterNote("Paid back by a sister company", p)},
	}
	if lines, err = s.withExchangeLine(receiver, lines, fx.roundBase(received-p.PartnerBaseAmount)); err != nil {
		return err
	}
	p.PartnerJournalID, err = s.postSisterJournal(receiver, p, p.PartnerNumber, "Paid back by a sister company", fx, lines)
	return err
}

// withExchangeLine balances lines whose debits exceed their credits by excess.
func (s *DefaultService) withExchangeLine(d companyDesk, lines []types.TransactionLedger, excess float64) ([]types.TransactionLedger, error) {
	if excess == 0 {
		return lines, nil
	}
	account, err := s.postingAccount(d.ctx, d.tenantID, d.id, "exchange_gain_loss")
	if err != nil {
		return nil, err
	}
	line := types.TransactionLedger{AccountID: account, AccountType: "exchange_gain_loss", Notes: "Exchange difference on a payment between companies"}
	if excess > 0 {
		line.Credit = excess
	} else {
		line.Debit = -excess
	}
	return append(lines, line), nil
}

func (s *DefaultService) postSisterJournal(d companyDesk, p *types.IntercompanyPayment, number, text string, fx documentFX, lines []types.TransactionLedger) (string, error) {
	lines = slices.DeleteFunc(lines, func(l types.TransactionLedger) bool { return l.Debit == 0 && l.Credit == 0 })
	var total float64
	for _, l := range lines {
		total += l.Debit
	}
	now := time.Now()
	journal := &types.Journal{
		BaseModel:   types.BaseModel{ID: uuid.NewString(), TenantID: p.TenantID, CompanyID: d.id, CreatedAt: now, UpdatedAt: now},
		JournalType: intercompanyReference, Status: "posted",
		ReferenceType: intercompanyReference, ReferenceID: p.ID, ReferenceNumber: number, DedupeKey: documentJournalKey(intercompanyReference, p.ID),
		TotalDebit: fx.roundBase(total), TotalCredit: fx.roundBase(total), IsAutoGenerated: true,
		Description: text + " " + number, Notes: strings.Join(nonEmpty(p.Notes, fx.note()), "\n"), PostedBy: d.user, JournalDate: &p.Date,
	}
	stampLedgerLines(lines, journal)
	if err := s.persistJournal(d.ctx, journal, lines); err != nil {
		return "", err
	}
	return journal.ID, nil
}
