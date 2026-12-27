package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The people a comment may mention and a task be assigned to are the members
// of the caller's company: active, non-service users of the tenant who hold an
// effective role there (or a tenant-wide one), other than a customer's portal
// role. The comment composer and the task assignee picker find them here, so
// someone who may post comments or assign tasks does not need users:view to
// pick a teammate, and the comment save accepts exactly the people this
// lookup offers.
//
// A member is an id and a name: their account's full name. An email is
// returned only to a caller who may already read it (users:view); for anyone
// else a member with no name is left out, so an address never stands in for
// a name.

const (
	defaultMemberResults = 8
	maxMemberResults     = 20
	maxMemberQueryRunes  = 100
	maxMemberIDs         = maxCommentMentions
)

// Member is one person the caller may mention or assign.
type Member struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

// MemberLookupRequest searches by name (q: case-insensitive, anywhere in the
// name, matches at its start first) or reads the members among ids.
type MemberLookupRequest struct {
	Query string   `json:"q"`
	Limit int      `json:"limit"`
	IDs   []string `json:"ids"`
}

// MemberLookupResult is the members found, by name.
type MemberLookupResult struct {
	Items []Member `json:"items"`
}

// memberQuerier runs the member reads (db.Pool satisfies it).
type memberQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// mentionMembers is the part of the directory the comment save checks
// mentions against.
type mentionMembers interface {
	Members(ctx context.Context, ids []string) (map[string]Member, error)
}

// taskAssignees is the part of the directory the task save checks an
// assignee against: the active members among ids, by id, with their full name.
type taskAssignees interface {
	AssigneeNames(ctx context.Context, ids []string) (map[string]string, error)
}

// MemberDirectory reads the members of the caller's company.
type MemberDirectory struct {
	db    memberQuerier
	authz plugincaps.AuthorizationPort
}

// NewMemberDirectory reads through the read pool (the primary when there is
// no replica).
func NewMemberDirectory(deps pluginkit.ServiceDeps) *MemberDirectory {
	var q memberQuerier
	switch {
	case deps.ReadPool != nil:
		q = deps.ReadPool
	case deps.DB != nil:
		q = deps.DB
	}
	return newMemberDirectory(q, pluginkit.AuthorizationFromRegistry(deps.Registry))
}

func newMemberDirectory(q memberQuerier, authz plugincaps.AuthorizationPort) *MemberDirectory {
	return &MemberDirectory{db: q, authz: authz}
}

// memberFrom limits users to the members of the company: $1 the tenant, $2
// the company, $3 whether the caller may read emails (if not, members without
// a name are left out).
const memberFrom = `
FROM workspace_members u
WHERE u.tenant_id = $1::uuid
  AND u.deleted_at IS NULL
  AND COALESCE(u.is_active, TRUE)
  AND LOWER(COALESCE(NULLIF(BTRIM(u.status), ''), 'active')) = 'active'
  AND NOT COALESCE(u.is_service, FALSE)
  AND ($3::boolean OR BTRIM(COALESCE(u.full_name, '')) <> '')
  AND EXISTS (
    SELECT 1 FROM user_roles ur
    WHERE ur.member_id = u.id
      AND ur.tenant_id = u.tenant_id
      AND (ur.company_id = $2 OR ur.company_id IS NULL OR ur.company_id = '')
      AND ur.deleted_at IS NULL
      AND ur.is_active IS TRUE
      AND (ur.status IS NULL OR BTRIM(ur.status) = '' OR LOWER(BTRIM(ur.status)) = 'active')
      AND (ur.valid_from IS NULL OR ur.valid_from <= NOW())
      AND (ur.expires_at IS NULL OR ur.expires_at > NOW())
      AND LOWER(COALESCE(ur.role_type, '')) <> 'customer'
  )`

const (
	memberColumns = `SELECT u.id::text, COALESCE(u.full_name, ''), COALESCE(u.email, '')`
	memberLabel   = `COALESCE(NULLIF(BTRIM(u.full_name), ''), BTRIM(u.email))`
)

// searchMembersQuery: $4 matches anywhere in the name (or, for a caller who
// may read it, the email), $5 at its start, $6 caps the rows.
const searchMembersQuery = memberColumns + memberFrom + `
  AND (` + memberLabel + ` ILIKE $4 OR ($3::boolean AND u.email ILIKE $4))
ORDER BY ` + memberLabel + ` ILIKE $5 DESC, LOWER(` + memberLabel + `), u.id
LIMIT $6`

// membersByIDQuery: $4 the ids, compared as text so that one that is not a
// uuid matches nobody instead of failing the read.
const membersByIDQuery = memberColumns + memberFrom + `
  AND u.id::text = ANY($4::text[])
ORDER BY LOWER(` + memberLabel + `), u.id`

// assigneesQuery: $4 the ids. Every member counts, named or not ($3 is
// true): it decides who may hold a task, not what the caller may read.
const assigneesQuery = `SELECT u.id::text, BTRIM(COALESCE(u.full_name, ''))` + memberFrom + `
  AND u.id::text = ANY($4::text[])`

