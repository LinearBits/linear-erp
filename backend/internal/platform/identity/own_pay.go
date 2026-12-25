package identity

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ErrOwnPay refuses somebody a change of their own pay.
var ErrOwnPay = apperr.Forbidden("this is your own pay; someone else must change it")

// IsCallersEmployee reports whether an employees row is the signed-in person's.
func IsCallersEmployee(ctx context.Context, employee map[string]any) bool {
	scope := tenant.FromContext(ctx)
	id, user := strings.TrimSpace(conv.AsString(employee["id"])), strings.TrimSpace(conv.AsString(employee["user_id"]))
	return (id != "" && id == strings.TrimSpace(scope.EmployeeID)) || (user != "" && user == strings.TrimSpace(scope.UserID))
}

// GuardOwnPay refuses a change of what employee, an employees row, is paid
// when it is the caller's own. The only owner of the business may: there is
// nobody above them to ask.
func GuardOwnPay(ctx context.Context, q db.DBTX, employee map[string]any) error {
	if !IsCallersEmployee(ctx, employee) {
		return nil
	}
	only, err := onlyOwner(ctx, q)
	if err != nil {
		return err
	}
	if !only {
		return ErrOwnPay
	}
	return nil
}

// onlyOwner reports whether the caller holds an owner's role in their company
// or workspace and nobody else who can sign in does.
func onlyOwner(ctx context.Context, q db.DBTX) (bool, error) {
	scope := tenant.FromContext(ctx)
	if q == nil || scope.TenantID == "" || scope.UserID == "" {
		return false, nil
	}
	var only bool
	err := q.QueryRow(ctx, `
		SELECT COALESCE(bool_and(ur.member_id = $3), false)
		  FROM user_roles ur
		  JOIN workspace_members u ON u.id = ur.member_id
		 WHERE ur.tenant_id = $1::uuid AND ur.deleted_at IS NULL AND u.deleted_at IS NULL
		   AND (COALESCE(ur.company_id, '') = '' OR ur.company_id = $2)
		   AND lower(COALESCE(NULLIF(btrim(ur.base_role_type), ''), btrim(ur.role_type), '')) IN ('owner', 'tenant_admin', 'admin')
		   AND COALESCE(ur.is_active, true) AND lower(COALESCE(NULLIF(btrim(ur.status), ''), 'active')) = 'active'
		   AND (ur.expires_at IS NULL OR ur.expires_at > now())
		   AND `+UsableAccountSQL("u"), scope.TenantID, scope.CompanyID, scope.UserID).Scan(&only)
	if err != nil {
		return false, fmt.Errorf("look up the company's owners: %w", err)
	}
	return only, nil
}
