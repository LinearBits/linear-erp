package approvalchain

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

// Approver roles every shop has: the company administrator, and the
// supervisor who runs the floor. A request routed without a rule naming its
// approvers goes to them (DefaultApproverRoles).
const (
	RoleCompanyAdmin = "company_admin"
	RoleSupervisor   = "supervisor"
	roleManager      = "manager"
)

// ApproverRoles are the built-in roles a chain stage (or a workflow's
// "Request approval" step) may wait for: the ones that hold the right to
// decide approval requests. A custom role based on one of them may be named
// too (Roles.Resolve); any other role would leave the request waiting for
// someone who cannot decide it.
var ApproverRoles = []string{RoleCompanyAdmin, roleManager, RoleSupervisor}

// IsApproverRole reports whether role is one of ApproverRoles.
func IsApproverRole(role string) bool {
	return slices.Contains(ApproverRoles, normalizeRole(role))
}

// adminRoles administer the company: each of them decides what a
// company_admin decides.
var adminRoles = []string{RoleCompanyAdmin, "admin", "tenant_admin", "owner"}

// IsAdminRole reports whether role administers the company.
func IsAdminRole(role string) bool {
	return slices.Contains(adminRoles, normalizeRole(role))
}

// RoleSatisfies reports whether a user holding one of roles may act as an
// approver of required: they hold it, or a role above it in the line of
// management (company administrators above managers above supervisors).
func RoleSatisfies(required string, roles ...string) bool {
	required = normalizeRole(required)
	if required == "" {
		return false
	}
	for _, role := range roles {
		role = normalizeRole(role)
		if role == "" {
			continue
		}
		if role == required || slices.Contains(decidedAlsoBy(required), role) {
			return true
		}
	}
	return false
}

// decidedAlsoBy lists the roles above required in the line of management.
func decidedAlsoBy(required string) []string {
	switch required {
	case RoleCompanyAdmin, roleManager:
		return adminRoles
	case RoleSupervisor:
		return append([]string{roleManager}, adminRoles...)
	}
	return nil
}

func normalizeRole(role string) string { return strings.ToLower(strings.TrimSpace(role)) }

// DefaultApproverRoles is who decides a record that no chain and no rule
// gives approvers: the company administrator, and for operational records
// also the supervisor, unless the company sends them to its administrator
// only (Settings > Workflow, workflowsettings.KeyDefaultApprovers). Payroll
// and expenses are money paid to staff, which a supervisor (one of the
// payees) does not approve.
func DefaultApproverRoles(ctx context.Context, recordType string) []string {
	switch normalizeRole(recordType) {
	case RecordPayrollRun, RecordExpense:
		return []string{RoleCompanyAdmin}
	}
	if workflowsettings.Current(ctx).DefaultApprovers == workflowsettings.ApproversAdminOnly {
		return []string{RoleCompanyAdmin}
	}
	return []string{RoleSupervisor, RoleCompanyAdmin}
}

// WithAdminApprover returns roles with the company administrator added when
// none of them is it: whoever a rule names, the company's administrators can
// always decide, so a request never waits for a role nobody holds.
func WithAdminApprover(roles []string) []string {
	out := make([]string, 0, len(roles)+1)
	for _, role := range roles {
		if role = normalizeRole(role); role != "" && !slices.Contains(out, role) {
			out = append(out, role)
		}
	}
	if !slices.Contains(out, RoleCompanyAdmin) {
		out = append(out, RoleCompanyAdmin)
	}
	return out
}

// SelfApprovedKey marks a decision history entry (and the approval events
// of the request) made by a requester who was the only one able to decide.
const SelfApprovedKey = "self_approved"

// ---- the company's custom roles ---------------------------------------------

// CompanyRole is a role the company set up itself (Settings > Roles): it is
// named by its id, held through role assignments that carry the id, and
// decides what its base role decides.
type CompanyRole struct {
	ID   string
	Name string
	// Code is the role's code when the row mirrors a built-in role; empty
	// for a role the company made.
	Code string
	// Base is the built-in role the custom role is based on.
	Base string
}

// Roles are the custom roles of a company a stage may name.
type Roles []CompanyRole

