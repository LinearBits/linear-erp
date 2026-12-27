package service

import (
	"context"
	"time"

	invtypes "github.com/LinearBits/linear-erp/internal/modules/invitations/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

const invitationEntity = "Invitation"

// invitationRecord is an invitation as the company's workflows read it. The
// link in it lets somebody in, so it is left out.
func invitationRecord(inv *invtypes.Invitation) map[string]any {
	return map[string]any{
		"id": inv.ID, "tenant_id": inv.TenantID, "company_id": inv.CompanyID, "email": inv.Email,
		"role": inv.Role, "roles": inv.GivenRoles(), "status": inv.Status,
		"invited_by": inv.InvitedBy, "expires_at": inv.ExpiresAt,
	}
}

// store saves a new invitation and announces it.
func (s *DefaultService) store(ctx context.Context, inv *invtypes.Invitation) error {
	return s.txMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		if err := s.repo.Create(ctx, inv); err != nil {
			return err
		}
		return crud.PublishCreated(ctx, invitationEntity, inv.ID, invitationRecord(inv))
	})
}

// revoke removes an invitation and announces it.
func (s *DefaultService) revoke(ctx context.Context, inv *invtypes.Invitation) error {
	return s.txMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		if err := s.repo.Delete(ctx, inv.ID, inv.CompanyID); err != nil {
			return err
		}
		return crud.PublishDeleted(ctx, invitationEntity, inv.ID, invitationRecord(inv))
	})
}

// AnnounceAccepted tells the company who joined by the invitation.
func AnnounceAccepted(ctx context.Context, inv *invtypes.Invitation, userID string, at time.Time) error {
	before := invitationRecord(inv)
	before["status"] = "pending"
	return crud.PublishStatusChange(ctx, invitationEntity, inv.ID, before,
		map[string]any{"status": "accepted", "user_id": userID, "accepted_at": at})
}
