package plugincaps

import (
	"context"
	"time"
)

// POSSessionOpsPort supports POS session settlement from the command bus.
type POSSessionOpsPort interface {
	AdjustRegisterCash(ctx context.Context, req AdjustRegisterCashOpsRequest) (any, error)
}

// AdjustRegisterCashOpsRequest records the drawer side of another module's
// cash document on a register session. Type is the movement type.
type AdjustRegisterCashOpsRequest struct {
	RegisterID      string  `json:"register_id"`
	Type            string  `json:"type"`
	Amount          float64 `json:"amount"`
	Reason          string  `json:"reason"`
	SessionID       string  `json:"session_id"`
	CashierID       string  `json:"cashier_id"`
	UserID          string  `json:"user_id"`
	CompanyID       string  `json:"company_id"`
	TenantID        string  `json:"tenant_id"`
	ReferenceType   string  `json:"reference_type"`
	ReferenceID     string  `json:"reference_id"`
	ReferenceNumber string  `json:"reference_number"`
	Notes           string  `json:"notes"`
	IdempotencyKey  string  `json:"idempotency_key"`
	CorrelationID   string  `json:"correlation_id"`
	// QueuedAt is when an offline terminal queued the document (a late
	// return's cash refund): a force-closed session takes its refund when it
	// was queued while the session was open. Set by the module only.
	QueuedAt *time.Time `json:"-"`
}

// EndSessionOpsRequest closes an active cashier session. ClosingBalance is the
// counted drawer cash (nil = not counted; rejected when there is cash to
// account for).
type EndSessionOpsRequest struct {
	SessionID             string         `json:"session_id"`
	ClosingBalance        *float64       `json:"closing_balance,omitempty"`
	DenominationBreakdown map[string]any `json:"denomination_breakdown,omitempty"`
	CloseReason           string         `json:"close_reason,omitempty"`
	Notes                 string         `json:"notes,omitempty"`
	RecountConfirmed      bool           `json:"recount_confirmed,omitempty"`
	ApprovalToken         string         `json:"approval_token,omitempty"`
}