// Resolve finds the custom role that token names: its id, its name or its
// code, case-insensitively.
func (r Roles) Resolve(token string) (CompanyRole, bool) {
	token = normalizeRole(token)
	if token == "" {
		return CompanyRole{}, false
	}
	for _, role := range r {
		if strings.ToLower(role.ID) == token || normalizeRole(role.Name) == token || (role.Code != "" && normalizeRole(role.Code) == token) {
			return role, true
		}
	}
	return CompanyRole{}, false
}

// maxCompanyRoles bounds how many custom roles of a company are read; a
// company sets up a handful.
const maxCompanyRoles = 500

// roleBase is the built-in role a Role row is based on: its base_role_type,
// else its code (a row that mirrors a built-in role).
func roleBase(row map[string]any) string {
	if base := normalizeRole(conv.AsString(row["base_role_type"])); base != "" {
		return base
	}
	return normalizeRole(conv.AsString(row["role_code"]))
}

// LoadRoles reads the active custom roles of the caller's company (and the
// tenant-wide ones), the roles a stage may name besides the built-in
// ApproverRoles.
func LoadRoles(ctx context.Context, repo plugincaps.CRUDPort) (Roles, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		return nil, nil
	}
	filters := map[string]any{"tenant_id": scope.TenantID, "is_system_role": false, "is_active": true, "__skip_total": true}
	rows, err := repo.ListData(ctx, "Role", filters, maxCompanyRoles, 0)
	if err != nil {
		return nil, fmt.Errorf("list company roles: %w", err)
	}
	roles := make(Roles, 0, len(rows))
	for _, row := range rows {
		company := strings.TrimSpace(conv.AsString(row["company_id"]))
		if conv.ToBool(row["archived"]) || (company != "" && company != scope.CompanyID) {
			continue
		}
		id := strings.TrimSpace(conv.AsString(row["id"]))
		if id == "" {
			continue
		}
		roles = append(roles, CompanyRole{
			ID:   id,
			Name: strings.TrimSpace(conv.AsString(row["name"])),
			Code: normalizeRole(conv.AsString(row["role_code"])),
			Base: roleBase(row),
		})
	}
	return roles, nil
}

// ResolveApproverRole returns the stage approver that role names: a built-in
// approver role as it is, or a custom role of the company (by id, name or
// code) based on one, stored by id with its base role and name. Any other
// role is refused: nobody holding it could decide, so the request would wait
// forever.
func ResolveApproverRole(role string, roles Roles) (Approver, error) {
	role = strings.TrimSpace(role)
	if IsApproverRole(role) {
		return Approver{Type: ApproverRole, Role: normalizeRole(role)}, nil
	}
	custom, ok := roles.Resolve(role)
	if !ok {
		return Approver{}, apperr.Validation(fmt.Sprintf("%q is not a role of this company that can approve: choose company admin, manager, supervisor, or a custom role based on one of them", role))
	}
	if !IsApproverRole(custom.Base) {
		base := custom.Base
		if base == "" {
			base = "no base role"
		}
		return Approver{}, apperr.Validation(fmt.Sprintf("%s cannot approve: it is based on %s. Base it on company admin, manager or supervisor", custom.Name, strings.ReplaceAll(base, "_", " ")))
	}
	return Approver{Type: ApproverRole, Role: custom.ID, BaseRole: normalizeRole(custom.Base), Name: custom.Name}, nil
}

// decidedBy reports whether a user holding roleType (the base role type of
// their assignment) and the custom role roleID may decide what the approver
// requires. A custom role is decided by its holders and by whoever is above
// its base role in the line of management, as a built-in role is.
func (a Approver) decidedBy(roleType, baseRoleType, roleID string) bool {
	if a.Type != ApproverRole {
		return false
	}
	if a.BaseRole == "" {
		return RoleSatisfies(a.Role, roleType, baseRoleType)
	}
	if roleID != "" && strings.EqualFold(roleID, a.Role) {
		return true
	}
	above := decidedAlsoBy(normalizeRole(a.BaseRole))
	return slices.Contains(above, normalizeRole(roleType)) || slices.Contains(above, normalizeRole(baseRoleType))
}
