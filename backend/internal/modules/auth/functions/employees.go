package functions

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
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
			ctx = plugincaps.WithGate(ctx, plugincaps.Gate{
				Resource: "employee",
				Action:   string(platformauth.ActionEdit),
			})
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

	functions.RegisterTyped(
		registry,
		"createPosStaff",
		func(ctx context.Context, req types.CreatePosStaffRequest) (any, error) {
			ctx, err := mayManageTillStaff(ctx, platformauth.ActionCreate)
			if err != nil {
				return nil, err
			}
			pin := strings.TrimSpace(req.PIN)
			if err := validatePOSPinDigits(pin); err != nil {
				return nil, err
			}
			return d.Users.CreatePosStaff(ctx, req, func(ctx context.Context, employeeID string) error {
				return d.Credentials.ChangeEmployeePINDirect(ctx, employeeID, "", pin)
			})
		},
		// Checked inside the handler: requires pos:manage or employee:create.
		functions.WithAllowAll(),
	)

	functions.RegisterTyped(
		registry,
		"updatePosStaff",
		func(ctx context.Context, req types.UpdatePosStaffRequest) (any, error) {
			ctx, err := mayManageTillStaff(ctx, platformauth.ActionEdit)
			if err != nil {
				return nil, err
			}
			return d.Users.UpdatePosStaff(ctx, req)
		},
		// Checked inside the handler: requires pos:manage or employee:edit.
		functions.WithAllowAll(),
	)

	functions.RegisterTyped(
		registry,
		"removePosStaff",
		func(ctx context.Context, req types.RemovePosStaffRequest) (any, error) {
			ctx, err := mayManageTillStaff(ctx, platformauth.ActionEdit)
			if err != nil {
				return nil, err
			}
			if err := d.Users.RemovePosStaff(ctx, req); err != nil {
				return nil, err
			}
			return map[string]any{"status": "ok"}, nil
		},
		// Checked inside the handler: requires pos:manage or employee:edit.
		functions.WithAllowAll(),
		functions.WithLifecycle(functions.Lifecycle{Entity: "employee", Verb: "remove_till_access", IDKey: "employee_id"}),
	)
}

// mayManageTillStaff lets whoever runs the tills (pos:manage), or keeps the
// staff list (employee, with the given action), manage who works them.
func mayManageTillStaff(ctx context.Context, action platformauth.Action) (context.Context, error) {
	if _, err := platformauth.VerifyAccess(ctx, "pos", platformauth.ActionManage, "", ""); err == nil {
		return plugincaps.WithGate(ctx, plugincaps.Gate{
			Resource: "pos",
			Action:   string(platformauth.ActionManage),
		}), nil
	} else if _, staffErr := platformauth.VerifyAccess(ctx, "employee", action, "", ""); staffErr == nil {
		return plugincaps.WithGate(ctx, plugincaps.Gate{
			Resource: "employee",
			Action:   string(action),
		}), nil
	} else {
		return ctx, err
	}
}

func validatePOSPinDigits(pin string) error {
	if len(pin) < 4 || len(pin) > 8 {
		return apperr.Validation("pin must be 4 to 8 digits")
	}
	for _, r := range pin {
		if r < '0' || r > '9' {
			return apperr.Validation("pin must contain digits only")
		}
	}
	return nil
}
