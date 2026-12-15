package workflow

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	workflowcanvas "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/canvas"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

// defaultShareVisibility applies to workflows without a share row: those
// created before ownership existed, or by the system. They are company-visible;
// a user's new workflow gets an explicit "private" row when it is created.
const defaultShareVisibility = "team"

// buildShareSettings reads the current share + collaborator rows inside a
// transaction, auto-creating a default company-visible share row when none
// exists.
// Both reads are wrapped in a single transaction so a concurrent deletion
// cannot produce a half-populated response.
//
// The share link token is only included in the response when the calling user
// holds at least editor role on this workflow. Viewer-role collaborators and
// plain workspace members see linkEnabled=true (so the UI knows a link exists)
// but do not receive the secret token itself.
func (s *Service) buildShareSettings(ctx context.Context, workflowID string) (workflowcanvas.ShareSettings, error) {
	// RunInTx joins an ambient RLS tx when present and opens a standalone tx
	// otherwise; a raw pool.Begin nested on the RLS pool errors non-retryably.
	var share *workflowrepo.ShareRow
	var collabs []workflowrepo.CollaboratorRow
	if err := postgres.RunInTx(ctx, s.repo.Pool(), func(tx pgx.Tx) error {
		txCtx := db.ContextWithTx(ctx, tx)

		var err error
		share, err = s.repo.GetShare(txCtx, workflowID)
		if errors.Is(err, pgx.ErrNoRows) {
			id := uuid.New().String()
			if err := s.repo.UpsertShare(txCtx, id, workflowID, defaultShareVisibility, false, ""); err != nil {
				return err
			}
			share = &workflowrepo.ShareRow{ID: id, WorkflowID: workflowID, Visibility: defaultShareVisibility}
		} else if err != nil {
			return err
		}

		collabs, err = s.repo.ListCollaborators(txCtx, workflowID)
		return err
	}); err != nil {
		return workflowcanvas.ShareSettings{}, err
	}

	// The link token is a capability: only those who may change the workflow
	// (owner, administrators, editors) receive it.
	callerIsEditor := false
	if wf, err := s.repo.GetWorkflow(ctx, workflowID); err == nil {
		callerIsEditor = ownsOrAdministers(ctx, wf)
		if callerID := tenant.FromContext(ctx).UserID; !callerIsEditor && callerID != "" {
			for _, c := range collabs {
				if c.UserID == callerID && c.Role == collaboratorEditor {
					callerIsEditor = true
					break
				}
			}
		}
	}

	members := make([]workflowcanvas.ShareMember, 0, len(collabs))
	for _, c := range collabs {
		members = append(members, workflowcanvas.ShareMember{
			UserID:    c.UserID,
			Name:      nameFromEmail(c.Email),
			Email:     c.Email,
			AvatarURL: avatarURLFromEmail(c.Email),
			Role:      c.Role,
			AddedAt:   c.AddedAt.UTC().Format(time.RFC3339),
		})
	}

	out := workflowcanvas.ShareSettings{
		Visibility:    share.Visibility,
		Members:       members,
		LinkEnabled:   share.LinkEnabled,
		LinkExpiresAt: shareLinkExpiry(share),
	}
	// Only expose the raw token to editors/owners; viewers learn the link
	// is enabled but cannot extract the secret capability credential.
	if share.LinkEnabled && callerIsEditor {
		out.ShareLink = share.LinkToken
	}
	return out, nil
}

// shareLinkExpiry is the deadline of an enabled share link in RFC 3339 (UTC),
// or "" when the link is off or never expires. It is not a secret: everyone
// who may read the share settings learns whether the link still works.
func shareLinkExpiry(share *workflowrepo.ShareRow) string {
	if share == nil || !share.LinkEnabled || share.LinkExpiresAt == nil {
		return ""
	}
	return share.LinkExpiresAt.UTC().Format(time.RFC3339)
}

// GetShareSettings returns (auto-creating a default company-visible) share state.
func (s *Service) GetShareSettings(ctx context.Context, workflowID string) (workflowcanvas.ShareSettings, error) {
	if err := s.ensureSharedWorkflow(ctx, workflowID); err != nil {
		return workflowcanvas.ShareSettings{}, err
	}
	return s.buildShareSettings(ctx, workflowID)
}