// Lookup answers the function call: the members among ids, else the ones
// whose name matches q.
func (d *MemberDirectory) Lookup(ctx context.Context, req MemberLookupRequest) (MemberLookupResult, error) {
	var (
		items []Member
		err   error
	)
	if len(req.IDs) > 0 {
		if len(req.IDs) > maxMemberIDs {
			return MemberLookupResult{}, apperr.Validation(fmt.Sprintf("look up at most %d people at a time", maxMemberIDs))
		}
		items, err = d.read(ctx, membersByIDQuery, cleanIDs(req.IDs))
	} else {
		items, err = d.search(ctx, req.Query, req.Limit)
	}
	if err != nil {
		return MemberLookupResult{}, err
	}
	if items == nil {
		items = []Member{}
	}
	return MemberLookupResult{Items: items}, nil
}

// Members are the members among ids, by id: the people a comment may
// mention.
func (d *MemberDirectory) Members(ctx context.Context, ids []string) (map[string]Member, error) {
	out := map[string]Member{}
	ids = cleanIDs(ids)
	if len(ids) == 0 {
		return out, nil
	}
	items, err := d.read(ctx, membersByIDQuery, ids)
	if err != nil {
		return nil, err
	}
	for _, m := range items {
		out[m.ID] = m
	}
	return out, nil
}

// AssigneeNames are the members among ids who may hold a task, by id, with
// their full name ("" when the account has none).
func (d *MemberDirectory) AssigneeNames(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	ids = cleanIDs(ids)
	if len(ids) == 0 {
		return out, nil
	}
	scope := tenant.FromContext(ctx)
	tenantID, companyID := strings.TrimSpace(scope.TenantID), strings.TrimSpace(scope.CompanyID)
	if tenantID == "" || companyID == "" || scope.IsCustomer() {
		return out, nil
	}
	if d == nil || d.db == nil {
		return nil, apperr.ServiceUnavailable("the list of people is not available right now; try again in a moment")
	}
	rows, err := d.db.Query(ctx, assigneesQuery, tenantID, companyID, true, ids)
	if err != nil {
		return nil, fmt.Errorf("look up task assignees: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("look up task assignees: %w", err)
		}
		out[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("look up task assignees: %w", err)
	}
	return out, nil
}

func (d *MemberDirectory) search(ctx context.Context, query string, limit int) ([]Member, error) {
	query = strings.Join(strings.Fields(query), " ")
	if utf8.RuneCountInString(query) > maxMemberQueryRunes {
		query = string([]rune(query)[:maxMemberQueryRunes])
	}
	if limit <= 0 {
		limit = defaultMemberResults
	}
	limit = min(limit, maxMemberResults)
	escaped := likeEscaper.Replace(query)
	return d.read(ctx, searchMembersQuery, "%"+escaped+"%", escaped+"%", limit)
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// read runs a member query in the caller's tenant and company; args follow
// the three the scope fills in.
func (d *MemberDirectory) read(ctx context.Context, query string, args ...any) ([]Member, error) {
	scope := tenant.FromContext(ctx)
	tenantID, companyID := strings.TrimSpace(scope.TenantID), strings.TrimSpace(scope.CompanyID)
	if tenantID == "" || companyID == "" || scope.IsCustomer() {
		return nil, nil
	}
	if d == nil || d.db == nil {
		return nil, apperr.ServiceUnavailable("the list of people is not available right now; try again in a moment")
	}
	emails := d.mayReadEmails(ctx)
	rows, err := d.db.Query(ctx, query, append([]any{tenantID, companyID, emails}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("look up company members: %w", err)
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var id, fullName, email string
		if err := rows.Scan(&id, &fullName, &email); err != nil {
			return nil, fmt.Errorf("look up company members: %w", err)
		}
		if m, ok := rowMember(id, fullName, email, emails); ok {
			out = append(out, m)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("look up company members: %w", err)
	}
	return out, nil
}

// mayReadEmails reports whether the caller may read the user directory
// (users:view), and with it people's email addresses.
func (d *MemberDirectory) mayReadEmails(ctx context.Context) bool {
	return d.authz != nil && d.authz.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "user", plugincaps.ActionView) == nil
}

// rowMember is the member a row describes: named by their full name, else,
// for a caller who may read emails, their email.
func rowMember(id, fullName, email string, emails bool) (Member, bool) {
	id = strings.TrimSpace(id)
	name := strings.Join(strings.Fields(fullName), " ")
	email = strings.TrimSpace(email)
	if !emails {
		email = ""
	}
	if name == "" {
		name = email
	}
	if id == "" || name == "" {
		return Member{}, false
	}
	if email == name {
		email = ""
	}
	return Member{ID: id, Name: name, Email: email}, true
}

// cleanIDs is ids trimmed, without blanks or repeats.
func cleanIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
