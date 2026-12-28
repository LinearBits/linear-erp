package repository

import (
	"strconv"
	"strings"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// userMemberOfCompanyFilterKey carries a company_id filter on the User entity
// past the unknown-column and tenant-scope stripping: users have no company_id
// column, so "the users of this company" means the users holding a role there.
const userMemberOfCompanyFilterKey = "__member_of_company"

// rewriteUserCompanyFilter turns a company_id filter on User into the
// membership filter. It mutates filters in place.
func rewriteUserCompanyFilter(entity string, filters map[string]any) {
	if filters == nil || entitypolicy.NormalizeEntity(entity) != "user" {
		return
	}
	raw, ok := filters["company_id"]
	if !ok {
		return
	}
	delete(filters, "company_id")
	companyID, _ := raw.(string)
	companyID = strings.TrimSpace(companyID)
	if lower := strings.ToLower(companyID); lower == "" || lower == "undefined" || lower == "null" {
		return
	}
	filters[userMemberOfCompanyFilterKey] = companyID
}

// userCompanyMembershipPart is the predicate for userMemberOfCompanyFilterKey:
// an effective role assignment in the company, or a tenant-wide role (tenant
// admins belong to every company of their tenant).
func userCompanyMembershipPart(placeholder int) string {
	return pgkit.FormatSQL(`EXISTS (
	SELECT 1 FROM user_roles ur
	WHERE ur.member_id = workspace_members.id
		AND ur.tenant_id = workspace_members.tenant_id
		AND ur.deleted_at IS NULL
		AND ur.is_active = true
		AND (ur.status IS NULL OR BTRIM(ur.status) = '' OR LOWER(BTRIM(ur.status)) = 'active')
		AND (ur.valid_from IS NULL OR ur.valid_from <= NOW())
		AND (ur.expires_at IS NULL OR ur.expires_at > NOW())
		AND (ur.company_id = $%s OR ur.company_id IS NULL OR ur.company_id = '')
)`, pgkit.LiteralSQL(strconv.Itoa(placeholder))).SQL()
}
