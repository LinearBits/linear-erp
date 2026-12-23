package authcore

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

// managesPeoplesLeaveAndTime reports whether a role handles other people's
// leave and time: a grant on the record's own resource, HR editing
// (employee:edit) or deciding leave (leaverequest:approve).
func managesPeoplesLeaveAndTime(canon string, can func(string, Action) bool) bool {
	return can(canon, ActionView) || can("employee", ActionEdit) || can("leaverequest", ActionApprove)
}
