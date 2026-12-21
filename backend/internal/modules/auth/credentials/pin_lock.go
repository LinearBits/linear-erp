package credentials

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// posPINLimit counts wrong PINs against the PIN they were tried on: the
// stored hash is part of the key, so mistakes made with an old PIN do not
// hold back the person whose manager has just given them a new one.
func posPINLimit(employeeID string, stored map[string]any) credentialFailureLimit {
	key := "pos-pin:employee:" + employeeID
	if hash := strings.TrimSpace(conv.AsString(stored["pos_pin_hash"])); hash != "" {
		sum := sha256.Sum256([]byte(hash))
		key += ":" + hex.EncodeToString(sum[:8])
	}
	return posTargetLimit(key)
}

// unlockTill ends the lockout wrong PINs led to at paired terminals: with a
// new PIN set, the person has to be able to sign in with it. Best effort; the
// lockout ends on its own otherwise.
func (s *Service) unlockTill(ctx context.Context, userID string) {
	if userID == "" || s.registry == nil {
		return
	}
	locks, ok, err := pluginkit.ResolveOptional(ctx, s.registry, pluginkit.POSPinLocksCapability)
	if err == nil && ok {
		err = locks.ClearPINLock(ctx, tenant.FromContext(ctx).TenantID, userID)
	}
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "auth.employee_pin.unlock_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "auth.credentials.unlockTill"),
		)
	}
}
