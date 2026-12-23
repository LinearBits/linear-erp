package service

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) withTx(ctx context.Context, fn db.TxFunc) error {
	return s.deps.TxMgr.WithTx(ctx, fn)
}

func leaveRequestLockKey(employeeID string) string { return "leave_request:" + employeeID }

// lockAttendance serializes the attendance writes of an employee. Transactions
// run at repeatable read, where the lock alone does not reveal a shift that
// another transaction recorded after this one's snapshot. With the employee row
// written, the later of two concurrent writes fails to serialize instead; its
// transaction is retried and then sees the first shift.
func lockAttendance(ctx context.Context, employeeID string) error {
	return lockEmployeeWrites(ctx, "attendance:"+employeeID, employeeID)
}

// lockEmployeeWrites serializes the writes of key about an employee, in the
// way lockAttendance describes.
func lockEmployeeWrites(ctx context.Context, key, employeeID string) error {
	if err := lockKey(ctx, key); err != nil {
		return err
	}
	if _, err := db.TxFromContext(ctx).Exec(ctx, `UPDATE employees SET updated_at = updated_at WHERE id = $1 AND tenant_id::text = $2`,
		employeeID, tenant.FromContext(ctx).TenantID); err != nil {
		return fmt.Errorf("lock employee: %w", err)
	}
	return nil
}

// lockKey serializes a critical section on key: the transaction-scoped
// advisory lock is held until the caller's transaction ends.
func lockKey(ctx context.Context, key string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return apperr.Internal("hr lock "+key+" requires a database transaction", nil)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
		return fmt.Errorf("lock %s: %w", key, err)
	}
	return nil
}
