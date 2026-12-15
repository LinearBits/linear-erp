package workflow

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var validVisibilities = map[string]bool{"private": true, "team": true, "public": true}

// validRoles intentionally excludes "owner". Ownership transfer requires a
// dedicated privileged endpoint; editors and viewers are the only roles that
// collaborator management APIs may assign.
var validRoles = map[string]bool{collaboratorEditor: true, collaboratorViewer: true}

// ensureSharedWorkflow verifies the workflow exists within the caller's scope,
// rejecting cross-tenant access (GetWorkflow returns NotFound otherwise).
func (s *Service) ensureSharedWorkflow(ctx context.Context, workflowID string) error {
	if strings.TrimSpace(workflowID) == "" {
		return apperr.BadRequest("workflow id is required")
	}
	if _, err := s.repo.GetWorkflow(ctx, workflowID); err != nil {
		return s.rejectDecisionTableMutation(ctx, workflowID, err)
	}
	return nil
}

// Who may change a workflow.
//
// A run nobody started (a schedule, an ERP event, a signed webhook call) acts
// as the workflow's owner, with the owner's permissions. Whoever can rewrite
// the workflow's steps therefore decides what is done in the owner's name, so
// the workflow edit permission alone is not enough to change someone else's
// workflow. A workflow is changed by:
//
//   - its owner (who created it);
//   - a user holding the workflow manage permission (the company's
//     administrators, who may run any workflow and already see every one);
//   - a collaborator the owner or an administrator added as "editor": that is
//     the owner lending the workflow, knowingly.
//
// Everyone else who can see it (a "viewer" collaborator, or a member of the
// company for a team-visible workflow) reads it and may duplicate it; the copy
// is theirs and runs with their own permissions. Sharing itself (visibility,
// collaborators, the public link) is the owner's and the administrators'
// alone: an editor must not be able to add further editors, hide the workflow
// from its owner's team or publish it.
const (
	collaboratorEditor = "editor"
	collaboratorViewer = "viewer"
)

var (
	errNotWorkflowEditor = apperr.Forbidden("You can view this workflow but not change it: it runs with its owner's permissions. Ask the owner or an administrator to add you as an editor, or duplicate it to make your own copy.")
	errNotWorkflowOwner  = apperr.Forbidden("Only the workflow's owner or an administrator can change who it is shared with.")
)

// ownsOrAdministers reports whether the caller owns the workflow or holds the
// workflow manage permission. A context without a user is the server itself.
// A workflow without an owner lends nobody's permissions (it cannot run on its
// own), so it has no owner to protect.
func ownsOrAdministers(ctx context.Context, wf *wftypes.Workflow) bool {
	userID := tenant.FromContext(ctx).UserID
	if userID == "" || wf.CreatedBy == "" || wf.CreatedBy == userID {
		return true
	}
	return authorizationPort().CheckPermission(ctx, resource, plugincaps.ActionManage) == nil
}

// mayChangeWorkflow is workflowsvc.Config.MayChange: nil when the caller may
// change wf, else the refusal.
func (s *Service) mayChangeWorkflow(ctx context.Context, wf *wftypes.Workflow) error {
	if !isWorkflowKind(wf.Kind) {
		return mayChangeLogicRule(ctx)
	}
	if ownsOrAdministers(ctx, wf) {
		return nil
	}
	role, err := s.callerCollaboratorRole(ctx, wf.ID)
	if err != nil {
		return err
	}
	if role != collaboratorEditor {
		return errNotWorkflowEditor
	}
	return nil
}

// ensureCanManageSharing loads the workflow and refuses share changes from
// anyone but its owner and the administrators. Exposing a workflow outside
// the tenant (public visibility or an anonymous link) additionally requires
// the workflow manage permission.
func (s *Service) ensureCanManageSharing(ctx context.Context, workflowID string, exposesPublicly bool) (*wftypes.Workflow, error) {
	if strings.TrimSpace(workflowID) == "" {
		return nil, apperr.BadRequest("workflow id is required")
	}
	wf, err := s.repo.GetWorkflow(ctx, workflowID)
	if err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, workflowID, err)
	}
	if !ownsOrAdministers(ctx, wf) {
		return nil, errNotWorkflowOwner
	}
	if exposesPublicly {
		if err := authorizationPort().CheckPermission(ctx, resource, plugincaps.ActionManage); err != nil {
			return nil, apperr.Forbidden("making a workflow public requires the workflow manage permission")
		}
	}
	return wf, nil
}

// callerCollaboratorRole returns the calling user's collaborator role on the
// workflow, or "" when they are not a collaborator.
func (s *Service) callerCollaboratorRole(ctx context.Context, workflowID string) (string, error) {
	userID := tenant.FromContext(ctx).UserID
	if userID == "" {
		return "", nil
	}
	collabs, err := s.repo.ListCollaborators(ctx, workflowID)
	if err != nil {
		return "", err
	}
	for _, c := range collabs {
		if c.UserID == userID {
			return c.Role, nil
		}
	}
	return "", nil
}

// tenantUserIDByEmail returns the id of the active user with this email who
// is a member of the caller's company (an active role in it, or a tenant-wide
// one), or "" when there is none: a workflow is the company's, so a user of
// another company of the tenant is not offered as a collaborator. It must run
// inside a transaction: the row is locked FOR SHARE, so the user cannot be
// deleted before the collaborator row that references it is written.
func (r *Repository) tenantUserIDByEmail(ctx context.Context, email string) (string, error) {
	const q = `SELECT u.id FROM users u
		WHERE lower(u.email) = lower($1) AND u.tenant_id = $2 AND u.deleted_at IS NULL
		  AND EXISTS (SELECT 1 FROM user_roles ur
			WHERE ur.auth_user_id = u.id AND ur.tenant_id = $2
			  AND (ur.company_id = $3 OR ur.company_id IS NULL OR ur.company_id = '')
			  AND ur.is_active IS TRUE AND ur.deleted_at IS NULL)
		ORDER BY u.id LIMIT 1
		FOR SHARE OF u`
	var id string
	scope := tenant.FromContext(ctx)
	err := r.querier(ctx).QueryRow(ctx, q, email, scope.TenantID, scope.CompanyID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find tenant user by email: %w", err)
	}
	return id, nil
}

const shareTokenBytes = 24

func newShareToken() (string, error) {
	b := make([]byte, shareTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate share token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func nameFromEmail(email string) string {
	at := strings.Index(email, "@")
	if at <= 0 {
		return email
	}
	return email[:at]
}

func avatarURLFromEmail(email string) string {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return ""
	}
	sum := md5.Sum([]byte(email))
	return "https://www.gravatar.com/avatar/" + hex.EncodeToString(sum[:]) + "?d=identicon"
}
