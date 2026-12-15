package authcore

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// hrOwnRecordEntities are an employee's own leave and time records. Every
// staff role that opens the staff directory (employee:view) reaches them
// through their parent resource (entitypolicy.ParentPermissionResources), so
// without this a sales rep would list every colleague's leave, with its
// reasons, balances and hours.
var hrOwnRecordEntities = map[string]bool{
	"leaverequest":           true,
	"leavebalance":           true,
	"leavebalanceadjustment": true,
	"timelog":                true,
}

// managesPeoplesLeaveAndTime reports whether the caller handles other
// people's leave and time: a grant on the record's own resource, HR editing
// (employee:edit) or deciding leave (leaverequest:approve).
func managesPeoplesLeaveAndTime(ctx context.Context, canon string) bool {
	silent := plugincaps.WithSilentPermissionCheck(ctx)
	return CheckPermission(silent, canon, ActionView) == nil ||
		CheckPermission(silent, "employee", ActionEdit) == nil ||
		CheckPermission(silent, "leaverequest", ActionApprove) == nil
}
