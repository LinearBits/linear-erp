package credentials

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PINFingerprintPurpose names the key, derived from APP_ENCRYPTION_KEY, that
// till PIN fingerprints are made with.
const PINFingerprintPurpose = platformidentity.PINFingerprintPurpose

// pinFingerprintIndex keeps a PIN to one employee per company among those who
// have not left (migration erp_employee_pos_pin_uniqueness).
const pinFingerprintIndex = "employees_pos_pin_fingerprint_uidx"

// errPINInUse refuses a PIN another employee of the company already uses: a
// till PIN identifies who approves a refund or a void.
var errPINInUse = apperr.Conflict("someone else in this company already uses this PIN; choose another").
	WithDetails(map[string]any{"field": "new_pin", "reason": "pin_in_use"})

// refusePINUnderOlderKey refuses a PIN a working colleague holds under a key
// that is being replaced. The index compares fingerprints made with one key
// only, so it cannot see that PIN until their fingerprint is made again.
func (s *Service) refusePINUnderOlderKey(ctx context.Context, employeeID string, olderFingerprints []string) error {
	scope := tenant.FromContext(ctx)
	for _, fp := range olderFingerprints {
		holders, _, err := s.crud.List(ctx, "Employee", map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "pos_pin_fingerprint": fp,
		}, 10, 0)
		if err != nil {
			return logging.LogInfraErrorAndReturn(
				ctx, "auth.employee_pin.older_key_check_failed", "auth.service", "list_employees", err,
			)
		}
		for _, holder := range holders {
			status := conv.AsString(holder["employment_status"])
			if conv.AsString(holder["id"]) != employeeID && status != "terminated" && status != "resigned" {
				return errPINInUse
			}
		}
	}
	return nil
}
