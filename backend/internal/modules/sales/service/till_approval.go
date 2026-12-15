package service

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// recordTillApproval records the supervisor approval an operation just spent,
// in the operation's transaction, as a decided POS approval request
// (approval.decided fires for workflows). An approval decided from a
// supervisor's device (claims.Requester set) already has its request.
func (s *DefaultService) recordTillApproval(ctx context.Context, claims approval.Claims, reference string) error {
	if claims.Requester != "" || db.TxFromContext(ctx) == nil {
		return nil
	}
	return approvalchain.RecordInPerson(ctx, approvalchain.InPersonApproval{
		Action:         claims.Action,
		ResourceID:     claims.ResourceID,
		Amount:         claims.Amount,
		ApproverUserID: claims.ApproverUserID,
		Reference:      reference,
	}, time.Now())
}
