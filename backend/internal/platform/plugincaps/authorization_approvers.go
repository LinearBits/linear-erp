package plugincaps

import (
	"context"
	"errors"
)

// CompanyApproverCounter is an optional extension of AuthorizationPort: how
// many distinct active users other than req.UserID hold a role in req's
// tenant/company that grants req.Resource/req.Action with CanApproveOrders.
// It stops counting at limit, and reports at least limit when it cannot see
// every candidate (fail closed).
type CompanyApproverCounter interface {
	CountCompanyApprovers(ctx context.Context, req AuthorizeRequest, limit int) (int, error)
}

// ErrApproverCountUnavailable is returned when the authorization port cannot
// count approvers; callers must keep their stricter rule.
var ErrApproverCountUnavailable = errors.New("authorization: approver count is unavailable")

// CountCompanyApprovers counts approvers through port, failing closed when the
// port does not support it.
func CountCompanyApprovers(ctx context.Context, port AuthorizationPort, req AuthorizeRequest, limit int) (int, error) {
	counter, ok := port.(CompanyApproverCounter)
	if !ok || counter == nil {
		return 0, ErrApproverCountUnavailable
	}
	return counter.CountCompanyApprovers(ctx, req, limit)
}
