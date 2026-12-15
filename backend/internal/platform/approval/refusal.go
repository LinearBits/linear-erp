package approval

import "errors"

// RefusalMessage turns a Verify/Consume error into a message a cashier can act
// on, so a refused approval reads as such instead of a generic permission
// error.
func RefusalMessage(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrBinding):
		return "the approval was given for a different operation, sale, register or amount; ask the approver to approve this operation again"
	case errors.Is(err, ErrUsed):
		return "the approval has already been used; ask the approver to approve again"
	case errors.Is(err, ErrExpired):
		return "the approval has expired; ask the approver to approve again"
	case errors.Is(err, ErrScope):
		return "the approval was given for another company"
	case errors.Is(err, ErrNoKey):
		return "approvals are not configured on this server"
	case errors.Is(err, ErrInvalid):
		return "the approval is invalid; ask the approver to approve again"
	default:
		// The single-use store could not be reached; the approval is intact.
		return "the approval could not be checked right now; try again"
	}
}
