package approvalchain

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CheckNamedApprovers checks the people a chain document names (a stage's
// approver, or whom it escalates to) after Normalize: each must be an active
// member of the caller's company who holds a role that decides approval
// requests (CheckNamedApprover). A chain naming someone who left, an id that
// never was a user of the company, or a cashier who has no right to decide,
// would route requests to nobody. It also refuses a chain saved outside a
// company (checkChainCompany) and an active chain with a stage asking for more
// approvals than people can give (checkStageCapacity). It reads through q.
func CheckNamedApprovers(ctx context.Context, q rowQuerier, doc map[string]any) error {
	if err := checkChainCompany(ctx); err != nil {
		return err
	}
	var stages []Stage
	if err := decodeJSON(doc["stages"], &stages); err != nil {
		return apperr.Validation("the stages of the chain could not be read")
	}
	for i, stage := range stages {
		named := []Approver{stage.Approver}
		if stage.EscalateTo != nil {
			named = append(named, *stage.EscalateTo)
		}
		for _, approver := range named {
			if approver.Type != ApproverUser {
				continue
			}
			problem, err := CheckNamedApprover(ctx, q, approver.UserID)
			if err != nil {
				return err
			}
			if problem != "" {
				return apperr.Validation(fmt.Sprintf("stage %d (%s) names a person who %s: choose someone else, or a role", i+1, stage.Name, problem))
			}
		}
	}
	return checkStageCapacity(ctx, q, doc, stages)
}

// Why a person cannot be named as an approver (CheckNamedApprover).
const (
	NotAMember    = "is not an active member of this company"
	CannotApprove = "cannot approve requests (their role is not company admin, manager, supervisor, or a role based on one of them)"
)

// CheckNamedApprover says why userID cannot be the approver a chain stage or
// a workflow's "Request approval" step names, "" when they can. The person
// must be an active member of the caller's company, and hold a role that
// decides approval requests: the same roles a stage may name (ApproverRoles),
// a custom role based on one, or a role above them. Deciding is a right of
// those roles; a request naming anyone else would wait for a person the
// Approvals inbox refuses. It reads through q (a transaction or a pool).
func CheckNamedApprover(ctx context.Context, q rowQuerier, userID string) (string, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return NotAMember, nil
	}
	member, err := IsActiveMember(ctx, q, userID)
	if err != nil {
		return "", err
	}
	if !member {
		return NotAMember, nil
	}
	scope := tenant.FromContext(ctx)
	rows, err := q.Query(ctx, approverAssignmentsQuery+`
  AND ur.member_id::text = $3`, scope.TenantID, scope.CompanyID, userID)
	if err != nil {
		return "", fmt.Errorf("look up the roles of a named approver: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, roleType, roleID string
		if err := rows.Scan(&id, &roleType, &roleID); err != nil {
			return "", fmt.Errorf("look up the roles of a named approver: %w", err)
		}
		// The supervisor is the lowest role that decides; RoleSatisfies also
		// accepts every role above it. A custom role is held through an
		// assignment that carries its base role type.
		if RoleSatisfies(RoleSupervisor, roleType) {
			return "", nil
		}
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("look up the roles of a named approver: %w", err)
	}
	return CannotApprove, nil
}

// ---- who holds the approver roles --------------------------------------------

// rowQuerier runs a query in the caller's transaction or on a pool.
type rowQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// roleCountsToday keeps the role assignments that give access now, of accounts
// that may be used: the ones sign-in accepts. Somebody whose access stopped or
// has not begun approves nothing, and hands nothing to a stand-in.
var roleCountsToday = `
  ur.deleted_at IS NULL AND ur.is_active IS TRUE
  AND lower(btrim(coalesce(ur.status, ''))) IN ('', 'active')
  AND (ur.valid_from IS NULL OR ur.valid_from <= now())
  AND (ur.expires_at IS NULL OR ur.expires_at > now())
  AND u.deleted_at IS NULL
  AND ` + identity.UsableAccountSQL("u")

// approverAssignmentsQuery lists the active role assignments of the active
// users of the caller's company (and the tenant-wide ones): the user, the
// base role type of the assignment and the custom role it carries, if any.
var approverAssignmentsQuery = `
SELECT DISTINCT ur.member_id::text, lower(coalesce(ur.role_type, '')), coalesce(ur.role_id::text, '')
FROM user_roles ur
JOIN workspace_members u ON u.id = ur.member_id
WHERE ur.tenant_id = $1::uuid
  AND (ur.company_id = $2 OR ur.company_id IS NULL OR ur.company_id = '')
  AND ` + roleCountsToday

// customRoleBasesQuery reads the base role of the custom roles among a list
// of approver tokens: roles of the caller's tenant (or built-in ones).
const customRoleBasesQuery = `
SELECT id::text, lower(coalesce(nullif(base_role_type, ''), role_code, ''))
FROM roles
WHERE id::text = ANY($1) AND deleted_at IS NULL
  AND (tenant_id IS NULL OR tenant_id::text = $2)`

// activeMembersQuery keeps, of a list of user ids, the active users who hold
// an active role in the caller's company (or a tenant-wide one).
var activeMembersQuery = `
SELECT DISTINCT u.id::text
FROM workspace_members u
JOIN user_roles ur ON ur.member_id = u.id
WHERE u.id::text = ANY($3)
  AND u.tenant_id = $1::uuid
  AND ur.tenant_id = $1::uuid
  AND (ur.company_id = $2 OR ur.company_id IS NULL OR ur.company_id = '')
  AND ` + roleCountsToday

// activeMembers returns the users among ids who can still decide in the
// caller's company: a user named as an approver who has since left the
// company (deactivated, deleted, or without a role in it) decides nothing, is
// told nothing, and does not count as "someone else can decide".
func activeMembers(ctx context.Context, q rowQuerier, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	scope := tenant.FromContext(ctx)
	rows, err := q.Query(ctx, activeMembersQuery, scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		return nil, fmt.Errorf("look up named approvers: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("look up named approvers: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// IsActiveMember reports whether userID is an active user holding an active
// role in the caller's company (or a tenant-wide one): someone a chain stage
// or a workflow's "Request approval" step may name as its approver. It reads
// through q (a transaction or a pool).
func IsActiveMember(ctx context.Context, q rowQuerier, userID string) (bool, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return false, nil
	}
	members, err := activeMembers(ctx, q, []string{userID})
	return len(members) > 0, err
}

// splitApproverTokens separates required_approvers tokens into the named
// users and the roles.
func splitApproverTokens(tokens []string) (users, roles []string) {
	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if id, ok := strings.CutPrefix(token, "user:"); ok {
			if id = strings.TrimSpace(id); id != "" {
				users = append(users, id)
			}
		} else if token != "" {
			roles = append(roles, token)
		}
	}
	return users, roles
}

// resolveRoleTokens turns role tokens into approvers: a token that is the id
// of a custom role carries the role's base; any other token is a role name.
func resolveRoleTokens(ctx context.Context, q rowQuerier, tokens []string) ([]Approver, error) {
	bases := map[string]string{}
	if len(tokens) > 0 {
		rows, err := q.Query(ctx, customRoleBasesQuery, tokens, tenant.FromContext(ctx).TenantID)
		if err != nil {
			return nil, fmt.Errorf("look up approver roles: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id, base string
			if err := rows.Scan(&id, &base); err != nil {
				return nil, fmt.Errorf("look up approver roles: %w", err)
			}
			bases[id] = base
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("look up approver roles: %w", err)
		}
	}
	out := make([]Approver, 0, len(tokens))
	for _, token := range tokens {
		out = append(out, Approver{Type: ApproverRole, Role: token, BaseRole: bases[token]})
	}
	return out, nil
}

func anyDecidedBy(required []Approver, roleType, roleID string) bool {
	for _, approver := range required {
		if approver.decidedBy(roleType, "", roleID) {
			return true
		}
	}
	return false
}

// UsersWhoMayDecide resolves required_approvers tokens ("user:<id>", a role
// name, or a custom role id) to the active users of the caller's company who
// may decide, without the excluded users (the requesters). It reads the
// company's role assignments through q.
func UsersWhoMayDecide(ctx context.Context, q rowQuerier, tokens, exclude []string) ([]string, error) {
	var out []string
	add := func(id string) {
		if id != "" && !slices.Contains(exclude, id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	users, roles := splitApproverTokens(tokens)
	named, err := activeMembers(ctx, q, users)
	if err != nil {
		return nil, err
	}
	for _, id := range named {
		add(id)
	}
	if len(roles) == 0 {
		return out, nil
	}
	required, err := resolveRoleTokens(ctx, q, roles)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	rows, err := q.Query(ctx, approverAssignmentsQuery, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, fmt.Errorf("look up approvers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var userID, roleType, roleID string
		if err := rows.Scan(&userID, &roleType, &roleID); err != nil {
			return nil, fmt.Errorf("look up approvers: %w", err)
		}
		if anyDecidedBy(required, roleType, roleID) {
			add(userID)
		}
	}
	return out, rows.Err()
}

func txQuerier(ctx context.Context, what string) (rowQuerier, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil, fmt.Errorf("%s: no transaction", what)
	}
	return tx, nil
}

// OtherApproverExists reports whether a user other than the requesters can
// decide a request waiting for approvers (required_approvers tokens: role
// names, custom role ids, or "user:<id>"). A named user counts only while
// they are an active member of the company. It reads the company's users and
// role assignments in ctx's transaction.
func OtherApproverExists(ctx context.Context, approvers []string, requesterIDs []string) (bool, error) {
	users, roles := splitApproverTokens(approvers)
	others := slices.DeleteFunc(users, func(id string) bool { return slices.Contains(requesterIDs, id) })
	if len(others) == 0 && len(roles) == 0 {
		return false, nil
	}
	q, err := txQuerier(ctx, "look up approvers")
	if err != nil {
		return false, err
	}
	holders, err := UsersWhoMayDecide(ctx, q, approvers, requesterIDs)
	return len(holders) > 0, err
}

// UserSatisfiesRole reports whether userID holds, in the caller's company (or
// tenant-wide), a role that may decide what required decides. It reads the
// role assignments in ctx's transaction.
func UserSatisfiesRole(ctx context.Context, userID, required string) (bool, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return false, nil
	}
	q, err := txQuerier(ctx, "look up approver roles")
	if err != nil {
		return false, err
	}
	requirements, err := resolveRoleTokens(ctx, q, []string{required})
	if err != nil {
		return false, err
	}
	scope := tenant.FromContext(ctx)
	rows, err := q.Query(ctx, approverAssignmentsQuery+`
  AND ur.member_id::text = $3`, scope.TenantID, scope.CompanyID, userID)
	if err != nil {
		return false, fmt.Errorf("look up approver roles: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, roleType, roleID string
		if err := rows.Scan(&id, &roleType, &roleID); err != nil {
			return false, fmt.Errorf("look up approver roles: %w", err)
		}
		if anyDecidedBy(requirements, roleType, roleID) {
			return true, nil
		}
	}
	return false, rows.Err()
}