// SetShareVisibility updates visibility and returns the full settings.
// The read of the current share and the subsequent write are wrapped in a
// transaction with a row-level lock to prevent concurrent clobbers.
func (s *Service) SetShareVisibility(ctx context.Context, workflowID, visibility string) (workflowcanvas.ShareSettings, error) {
	visibility = strings.ToLower(strings.TrimSpace(visibility))
	if !validVisibilities[visibility] {
		return workflowcanvas.ShareSettings{}, apperr.BadRequest("invalid visibility")
	}
	if _, err := s.ensureCanManageSharing(ctx, workflowID, visibility == "public"); err != nil {
		return workflowcanvas.ShareSettings{}, err
	}
	if err := postgres.RunInTx(ctx, s.repo.Pool(), func(tx pgx.Tx) error {
		txCtx := db.ContextWithTx(ctx, tx)
		cur, err := s.currentShareInTx(txCtx, workflowID)
		if err != nil {
			return err
		}
		if visibility != "public" && (cur.LinkEnabled || cur.LinkToken != "") {
			// The link opens the workflow only while it is public. A workflow
			// that stops being public loses its link here, not only when the
			// client remembers to turn it off: the token must not come back
			// to life with the next "public".
			if err := s.repo.UpsertShare(txCtx, cur.ID, workflowID, visibility, false, ""); err != nil {
				return err
			}
			return s.repo.SetShareLinkExpiry(txCtx, workflowID, nil)
		}
		return s.repo.UpsertShare(txCtx, cur.ID, workflowID, visibility, cur.LinkEnabled, cur.LinkToken)
	}); err != nil {
		return workflowcanvas.ShareSettings{}, err
	}
	return s.buildShareSettings(ctx, workflowID)
}

// AddShareCollaborator adds (or re-roles) a collaborator identified by email.
// The email must belong to an existing, active tenant member.
func (s *Service) AddShareCollaborator(ctx context.Context, workflowID, email, role string) (workflowcanvas.ShareSettings, error) {
	wf, err := s.ensureCanManageSharing(ctx, workflowID, false)
	if err != nil {
		return workflowcanvas.ShareSettings{}, err
	}
	email = strings.TrimSpace(email)
	role = strings.ToLower(strings.TrimSpace(role))
	if email == "" {
		return workflowcanvas.ShareSettings{}, apperr.BadRequest("email is required")
	}
	if err := validation.Email("email", email); err != nil {
		return workflowcanvas.ShareSettings{}, apperr.BadRequest("invalid email address")
	}
	if !validRoles[role] {
		return workflowcanvas.ShareSettings{}, apperr.BadRequest("invalid role")
	}
	// Resolve the email to an active user of this tenant and write the
	// collaborator row in one transaction: the collaborator is that user
	// (workflow_collaborators.user_id references users), and the lookup locks
	// the user row so it cannot be deleted before the row is written.
	if err := postgres.RunInTx(ctx, s.repo.Pool(), func(tx pgx.Tx) error {
		addTxCtx := db.ContextWithTx(ctx, tx)
		userID, err := s.repo.tenantUserIDByEmail(addTxCtx, email)
		if err != nil {
			return err
		}
		if userID == "" {
			return apperr.BadRequest("No user of this company has that email address.")
		}
		if userID == wf.CreatedBy {
			// A collaborator row must never lower the owner's own rights.
			return apperr.BadRequest("That user owns this workflow and already has full access to it.")
		}
		return s.repo.UpsertCollaborator(addTxCtx, uuid.New().String(), workflowID, userID, email, role)
	}); err != nil {
		return workflowcanvas.ShareSettings{}, err
	}
	return s.buildShareSettings(ctx, workflowID)
}

// UpdateShareCollaborator changes a collaborator's role. userID is the member
// id the share settings list: the id of a user who is already a collaborator
// on this workflow.
func (s *Service) UpdateShareCollaborator(ctx context.Context, workflowID, userID, role string) (workflowcanvas.ShareSettings, error) {
	if _, err := s.ensureCanManageSharing(ctx, workflowID, false); err != nil {
		return workflowcanvas.ShareSettings{}, err
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return workflowcanvas.ShareSettings{}, apperr.BadRequest("user id is required")
	}
	role = strings.ToLower(strings.TrimSpace(role))
	if !validRoles[role] {
		return workflowcanvas.ShareSettings{}, apperr.BadRequest("invalid role")
	}
	if err := postgres.RunInTx(ctx, s.repo.Pool(), func(tx pgx.Tx) error {
		updateTxCtx := db.ContextWithTx(ctx, tx)
		return s.repo.UpdateCollaboratorRole(updateTxCtx, workflowID, userID, role)
	}); err != nil {
		return workflowcanvas.ShareSettings{}, err
	}
	return s.buildShareSettings(ctx, workflowID)
}

