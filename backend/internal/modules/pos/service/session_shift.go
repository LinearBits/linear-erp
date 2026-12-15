package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// registerShiftActive reports whether the register is in a live shift.
// An empty status is treated as active so a register row that has not stored
// one yet is not mistaken for a closed shift. Only open and on_break resume.
func registerShiftActive(reg map[string]any) bool {
	status := strings.ToLower(strings.TrimSpace(conv.AsString(reg["status"])))
	if status == "" {
		return true
	}
	return status == "open" || status == "on_break"
}

func sessionAlreadyClosed(err error) bool {
	return err != nil && apperr.IsConflict(err) && strings.Contains(err.Error(), "only open sessions can be closed")
}

// deferSessionCloseEffectsKey tells closeSession that the caller commits the
// surrounding transaction and will run afterSessionClosed itself.
type deferSessionCloseEffectsKey struct{}

func withDeferredSessionCloseEffects(ctx context.Context) context.Context {
	return context.WithValue(ctx, deferSessionCloseEffectsKey{}, true)
}

// markRegisterOpen puts a closed register back on an existing cashier session
// without changing the drawer balance.
func markRegisterOpen(ctx context.Context, s *DefaultService, registerID string, reg map[string]any) error {
	if registerShiftActive(reg) {
		return nil
	}
	now := time.Now().UTC()
	update := map[string]any{
		"status":     "open",
		"updated_at": now,
	}
	if reg["opened_at"] == nil {
		update["opened_at"] = now
	}
	_, err := s.Registers().Update(withRegisterDomainWrite(ctx), registerID, update)
	return err
}

func registerDrawerBalance(reg map[string]any) (float64, error) {
	raw := reg["current_balance"]
	if raw == nil {
		return 0, nil
	}
	balance, ok := conv.AsFloat64(raw)
	if !ok || !validate.NumericFitsScale(balance, 10, 4) {
		return 0, apperr.Conflict("register current balance is invalid; reconcile the register before opening a session")
	}
	return balance, nil
}
