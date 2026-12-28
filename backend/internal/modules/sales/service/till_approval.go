package service

import (
	"context"
	"errors"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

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

type tillApprovalPolicy struct {
	resource, action                      string
	reference, selfMessage, deniedMessage string
	refuse                                func(string) error
	check                                 func(plugincaps.RoleLimits) error
}

func (s *DefaultService) approveTillAction(ctx context.Context, token, tenantID, companyID string, want approval.Binding, policy tillApprovalPolicy) (approval.Claims, error) {
	claims, err := approval.ConsumeSecondPerson(ctx, token, tenantID, companyID, want, time.Now())
	switch {
	case errors.Is(err, approval.ErrNonceClaim):
		return approval.Claims{}, err
	case errors.Is(err, approval.ErrSelfApproval):
		return approval.Claims{}, policy.refuse(policy.selfMessage)
	case err != nil:
		return approval.Claims{}, policy.refuse(approval.RefusalMessage(err))
	}
	limits, err := plugincaps.RoleLimitsForUser(ctx, s.auth, plugincaps.AuthorizeRequest{
		UserID: claims.AuthorityUserID(), TenantID: tenantID, CompanyID: companyID,
		Action: policy.action, Resource: policy.resource,
	})
	if err != nil {
		return approval.Claims{}, policy.refuse(policy.deniedMessage)
	}
	if err := policy.check(limits); err != nil {
		return approval.Claims{}, err
	}
	if err := s.recordTillApproval(ctx, claims, policy.reference); err != nil {
		return approval.Claims{}, err
	}
	return claims, nil
}
