package plugincaps

import (
	"context"
	"time"
)

// ---------------------------------------------------------------------------
// pos.pin_locks
// ---------------------------------------------------------------------------

// CapPOSPinLocks is the till's lockouts after repeated wrong PINs.
const CapPOSPinLocks = "pos.pin_locks"

// POSPinLocksPort is provided by the POS session module, which counts PIN
// attempts at paired terminals.
type POSPinLocksPort interface {
	// PINLocks returns when the lockout of each locked account ends. An
	// account that is not locked out is left out.
	PINLocks(ctx context.Context, tenantID string, userIDs []string) (map[string]time.Time, error)
	// ClearPINLock ends the account's lockout and forgets its failed attempts:
	// somebody who may set the person's PIN has let them try again.
	ClearPINLock(ctx context.Context, tenantID, userID string) error
}
