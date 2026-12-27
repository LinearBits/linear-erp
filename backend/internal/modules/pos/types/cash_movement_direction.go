package types

// Cash movement types. The terminal records floats from and drops to the
// safe; other modules record the drawer side of their own documents (a
// customer settlement or gift card paid in cash, a cash refund, a petty-cash
// expense, a tip paid out); the close records the counted variance.
const (
	CashMovementCashIn           = "cash_in"
	CashMovementDrop             = "drop"
	CashMovementPayIn            = "pay_in"
	CashMovementRefund           = "refund"
	CashMovementExpense          = "expense"
	CashMovementTipPayout        = "tip_payout"
	CashMovementCommissionPayout = "commission_payout"
	CashMovementOverage          = "overage"
	CashMovementShortage         = "shortage"
)

// cashMovementDirections is each type's drawer direction. Amounts are stored
// positive; the type alone says which way the cash went.
var cashMovementDirections = map[string]int{
	CashMovementCashIn: 1, CashMovementPayIn: 1, CashMovementOverage: 1,
	CashMovementDrop: -1, CashMovementRefund: -1, CashMovementExpense: -1,
	CashMovementTipPayout: -1, CashMovementCommissionPayout: -1, CashMovementShortage: -1,
}

// SessionVarianceReferenceType marks the movement written at close to record
// the counted-vs-expected difference. It must not feed expected cash, or the
// variance would cancel itself out on every recompute.
const SessionVarianceReferenceType = "session_variance"

// CashMovementDirection returns +1 for drawer inflows, -1 for outflows and 0
// for an unknown type.
func CashMovementDirection(movementType string) int {
	return cashMovementDirections[movementType]
}

// CashMovementSignedAmount returns the signed drawer effect of one movement.
func CashMovementSignedAmount(movementType string, amount float64) float64 {
	return float64(CashMovementDirection(movementType)) * absFloat(amount)
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
