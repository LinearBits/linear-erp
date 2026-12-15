package functions

import (
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"context"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
)

func registerEmployeeFunctions(registry *functions.Registry, d Deps) {
	functions.RegisterTyped(
		registry,
		"changeEmployeePIN",
		func(ctx context.Context, data pinChangePayload) (any, error) {
			newPIN := strings.TrimSpace(data.NewPIN)
			if newPIN == "" {
				return nil, apperr.BadRequest("new_pin is required")
			}
			oldPIN := strings.TrimSpace(data.OldPIN)
			// Anyone may change their own PIN with their current one; setting
			// someone else's needs employee:edit.
			if data.Self {
				if err := d.Credentials.ChangeOwnPIN(ctx, oldPIN, newPIN); err != nil {
					return nil, err
				}
				return map[string]any{"status": "ok"}, nil
			}
			if _, err := platformauth.VerifyAccess(ctx, "employee", platformauth.ActionEdit, "", ""); err != nil {
				return nil, err
			}
			employeeID := strings.TrimSpace(data.EmployeeID)
			userID := strings.TrimSpace(data.UserID)
			if employeeID != "" && userID == "" {
				if err := d.Credentials.ChangeEmployeePINDirect(ctx, employeeID, oldPIN, newPIN); err != nil {
					return nil, err
				}
				return map[string]any{"status": "ok"}, nil
			}
			targetUserID := stringutil.FirstNonEmpty(userID, employeeID)
			if targetUserID == "" {
				return nil, apperr.BadRequest("user_id or employee_id is required")
			}
			if err := d.Credentials.ChangeEmployeePIN(ctx, targetUserID, oldPIN, newPIN); err != nil {
				return nil, err
			}
			return map[string]any{"status": "ok"}, nil
		},
		// The handler gates each way: self needs the old PIN, others employee:edit.
		functions.WithAllowAll(),
	)
}
