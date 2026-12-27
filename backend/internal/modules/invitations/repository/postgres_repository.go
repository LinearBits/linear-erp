package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/invitations/types"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// invitationTTL is how long an emailed invitation link stays valid.
const invitationTTL = 7 * 24 * time.Hour

const invitationColumns = `id, email, company_id, tenant_id::text, role, status,
	invited_by, expires_at, accepted_at, created_at, updated_at, link_shared, roles`

// Repository handles persistence for company invitations. Tokens are stored
// as SHA-256 hashes; the raw token exists only in the emailed link.
type Repository struct {
	postgres.RepoBase
}

// NewRepository creates a new invitation repository.
func NewRepository(pool db.Pool) *Repository {
	return &Repository{RepoBase: postgres.RepoBase{Pool: pool}}
}

// TokenHash is the stored form of an invitation token.
func TokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Create inserts a pending invitation in the caller's tenant with a fresh
// random token, returned once in inv.Token for the invitation email.
// inv.LinkShared records whether that link also goes back to the inviter.
func (r *Repository) Create(ctx context.Context, inv *types.Invitation) error {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return fmt.Errorf("generate invitation token: %w", err)
	}
	now := time.Now()
	inv.ID = uuid.New().String()
	inv.Token = hex.EncodeToString(tokenBytes)
	inv.TenantID = tenant.FromContext(ctx).TenantID
	inv.Status = "pending"
	inv.CreatedAt = now
	inv.UpdatedAt = now
	inv.ExpiresAt = now.Add(invitationTTL)
	if inv.TenantID == "" {
		return tenant.MissingTenantScopeError("invitation")
	}

	roles, err := json.Marshal(inv.GivenRoles())
	if err != nil {
		return fmt.Errorf("encode invitation roles: %w", err)
	}
	_, err = r.Querier(ctx).Exec(ctx, `INSERT INTO company_invitations
		(id, email, company_id, tenant_id, role, status, invited_by, token_hash, expires_at, created_at, updated_at, link_shared, roles)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		inv.ID, inv.Email, inv.CompanyID, inv.TenantID,
		inv.Role, inv.Status, inv.InvitedBy, TokenHash(inv.Token),
		inv.ExpiresAt, inv.CreatedAt, inv.UpdatedAt, inv.LinkShared, roles,
	)
	if err != nil {
		// uq_company_invitations_pending_email backs the duplicate pre-check
		// against a concurrent second invite.
		if pgerr.IsUniqueViolation(err) {
			return apperr.Conflict("a pending invitation already exists for this email")
		}
		return fmt.Errorf("create invitation: %w", err)
	}
	return nil
}

// GetByToken finds an invitation by its raw token, across tenants: it backs
// the public accept page, where the token is the credential and the caller
// has no tenant. Returns nil when no invitation matches.
func (r *Repository) GetByToken(ctx context.Context, token string) (*types.Invitation, error) {
	ctx = tenant.BypassContext(postgres.ReadQueryCtx(ctx, r.Pool))
	inv, err := scanInvitation(r.Querier(ctx).QueryRow(ctx,
		`SELECT `+invitationColumns+` FROM company_invitations
		 WHERE token_hash = $1 AND deleted_at IS NULL`, TokenHash(token)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get invitation by token: %w", err)
	}
	return inv, nil
}

// ListByCompany returns a company's pending invitations in the caller's
// tenant.
func (r *Repository) ListByCompany(ctx context.Context, companyID string, includeExpired bool) ([]types.Invitation, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.Pool)
	tenantID := tenant.FromContext(ctx).TenantID
	const q = `SELECT ` + invitationColumns + ` FROM company_invitations
		 WHERE company_id = $1 AND tenant_id = $2 AND status = 'pending' AND ($3 OR expires_at > NOW())
		   AND deleted_at IS NULL
		 ORDER BY created_at DESC, id`
	return pagination.SelectPage(ctx, func(limit, offset int32) ([]types.Invitation, error) {
		paged, args := pagination.AppendLimitOffset(q, []any{companyID, tenantID, includeExpired}, limit, offset)
		rows, err := r.Querier(ctx).Query(ctx, paged, args...)
		if err != nil {
			return nil, fmt.Errorf("list invitations by company: %w", err)
		}
		invitations, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.Invitation, error) {
			inv, err := scanInvitation(row)
			if err != nil {
				return types.Invitation{}, err
			}
			return *inv, nil
		})
		if err != nil {
			return nil, fmt.Errorf("scan invitations: %w", err)
		}
		return invitations, nil
	})
}

// MarkAccepted claims a pending, unexpired invitation in the caller's tenant.
// Two concurrent accepts cannot both succeed.
func (r *Repository) MarkAccepted(ctx context.Context, id string, at time.Time) error {
	tag, err := r.Querier(ctx).Exec(ctx,
		`UPDATE company_invitations
		 SET status = 'accepted', accepted_at = $2, updated_at = $2
		 WHERE id = $1 AND tenant_id = $3 AND status = 'pending' AND expires_at > $2 AND deleted_at IS NULL`,
		id, at, tenant.FromContext(ctx).TenantID)
	if err != nil {
		return fmt.Errorf("accept invitation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.Conflict("invitation is no longer pending")
	}
	return nil
}

// Delete soft-deletes an invitation of the company in the caller's tenant.
func (r *Repository) Delete(ctx context.Context, id, companyID string) error {
	tag, err := r.Querier(ctx).Exec(ctx,
		`UPDATE company_invitations SET deleted_at = NOW(), updated_at = NOW()
		 WHERE id = $1 AND company_id = $2 AND tenant_id = $3 AND deleted_at IS NULL`,
		id, companyID, tenant.FromContext(ctx).TenantID)
	if err != nil {
		return fmt.Errorf("delete invitation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("invitation", id)
	}
	return nil
}

// GetByID returns the company's invitation with that id in the caller's
// tenant, unless it was revoked; nil when there is none.
func (r *Repository) GetByID(ctx context.Context, id, companyID string) (*types.Invitation, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.Pool)
	inv, err := scanInvitation(r.Querier(ctx).QueryRow(ctx,
		`SELECT `+invitationColumns+` FROM company_invitations
		 WHERE id = $1 AND company_id = $2 AND tenant_id = $3 AND deleted_at IS NULL`,
		id, companyID, tenant.FromContext(ctx).TenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get invitation: %w", err)
	}
	return inv, nil
}

// Reissue gives a pending invitation of the company in the caller's tenant a
// fresh token and a full lifetime from now: the earlier link stops working, and
// invitedBy, who sent it again, is its inviter.
// An expired one is renewed too, and linkShared records whether the new link
// also goes back to the inviter. Nil when no pending invitation has that id.
func (r *Repository) Reissue(ctx context.Context, id, companyID, invitedBy string, linkShared bool) (*types.Invitation, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("generate invitation token: %w", err)
	}
	token := hex.EncodeToString(tokenBytes)
	now := time.Now()
	inv, err := scanInvitation(r.Querier(ctx).QueryRow(ctx,
		`UPDATE company_invitations
		 SET token_hash = $4, expires_at = $5, updated_at = $6, link_shared = $7, invited_by = $8
		 WHERE id = $1 AND company_id = $2 AND tenant_id = $3
		   AND status = 'pending' AND deleted_at IS NULL
		 RETURNING `+invitationColumns,
		id, companyID, tenant.FromContext(ctx).TenantID, TokenHash(token), now.Add(invitationTTL), now, linkShared, invitedBy))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reissue invitation: %w", err)
	}
	inv.Token = token
	return inv, nil
}

// GetPendingByEmail returns the pending invitation of email to the company in
// the caller's tenant, or nil.
func (r *Repository) GetPendingByEmail(ctx context.Context, email, companyID string) (*types.Invitation, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.Pool)
	inv, err := scanInvitation(r.Querier(ctx).QueryRow(ctx,
		`SELECT `+invitationColumns+` FROM company_invitations
		 WHERE lower(email) = lower($1) AND company_id = $2 AND tenant_id = $3
		   AND status = 'pending' AND deleted_at IS NULL`,
		email, companyID, tenant.FromContext(ctx).TenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get pending invitation by email: %w", err)
	}
	return inv, nil
}

func scanInvitation(row pgx.Row) (*types.Invitation, error) {
	inv := &types.Invitation{}
	var roles []byte
	err := row.Scan(
		&inv.ID, &inv.Email, &inv.CompanyID, &inv.TenantID,
		&inv.Role, &inv.Status, &inv.InvitedBy,
		&inv.ExpiresAt, &inv.AcceptedAt, &inv.CreatedAt, &inv.UpdatedAt, &inv.LinkShared, &roles,
	)
	if err != nil {
		return inv, err
	}
	if err := json.Unmarshal(roles, &inv.Roles); err != nil {
		return nil, fmt.Errorf("decode invitation roles: %w", err)
	}
	inv.Roles = inv.GivenRoles()
	return inv, nil
}
