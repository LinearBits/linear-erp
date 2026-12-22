package users

import (
	"context"
	"strings"
	"time"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companycode"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func companyIsActive(rec map[string]any) bool {
	if v, ok := rec["is_active"]; ok {
		return conv.ToBool(v)
	}
	return true
}

// timestampString renders a row timestamp as RFC 3339 whether the row
// carries it as a time or already as text.
func timestampString(v any) string {
	if t, ok := v.(time.Time); ok {
		return t.UTC().Format(time.RFC3339)
	}
	return conv.AsString(v)
}

func userCompanyRecordFromMap(rec map[string]any, role string, isDefault bool) types.UserCompanyRecord {
	return types.UserCompanyRecord{
		CompanyID:   conv.AsString(rec["id"]),
		CompanyName: conv.AsString(rec["name"]),
		Code:        companycode.Resolve(rec),
		Currency:    strings.TrimSpace(conv.AsString(rec["currency"])),
		Timezone:    strings.TrimSpace(conv.AsString(rec["timezone"])),
		Role:        role,
		IsDefault:   isDefault,
		IsActive:    companyIsActive(rec),
		Archived:    conv.ToBool(rec["archived"]),
		LegalName:   strings.TrimSpace(conv.AsString(rec["legal_name"])),
		City:        strings.TrimSpace(conv.AsString(rec["city"])),
		Country:     strings.TrimSpace(conv.AsString(rec["country"])),
		Email:       strings.TrimSpace(conv.AsString(rec["email"])),
		Phone:       strings.TrimSpace(conv.AsString(rec["phone"])),
		TaxID:       strings.TrimSpace(conv.AsString(rec["tax_id"])),
		LogoURL:     strings.TrimSpace(conv.AsString(rec["logo_url"])),
		CreatedAt:   timestampString(rec["created_at"]),
	}
}

