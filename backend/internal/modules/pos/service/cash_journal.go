package service

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Accounts of the drawer's own cash journals. Finance's post port resolves
// each symbol through the company's posting profile, which a new company gets
// with the standard chart when it is provisioned.
const (
	cashAcctDrawer    = "cash"
	cashAcctSafe      = "cash_in_transit"
	cashAcctOverShort = "cash_over_short"
)

// postDrawerTransfer journals a terminal's float (safe to drawer) or drop
// (drawer to safe), idempotent on the movement.
func (s *DefaultService) postDrawerTransfer(ctx context.Context, companyID string, m *types.CashMovement) error {
	from, to := cashAcctSafe, cashAcctDrawer
	desc := "Float from the safe"
	if m.MovementType == types.CashMovementDrop {
		from, to, desc = cashAcctDrawer, cashAcctSafe, "Drop to the safe"
	}
	if r := strings.TrimSpace(m.Reason); r != "" {
		desc += ": " + r
	}
	return s.postCashJournal(ctx, companyID, cashJournal{
		key: "cash_movement:" + m.ID, source: "pos_cash_movement", referenceID: m.ID,
		debit: to, credit: from, amount: m.Amount, description: desc, at: m.CreatedAt, registerID: m.RegisterID,
	})
}

// postSessionFloat journals the cash a session opens with against the cash
// the drawer was left with at the last close (the register's balance),
// idempotent on the session: a float topped up from the safe, or the excess
// taken back to it. Without it the ledger's drawer lost the float every day
// the drawer was emptied into the safe at close.
func (s *DefaultService) postSessionFloat(ctx context.Context, companyID, sessionID, registerID string, opening, leftInDrawer float64, at time.Time) error {
	j := cashJournal{
		key: "session_float:" + sessionID, source: "pos_session_float", referenceID: sessionID,
		debit: cashAcctDrawer, credit: cashAcctSafe, amount: opening - leftInDrawer,
		description: "Opening float from the safe", at: at, registerID: registerID,
	}
	if j.amount < 0 {
		j.debit, j.credit, j.amount, j.description = cashAcctSafe, cashAcctDrawer, -j.amount, "Drawer cash above the opening float to the safe"
	}
	return s.postCashJournal(ctx, companyID, j)
}

// postSessionVariance journals a close's counted variance against cash
// over/short, idempotent on the session.
func (s *DefaultService) postSessionVariance(ctx context.Context, companyID, sessionID, registerID string, variance float64, at time.Time) error {
	//nolint:gosec // G101: accounting journal description, not credentials.
	debit, credit, desc := cashAcctDrawer, cashAcctOverShort, "Cash overage at session close"
	if variance < 0 {
		debit, credit, desc = cashAcctOverShort, cashAcctDrawer, "Cash shortage at session close"
	}
	return s.postCashJournal(ctx, companyID, cashJournal{
		key: "session_variance:" + sessionID, source: "pos_session_variance", referenceID: sessionID,
		debit: debit, credit: credit, amount: math.Abs(variance), description: desc, at: at, registerID: registerID,
	})
}

type cashJournal struct {
	key, source, referenceID string
	debit, credit            string
	amount                   float64
	description              string
	at                       time.Time
	registerID               string
}

// postCashJournal posts a two-line cash journal in the caller's transaction:
// the movement or close is refused when the ledger refuses it.
func (s *DefaultService) postCashJournal(ctx context.Context, companyID string, j cashJournal) error {
	amount := roundSnapshotMoney(j.amount)
	if j.amount < 0 || !validate.NumericFitsScale(amount, 10, 4) {
		return apperr.Validation("cash journal amount must be nonnegative and fit numeric(14,4)")
	}
	if amount == 0 {
		return nil
	}
	res, err := s.financePost.PostJournalEntry(ctx, plugincaps.JournalEntryRequest{
		CompanyID:   companyID,
		Date:        j.at.UTC(),
		Description: j.description,
		Lines: []plugincaps.JournalLine{
			{AccountID: j.debit, Debit: amount, Description: j.description},
			{AccountID: j.credit, Credit: amount, Description: j.description},
		},
		DedupeKey:     j.key,
		ReferenceType: j.source,
		ReferenceID:   j.referenceID,
		JournalType:   "cash",
		CostSource:    plugincaps.CostSource{RegisterID: j.registerID},
	})
	if err != nil {
		return err
	}
	if !res.Posted {
		msg := strings.Join(res.ValidationErrors, "; ")
		if msg == "" {
			msg = "journal was not posted"
		}
		return apperr.Validation("the ledger refused the drawer cash: " + msg)
	}
	return nil
}
