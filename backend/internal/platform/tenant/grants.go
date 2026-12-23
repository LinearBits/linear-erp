package tenant

import (
	"slices"
	"strings"
)

// RoleGrant is one role a person holds. A person may hold several at once in
// a company; each is judged by its own permissions, limits and record access,
// and what the person may do is what any one of them allows.
type RoleGrant struct {
	Role         string `json:"r"`
	RoleID       string `json:"rid,omitempty"`
	BaseRoleType string `json:"b,omitempty"`
	// CompanyID is the company the role was given in; empty for a role that
	// covers every company of the workspace.
	CompanyID string `json:"c,omitempty"`
	// WarehouseIDs limits the role to these branches; empty means every branch
	// of the company.
	WarehouseIDs []string `json:"w,omitempty"`
}

// Base is the built-in role the grant's limits and rank follow.
func (g RoleGrant) Base() string {
	if base := strings.TrimSpace(g.BaseRoleType); base != "" {
		return base
	}
	return strings.TrimSpace(g.Role)
}

// Same reports whether two grants give the same access.
func (g RoleGrant) Same(other RoleGrant) bool { return g.key() == other.key() }

func (g RoleGrant) key() string {
	return strings.Join([]string{
		strings.ToLower(strings.TrimSpace(g.Role)), strings.TrimSpace(g.RoleID),
		strings.ToLower(strings.TrimSpace(g.BaseRoleType)), strings.TrimSpace(g.CompanyID),
		strings.Join(g.WarehouseIDs, ","),
	}, ":")
}

// GrantsKey fingerprints a set of grants: two people with the same key have
// the same access, and a token whose key changed carries stale roles.
func GrantsKey(grants []RoleGrant) string {
	keys := make([]string, len(grants))
	for i, g := range grants {
		keys[i] = g.key()
	}
	slices.Sort(keys)
	return strings.Join(keys, "|")
}

// CloneGrants copies grants and their branch lists.
func CloneGrants(grants []RoleGrant) []RoleGrant {
	if grants == nil {
		return nil
	}
	out := make([]RoleGrant, len(grants))
	for i, g := range grants {
		g.WarehouseIDs = slices.Clone(g.WarehouseIDs)
		out[i] = g
	}
	return out
}

// GrantsIn returns the main role followed by the others that apply in
// companyID. A role given in another company is left out, whatever put it in
// the list. A portal customer's role reaches the customer's own records and is
// never combined with a staff role.
func GrantsIn(main RoleGrant, others []RoleGrant, companyID string) []RoleGrant {
	if strings.TrimSpace(main.Role) == "" {
		return nil
	}
	out := make([]RoleGrant, 1, 1+len(others))
	out[0] = main
	if !combinable(main) {
		return out
	}
	companyID = strings.TrimSpace(companyID)
	for _, g := range others {
		if !combinable(g) {
			continue
		}
		if g.CompanyID != "" && g.CompanyID != companyID {
			continue
		}
		out = append(out, g)
	}
	return out
}

// combinable reports whether a role adds up with others: the staff roles do.
// A customer sees records by customer link, an API key acts by its scopes, a
// till session by its tier, and setup_admin and platform_admin stand alone.
func combinable(g RoleGrant) bool {
	for _, role := range []string{g.Role, g.BaseRoleType} {
		switch r := strings.ToLower(strings.TrimSpace(role)); r {
		case "customer", "api_key", "setup_admin", "platform_admin":
			return false
		default:
			if strings.HasPrefix(r, "pos_") {
				return false
			}
		}
	}
	return strings.TrimSpace(g.Role) != ""
}

// HeldRoles is what a caller holds beyond the one role a Scope names: the
// branches that role is limited to and the further roles.
type HeldRoles struct {
	WarehouseIDs []string
	Others       []RoleGrant
	// Person are the roles of the person behind a till session, which works by
	// a built-in till role. They give nothing here, but what one of them never
	// allows stays refused and what they hide stays hidden.
	Person []RoleGrant
}

// Held returns the caller's further roles for a Scope, nil when there are
// none and the main role is not limited to branches.
func Held(warehouseIDs []string, others []RoleGrant) *HeldRoles {
	if len(warehouseIDs) == 0 && len(others) == 0 {
		return nil
	}
	return &HeldRoles{WarehouseIDs: warehouseIDs, Others: others}
}

// Behind returns the scope of a till session held to the rules of the roles of
// the person who signed in.
func (s Scope) Behind(person []RoleGrant) Scope {
	if len(person) == 0 {
		return s
	}
	held := HeldRoles{}
	if s.Held != nil {
		held = *s.Held
	}
	held.Person = person
	s.Held = &held
	return s
}

// PersonScope is the scope of the person behind a till session under their own
// roles, false for any other caller and for a workspace administrator, who is
// held to no rule of a role.
func (s Scope) PersonScope() (Scope, bool) {
	if s.Held == nil || len(s.Held.Person) == 0 {
		return s, false
	}
	person := s.Held.Person
	if slices.ContainsFunc(person, func(g RoleGrant) bool { return IsTenantAdminRole(g.Role) }) {
		return s, false
	}
	main := person[0]
	s.Role, s.RoleID, s.BaseRoleType = main.Role, main.RoleID, main.BaseRoleType
	s.Held = Held(main.WarehouseIDs, person[1:])
	return s, true
}

// MainGrant is the scope's strongest role on its own.
func (s Scope) MainGrant() RoleGrant {
	g := RoleGrant{Role: s.Role, RoleID: s.RoleID, BaseRoleType: s.BaseRoleType}
	if s.Held != nil {
		g.WarehouseIDs = s.Held.WarehouseIDs
	}
	return g
}

// OtherGrants are the roles held beyond the main one, before the ones of
// another company are left out (see Grants).
func (s Scope) OtherGrants() []RoleGrant {
	if s.Held == nil {
		return nil
	}
	return s.Held.Others
}

// Grants are the roles the caller holds in the scope's company, strongest
// first. Nil for a caller with no role.
func (s Scope) Grants() []RoleGrant {
	return GrantsIn(s.MainGrant(), s.OtherGrants(), s.CompanyID)
}

// HasRole reports whether any role the caller holds, or its base, matches.
func (s Scope) HasRole(match func(role string) bool) bool {
	for _, g := range s.Grants() {
		if match(strings.TrimSpace(g.Role)) || (g.BaseRoleType != "" && match(strings.TrimSpace(g.BaseRoleType))) {
			return true
		}
	}
	return false
}

// RoleNames are the roles the caller holds in the scope's company and the
// built-in roles they are based on, strongest first.
func (s Scope) RoleNames() []string {
	var names []string
	for _, g := range s.Grants() {
		names = append(names, strings.TrimSpace(g.Role))
		if base := strings.TrimSpace(g.BaseRoleType); base != "" {
			names = append(names, base)
		}
	}
	return names
}

// WithRole returns the scope acting under one built-in role only.
func (s Scope) WithRole(role string) Scope {
	s.Role, s.RoleID, s.BaseRoleType = role, "", ""
	s.Held = nil
	return s
}
