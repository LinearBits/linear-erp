package service

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

var _ plugincaps.POSPinLocksPort = (*service)(nil)

// PINLocks implements plugincaps.POSPinLocksPort.
func (s *service) PINLocks(ctx context.Context, tenantID string, userIDs []string) (map[string]time.Time, error) {
	return s.store.PINLocks(ctx, tenantID, userIDs)
}

// ClearPINLock implements plugincaps.POSPinLocksPort.
func (s *service) ClearPINLock(ctx context.Context, tenantID, userID string) error {
	return s.store.ClearPINLock(ctx, tenantID, userID)
}
