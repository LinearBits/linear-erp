package plugincaps

import "context"

// CapVisitDeposits is how an app that books visits (a table) holds a guest's
// deposit: sales takes, returns and books the money, the app decides which.
const CapVisitDeposits = "sales.visit_deposits"

// VisitDeposit is one move of a guest's deposit. The caller holds the lock on
// the visit and passes a MoveID of its own for each move, which keys what the
// move posts.
type VisitDeposit struct {
	MoveID       string
	CustomerID   string
	Amount       float64
	SourceType   string // "reservation"
	SourceID     string
	SourceNumber string // how papers name the visit
	// PaymentMethod, RegisterID and SessionID are for money that moves: cash
	// goes through an open till, as any other cash does.
	PaymentMethod string
	RegisterID    string
	SessionID     string
	Notes         string
}

// VisitDepositsPort is provided by sales. Every method joins the caller's
// transaction.
type VisitDepositsPort interface {
	// TakeVisitDeposit records money in, owed to the guest until the visit.
	TakeVisitDeposit(ctx context.Context, d VisitDeposit) (paymentID string, err error)
	// ReturnVisitDeposit pays it back.
	ReturnVisitDeposit(ctx context.Context, d VisitDeposit) (paymentID string, err error)
	// KeepVisitDeposit books a deposit the guest lost as income.
	KeepVisitDeposit(ctx context.Context, d VisitDeposit) error
	// UndoKeepVisitDeposit reverses the KeepVisitDeposit with d's MoveID.
	UndoKeepVisitDeposit(ctx context.Context, d VisitDeposit) error
	// CreditVisitDeposit makes it the guest's store credit, which pays their
	// bill at the till. What is owed to them stays the same.
	CreditVisitDeposit(ctx context.Context, d VisitDeposit) error
	// PaidWith is the payment method of a deposit payment.
	PaidWith(ctx context.Context, paymentID string) (string, error)
}