func (s *Service) GetUserCompanies(ctx context.Context, userID string) ([]types.UserCompanyRecord, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	normalizedUserID := strings.TrimSpace(userID)
	if normalizedUserID == "" {
		return nil, apperr.Validation("user_id is required")
	}
	if resolved.UserID == "" {
		return nil, apperr.Forbidden("missing user context")
	}
	// For privileged roles, we return all companies they are entitled to see.
	// Platform admins see everything; Tenant admins see everything in their tenant.
	isPrivileged := false
	role := strings.TrimSpace(resolved.Scope.Role)
	if tenant.IsPlatformAdminRole(role) {
		isPrivileged = true
	} else if tenant.IsTenantAdminRole(role) {
		if resolved.TenantID != "" {
			isPrivileged = true
		}
	}

	if !isPrivileged && normalizedUserID != resolved.UserID {
		return nil, apperr.Forbidden("cannot access companies for another user")
	}

	// An administrator reading another account sees that account's companies:
	// every company only when it holds a tenant-wide role, its own
	// assignments otherwise, never the administrator's own reach.
	allRole := "admin"
	if isPrivileged && normalizedUserID != resolved.UserID {
		wideRole, err := s.tenantWideRole(ctx, normalizedUserID, resolved.TenantID)
		if err != nil {
			return nil, err
		}
		isPrivileged = wideRole != ""
		allRole = wideRole
	}

	if isPrivileged {
		// A tenant's companies are read as stored rows: the system lookup's
		// carry no code, timezone or archived flag, and the list hides archived
		// companies. Outside any tenant only the lookup can list.
		var records []map[string]any
		if resolved.TenantID == "" {
			records, _, err = s.system.ListCompanies(ctx, "", 500, 0)
		} else {
			records, _, err = s.crud.List(ctx, "Company", map[string]any{"tenant_id": resolved.TenantID}, 500, 0)
		}
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(
				ctx, "auth.user_companies.list_companies_failed", "auth.service", "list_companies", err,
			)
		}
		var result []types.UserCompanyRecord
		for _, rec := range records {
			result = append(result, userCompanyRecordFromMap(rec, allRole, false))
		}
		return result, nil
	}

	access, err := s.userRepo.GetCompanyAccess(ctx, normalizedUserID)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx, "auth.user_companies.access_failed", "auth.service", "get_company_access", err,
		)
	}
	if len(access) == 0 {
		return []types.UserCompanyRecord{}, nil
	}

	companyIDs := make([]any, 0, len(access))
	orderedIDs := make([]string, 0, len(access))
	seen := make(map[string]struct{}, len(access))
	accessMap := make(map[string]types.UserCompany)
	for _, a := range access {
		companyID := strings.TrimSpace(a.CompanyID)
		if companyID == "" {
			continue
		}
		if _, exists := seen[companyID]; exists {
			// Several roles in one company: it is listed with the strongest.
			listed := accessMap[companyID]
			listed.IsDefault = listed.IsDefault || a.IsDefault
			if role := strings.TrimSpace(a.RoleType); platformauth.ResolverLevel(role) < platformauth.ResolverLevel(listed.Role) {
				listed.Role = role
			}
			accessMap[companyID] = listed
			continue
		}
		seen[companyID] = struct{}{}
		orderedIDs = append(orderedIDs, companyID)
		companyIDs = append(companyIDs, companyID)
		accessMap[companyID] = types.UserCompany{
			UserID:    a.UserID,
			CompanyID: a.CompanyID,
			Role:      strings.TrimSpace(a.RoleType),
			IsDefault: a.IsDefault,
		}
	}
	if len(companyIDs) == 0 {
		return []types.UserCompanyRecord{}, nil
	}

	res := pagination.ResolveWithMax(1, len(companyIDs), 500)
	records, _, err := s.crud.List(ctx, "Company", map[string]any{
		"id": map[string]any{"$in": companyIDs},
	}, res.Size, res.Offset)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx, "auth.user_companies.company_lookup_failed", "auth.service", "list_companies_by_id", err,
		)
	}

	byID := make(map[string]map[string]any, len(records))
	for _, rec := range records {
		companyID := strings.TrimSpace(conv.AsString(rec["id"]))
		if companyID != "" {
			byID[companyID] = rec
		}
	}
	companies := make([]types.UserCompanyRecord, 0, len(orderedIDs))
	for _, id := range orderedIDs {
		if rec, ok := byID[id]; ok {
			a := accessMap[id]
			companies = append(companies, userCompanyRecordFromMap(rec, a.Role, a.IsDefault))
		}
	}
	return companies, nil
}

// tenantWideRole is the tenant-wide role (owner, tenant administrator, set-up
// administrator) userID holds in tenantID now, or "" when it holds none.
func (s *Service) tenantWideRole(ctx context.Context, userID, tenantID string) (string, error) {
	if strings.TrimSpace(tenantID) == "" {
		return "", nil
	}
	rows, _, err := s.crud.List(ctx, "UserRole", map[string]any{"auth_user_id": userID, "tenant_id": tenantID}, 100, 0)
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(
			ctx, "auth.user_companies.list_roles_failed", "auth.service", "list_user_roles", err,
		)
	}
	now := time.Now().UTC()
	for _, row := range rows {
		role := strings.ToLower(strings.TrimSpace(conv.AsString(row["role_type"])))
		if strings.TrimSpace(conv.AsString(row["company_id"])) == "" && platformauth.IsTenantWideRole(role) &&
			authrepo.UserRoleEffectiveAt(row, now) {
			return role, nil
		}
	}
	return "", nil
}

func extractMapValue(filters any, key string) any {
	m, ok := filters.(map[string]any)
	if !ok {
		return nil
	}
	return m[key]
}

func platformUserMatchesQuery(row map[string]any, query string) bool {
	if query == "" {
		return true
	}
	candidates := []string{
		conv.AsString(row["full_name"]),
		conv.AsString(row["email"]),
	}
	for _, candidate := range candidates {
		if strings.Contains(strings.ToLower(candidate), query) {
			return true
		}
	}
	return false
}
