package users

import (
	"context"
	"maps"
	"reflect"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// accountRecord is an account as workflows and the company's own rules see it:
// whose it is and whether it may sign in. What opens it (a password, a badge,
// a token) is no part of it.
func accountRecord(user *types.User) map[string]any {
	record := map[string]any{
		"id":                 user.ID,
		"tenant_id":          user.TenantID,
		"default_company_id": user.DefaultCompanyID,
		"email":              user.Email,
		"full_name":          user.FullName,
		"status":             user.Status,
		"employee_id":        user.EmployeeID,
		"customer_id":        user.CustomerID,
		"employee_number":    user.EmployeeNumber,
		"mobile":             user.Mobile,
		"position":           user.Position,
		"department_name":    user.DepartmentName,
		"pos_only":           user.PosOnly,
	}
	if user.HireDate != nil {
		record["hire_date"] = user.HireDate.Format(time.DateOnly)
	}
	return record
}

// accountScope is ctx in the workspace and the company of the account. One
// without a company of its own is every company's.
func accountScope(ctx context.Context, user *types.User) context.Context {
	return tenant.WithRowScope(ctx, map[string]any{"tenant_id": user.TenantID, "company_id": user.DefaultCompanyID})
}

// announceAccountStatus tells workflows and the company's rules that an
// account was closed or opened again.
func (s *Service) announceAccountStatus(ctx context.Context, before, user *types.User) error {
	record := accountRecord(user)
	record["previous_status"] = before.Status
	ctx = rulehooks.WithBefore(ctx, accountRecord(before))
	if user.DefaultCompanyID != "" {
		ctx = accountScope(ctx, user)
	}
	return s.outbox.PublishEventTx(ctx, events.UserStatusChanged, user.TenantID, user.DefaultCompanyID, user.ID,
		events.MarkRecordChange(record, events.RecordUpdated, before.Status, user.Status))
}

// announceAccountChange tells them what a save changed on an account. A new
// password alone is nothing to tell.
func (s *Service) announceAccountChange(ctx context.Context, before, user *types.User) error {
	if strings.TrimSpace(user.TenantID) == "" {
		return nil
	}
	if !strings.EqualFold(strings.TrimSpace(before.Status), strings.TrimSpace(user.Status)) {
		return s.announceAccountStatus(ctx, before, user)
	}
	was, is := accountRecord(before), accountRecord(user)
	if reflect.DeepEqual(was, is) {
		return nil
	}
	return crud.PublishUpdated(accountScope(ctx, user), "User", user.ID, was, is)
}

// changeEmployee writes what a change of an account carries onto the employee
// record, and announces it.
func (s *Service) changeEmployee(ctx context.Context, employeeID string, changes map[string]any) (map[string]any, error) {
	var changed map[string]any
	err := s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		var err error
		if changed, err = s.crud.Update(txCtx, "Employee", employeeID, maps.Clone(changes)); err != nil {
			return err
		}
		return authrepo.AnnounceEmployeeChange(txCtx, changed)
	})
	return changed, err
}