// RemoveShareCollaborator deletes a collaborator.
func (s *Service) RemoveShareCollaborator(ctx context.Context, workflowID, userID string) (workflowcanvas.ShareSettings, error) {
	if _, err := s.ensureCanManageSharing(ctx, workflowID, false); err != nil {
		return workflowcanvas.ShareSettings{}, err
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return workflowcanvas.ShareSettings{}, apperr.BadRequest("user id is required")
	}
	if err := postgres.RunInTx(ctx, s.repo.Pool(), func(tx pgx.Tx) error {
		delTxCtx := db.ContextWithTx(ctx, tx)
		return s.repo.DeleteCollaborator(delTxCtx, workflowID, userID)
	}); err != nil {
		return workflowcanvas.ShareSettings{}, err
	}
	return s.buildShareSettings(ctx, workflowID)
}

// SetShareLink toggles the public share link. Disabling revokes the token, so
// re-enabling always mints a fresh one (a leaked link never comes back to
// life); expiresAt optionally bounds the link's lifetime. The read of the
// current share and the subsequent write are wrapped in a transaction with a
// row-level lock to prevent concurrent clobbers.
func (s *Service) SetShareLink(ctx context.Context, workflowID string, enabled bool, expiresAt *time.Time) (workflowcanvas.ShareSettings, error) {
	if expiresAt != nil && !expiresAt.After(time.Now()) {
		return workflowcanvas.ShareSettings{}, apperr.BadRequest("expiresAt must be in the future")
	}
	if _, err := s.ensureCanManageSharing(ctx, workflowID, enabled); err != nil {
		return workflowcanvas.ShareSettings{}, err
	}
	if err := postgres.RunInTx(ctx, s.repo.Pool(), func(tx pgx.Tx) error {
		txCtx := db.ContextWithTx(ctx, tx)
		cur, err := s.currentShareInTx(txCtx, workflowID)
		if err != nil {
			return err
		}
		if enabled && cur.Visibility != "public" {
			return apperr.Validation("Share the workflow publicly first: its link opens only while the workflow is public.")
		}
		token := cur.LinkToken
		if !enabled {
			token = ""
			expiresAt = nil
		} else if token == "" {
			token, err = newShareToken()
			if err != nil {
				return err
			}
		}
		if err := s.repo.UpsertShare(txCtx, cur.ID, workflowID, cur.Visibility, enabled, token); err != nil {
			return err
		}
		return s.repo.SetShareLinkExpiry(txCtx, workflowID, expiresAt)
	}); err != nil {
		return workflowcanvas.ShareSettings{}, err
	}
	return s.buildShareSettings(ctx, workflowID)
}

// GetPublicWorkflowByShareToken validates a public share-link token and returns read-only canvas data.
func (s *Service) GetPublicWorkflowByShareToken(ctx context.Context, token string) (*workflowrepo.PublicSharedWorkflow, error) {
	if strings.TrimSpace(token) == "" {
		return nil, apperr.BadRequest("share token is required")
	}
	out, err := s.repo.GetPublicWorkflowByShareToken(ctx, token)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFoundMsg("share link not found or disabled")
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// currentShareInTx loads the share row with a FOR UPDATE lock inside an
// active transaction, creating one with defaultShareVisibility when none exists.
// Must be called with a txCtx produced by db.ContextWithTx.
func (s *Service) currentShareInTx(txCtx context.Context, workflowID string) (workflowShareState, error) {
	share, err := s.repo.GetShareForUpdate(txCtx, workflowID)
	if errors.Is(err, pgx.ErrNoRows) {
		id := uuid.New().String()
		if err := s.repo.UpsertShare(txCtx, id, workflowID, defaultShareVisibility, false, ""); err != nil {
			return workflowShareState{}, err
		}
		return workflowShareState{ID: id, Visibility: defaultShareVisibility}, nil
	}
	if err != nil {
		return workflowShareState{}, err
	}
	return workflowShareState{
		ID:          share.ID,
		Visibility:  share.Visibility,
		LinkEnabled: share.LinkEnabled,
		LinkToken:   share.LinkToken,
	}, nil
}

type workflowShareState struct {
	ID          string
	Visibility  string
	LinkEnabled bool
	LinkToken   string
}
