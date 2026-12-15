package types

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type BaseModel = store.BaseModel

// POSRepository is the POS SQL the generic CRUD port cannot express: atomic
// session and register totals, row locks, ledger sums, the product-click log
// and remote approvals. The Postgres repository implements it.
type POSRepository interface {
	// IncrementSessionTotals atomically adds a sale to an OPEN session and its
	// register; a non-open session yields a Conflict.
	IncrementSessionTotals(ctx context.Context, tenantID, companyID, sessionID string, total float64, transactionDelta int, cashDelta, cardDelta, mobileDelta float64) error
	// AdjustSessionTotalsForVoid atomically reverses a voided sale on its OPEN
	// session; a closed session yields a Conflict, a missing one is NotFound.
	AdjustSessionTotalsForVoid(ctx context.Context, tenantID, companyID, sessionID string, saleTotal, cashDelta, cardDelta, mobileDelta float64) error
	// IncrementSessionRefunds atomically adds a return's refund to an OPEN
	// session's total_refunds; a non-open session yields a Conflict.
	IncrementSessionRefunds(ctx context.Context, tenantID, companyID, sessionID string, amount float64) error
	// IncrementRegisterBalance atomically adds delta to the register's current_balance.
	IncrementRegisterBalance(ctx context.Context, tenantID, companyID, registerID string, delta float64) error
	// SumSessionCashSales sums the session's completed cash sale payments.
	SumSessionCashSales(ctx context.Context, tenantID, companyID, sessionID string) (float64, error)
	// SumSessionCashMovements returns the session's cash in and cash out.
	SumSessionCashMovements(ctx context.Context, tenantID, companyID, sessionID string) (cashIn, cashOut float64, err error)
	// SumSessionsCashSales sums completed cash sale payments for many sessions
	// in one query, keyed by session id.
	SumSessionsCashSales(ctx context.Context, tenantID, companyID string, sessionIDs []string) (map[string]float64, error)
	// SumSessionsCashMovements returns cash in and cash out for many sessions
	// in one query, keyed by session id.
	SumSessionsCashMovements(ctx context.Context, tenantID, companyID string, sessionIDs []string) (cashIn, cashOut map[string]float64, err error)
	// SumSessionTenders sums completed sale payments for a session by tender
	// key (cash, card, mobile, gift_card, …), excluding late sales on a closed
	// session.
	SumSessionTenders(ctx context.Context, tenantID, companyID, sessionID string) (map[string]float64, error)
	// SumSessionSalesLedger returns the session's ledger sale total, tax, and
	// count (completed/partially_refunded/refunded, not late).
	SumSessionSalesLedger(ctx context.Context, tenantID, companyID, sessionID string) (total, tax float64, count int64, err error)
	// LockSessionStatus row-locks the session (FOR UPDATE, in the caller's
	// transaction) and returns its status.
	LockSessionStatus(ctx context.Context, tenantID, companyID, sessionID string) (string, error)
	// ResolveRegisterHome returns the tenant and company a register belongs to,
	// looked up in the caller's tenant whatever company the session is in.
	ResolveRegisterHome(ctx context.Context, registerID string) (tenantID, companyID string, err error)
	// TouchOpenSession records a heartbeat on an open session and returns its status.
	TouchOpenSession(ctx context.Context, tenantID, companyID, sessionID string) (string, error)
	// SubmitBlindCount records the first drawer count submitted to close an
	// open session blind and returns the count on record: the earlier one
	// when a count was already submitted (ok=false when the session is not open).
	SubmitBlindCount(ctx context.Context, tenantID, companyID, sessionID string, counted float64) (recorded float64, ok bool, err error)

	RecordPosProductClick(ctx context.Context, tenantID, companyID, userID, productID string) error
	ListFrequentProducts(ctx context.Context, tenantID, companyID string, limit, offset int32) ([]map[string]any, int64, error)

	CreateRemoteApproval(ctx context.Context, tenantID, companyID string, req RemoteApproval) error
	LockRemoteApproval(ctx context.Context, tenantID, companyID, id string) (RemoteApproval, error)
	UpdateRemoteApproval(ctx context.Context, tenantID, companyID string, req RemoteApproval, entry map[string]any) error
}

// RemoteApproval is a POS remote (mobile / admin console) approval request,
// stored in approval_workflows with entity_type POSApproval. Payload is the
// row's raw_payload: display metadata, the binding the approval is for and,
// once approved, the token parked for the requester.
type RemoteApproval struct {
	ID              string
	Status          string
	RequesterUserID string
	Payload         map[string]any
}
