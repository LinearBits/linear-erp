package users

import (
	"context"
	"crypto/rand"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/credentials"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// NormalizeUserCreate validates user scaffold fields on create.
// Tenant scope is required so creates cannot land without a tenant_id (fail-closed).
func NormalizeUserCreate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("user data is required")
	}
	tenantID := strings.TrimSpace(conv.AsString(data["tenant_id"]))
	if tenantID == "" {
		tenantID = strings.TrimSpace(conv.AsString(data["tenantId"]))
	}
	if tenantID == "" {
		return apperr.Validation("tenant_id is required")
	}
	data["tenant_id"] = tenantID
	email := strings.TrimSpace(strings.ToLower(conv.AsString(data["email"])))
	if email == "" {
		return apperr.Validation("email is required")
	}
	data["email"] = email
	return nil
}

// NormalizeUserUpdate validates partial user updates.
// When tenant_id is present it must be non-empty (prevents clearing tenant scope).
func NormalizeUserUpdate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("user data is required")
	}
	if _, hasTenant := data["tenant_id"]; hasTenant {
		tenantID := strings.TrimSpace(conv.AsString(data["tenant_id"]))
		if tenantID == "" {
			return apperr.Validation("tenant_id cannot be empty")
		}
		data["tenant_id"] = tenantID
	}
	if _, hasTenantID := data["tenantId"]; hasTenantID {
		tenantID := strings.TrimSpace(conv.AsString(data["tenantId"]))
		if tenantID == "" {
			return apperr.Validation("tenant_id cannot be empty")
		}
		data["tenant_id"] = tenantID
		delete(data, "tenantId")
	}
	if _, ok := data["email"]; ok {
		email := strings.TrimSpace(strings.ToLower(conv.AsString(data["email"])))
		if email == "" {
			return apperr.Validation("email is required")
		}
		data["email"] = email
	}
	return nil
}

// PrepareGenericUserCreate gives a user created through generic CRUD a
// random password it must change.
func PrepareGenericUserCreate(_ context.Context, data map[string]any) error {
	delete(data, "password")
	delete(data, "password_hash")

	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return apperr.Internal("generate user credential", err)
	}
	hash, err := bcrypt.GenerateFromPassword(secret, credentials.HashCost)
	if err != nil {
		return apperr.Internal("hash user credential", err)
	}
	data["password_hash"] = string(hash)
	data["must_change_password"] = true
	return nil
}

// PrepareGenericUserRoleCreate stamps the acting user on a role assignment
// created through generic CRUD.
func PrepareGenericUserRoleCreate(ctx context.Context, data map[string]any) error {
	actorID := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if actorID == "" {
		actorID = strings.TrimSpace(logging.UserIDFromContext(ctx))
	}
	if actorID == "" {
		return apperr.Unauthorized("authenticated user is required")
	}
	data["auth_user_id"] = actorID
	data["assigned_by"] = actorID
	data["created_by"] = actorID
	return nil
}
