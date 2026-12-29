package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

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
