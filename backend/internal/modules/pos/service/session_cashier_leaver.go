package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// errLeaverSession refuses work on the open session of a cashier who has left.
var errLeaverSession = apperr.Conflict("this till session's cashier no longer works here; a manager must close the session").
	WithDetails(map[string]any{"reason": "session_cashier_left"})

// refuseLeaverSession refuses new work (a sale, a return, a drawer movement)
// on an open session whose cashier has left: their employment ended, or they
// are no longer an employee of the company. Their sign-in already stops at
// termination; this stops anyone else, a manager included, from ringing on
// the session they left open. The session is not closed for them: a manager
// counts and closes, or force-closes, it as usual, and offline sales its
// terminal queued while it was open replay onto it once it is force-closed.
func (s *DefaultService) refuseLeaverSession(ctx context.Context, cashierID string) error {
	cashierID = strings.TrimSpace(cashierID)
	if cashierID == "" || s.hrLookup == nil {
		return nil
	}
	scope := tenant.FromContext(ctx)
	emp, err := s.hrLookup.GetEmployee(ctx, scope.TenantID, scope.CompanyID, cashierID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return errLeaverSession
		}
		return err
	}
	if emp == nil || !employeeActiveForPOSLogin(crud.Stringify(emp["employment_status"])) ||
		identity.EmploymentOver(ctx, s.deps.CRUD, emp, s.deps.Now(ctx)) {
		return errLeaverSession
	}
	return nil
}
