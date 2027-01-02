package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (r *postgresUserRepository) FindByOIDCSubject(
	ctx context.Context,
	issuer, subject string,
) (*types.User, error) {
	issuer = strings.TrimSpace(issuer)
	subject = strings.TrimSpace(subject)
	if issuer == "" || subject == "" {
		return nil, types.ErrUserNotFound
	}
	scope := tenant.FromContext(ctx)
	q := `SELECT ` + userColumns + ` FROM workspace_members
		WHERE oidc_issuer = $1 AND oidc_subject = $2 AND deleted_at IS NULL`
	args := []any{issuer, subject}
	if scope.TenantID != "" {
		q += ` AND tenant_id = $3`
		args = append(args, scope.TenantID)
	} else {
		ctx = tenant.BypassContext(ctx)
	}
	ctx = postgres.ReadQueryCtx(ctx, r.db)
	u, err := scanUser(r.readQuerier(ctx).QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, types.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user by oidc subject: %w", err)
	}
	return u, nil
}

// LinkOIDCIdentity binds an IdP-verified (issuer, subject) pair to an existing user.
// Returns an error when the user is already linked to a different subject at the same issuer.
func (r *postgresUserRepository) LinkOIDCIdentity(
	ctx context.Context,
	userID, issuer, subject string,
) error {
	userID = strings.TrimSpace(userID)
	issuer = strings.TrimSpace(issuer)
	subject = strings.TrimSpace(subject)
	if userID == "" || issuer == "" || subject == "" {
		return fmt.Errorf("user id, issuer, and subject are required")
	}
	scope := tenant.FromContext(ctx)
	q := `
		UPDATE workspace_members
		SET oidc_issuer = $1, oidc_subject = $2, updated_at = NOW()
		WHERE id = $3
		  AND deleted_at IS NULL
		  AND (
		    COALESCE(oidc_issuer, '') = ''
		    OR COALESCE(oidc_subject, '') = ''
		    OR (oidc_issuer = $1 AND oidc_subject = $2)
		  )`
	args := []any{issuer, subject, userID}
	if scope.TenantID != "" {
		q += ` AND tenant_id = $4`
		args = append(args, scope.TenantID)
	}
	tag, err := r.querier(ctx).Exec(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("link oidc identity: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("oidc identity already linked to a different subject")
	}
	return nil
}
