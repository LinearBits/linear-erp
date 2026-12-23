// Package duties keeps apart what one person should not do alone: the pairs of
// permissions a company does not want in one pair of hands, who holds them, and
// the reviews of who has access that somebody signed off.
package duties

import (
	"context"
	"slices"
	"strings"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	ModeWarn = "warn"
	ModeOff  = "off"

	maxReason   = 200
	maxOwnPairs = 100
)

// Pair is two permissions one person should not hold together. It only warns:
// a shop with two people cannot always keep them apart, and should know it.
type Pair struct {
	// First and Second are permissions as "resource:action", in that order.
	First  string `json:"first"`
	Second string `json:"second"`
	Reason string `json:"reason"`
	// Mode is warn or off.
	Mode string `json:"mode"`
	// Starting marks a pair every company starts with: it can be switched off,
	// not removed.
	Starting bool `json:"starting"`
}

func (p Pair) key() string { return p.First + "+" + p.Second }

func starting(a, b, reason string) Pair {
	if a > b {
		a, b = b, a
	}
	return Pair{First: a, Second: b, Reason: reason, Mode: ModeWarn, Starting: true}
}

// startingPairs are the pairs auditors ask about first.
var startingPairs = []Pair{
	starting("vendor:create", "payment:create", "Could add a supplier that does not exist and pay it."),
	starting("invoice:create", "payment:create", "Could enter a bill and pay it with nobody else looking."),
	starting("purchaseorder:create", "goodsreceipt:create", "Could order goods and say they arrived."),
	starting("purchaseorder:create", "purchaseorder:approve", "Could order goods and approve the order."),
	starting("expense:create", "expense:approve", "Could claim an expense and approve claims."),
	starting("payrollrun:create", "payrollrun:approve", "Could prepare the payroll and approve it."),
	starting("employeecompensation:edit", "payrollrun:create", "Could raise somebody's pay and pay it."),
	starting("journalentry:create", "journalentry:approve", "Could write into the books and approve it."),
	starting("stockcount:create", "stockcount:approve", "Could hide missing stock in a count and approve it."),
	starting("accesscontrol:manage", "payment:create", "Could give people access and move money."),
}

// permissionKey reads "resource:action", or says what is wrong with it.
func permissionKey(raw string) (string, error) {
	resource, action, ok := strings.Cut(strings.TrimSpace(raw), ":")
	resource, action = platformauth.NormalizeResource(resource), string(platformauth.NormalizeAction(action))
	if !ok || resource == "" || resource == "*" || action == "" || action == "*" || len(resource)+len(action) > 120 {
		return "", apperr.Validation("choose the area and the action of both permissions")
	}
	if !platformauth.KnownResource(resource) {
		return "", apperr.Validation("no role can hold " + resource + ", so a pair with it would never warn")
	}
	return resource + ":" + action, nil
}

func newPair(first, second string) (Pair, error) {
	a, err := permissionKey(first)
	if err != nil {
		return Pair{}, err
	}
	b, err := permissionKey(second)
	if err != nil {
		return Pair{}, err
	}
	if a == b {
		return Pair{}, apperr.Validation("choose two different permissions")
	}
	if a > b {
		a, b = b, a
	}
	return Pair{First: a, Second: b}, nil
}

// withStored puts a company's own word over the starting pairs: which of them
// it switched off, and the ones it added.
func withStored(stored []Pair) []Pair {
	out := slices.Clone(startingPairs)
	for _, own := range stored {
		if i := slices.IndexFunc(out, func(p Pair) bool { return p.key() == own.key() }); i >= 0 {
			out[i].Mode = own.Mode
			continue
		}
		own.Starting = false
		out = append(out, own)
	}
	return out
}

// Allowed is what one person's roles let them do, by resource and action.
type Allowed map[string]map[string]bool

func (a Allowed) may(permission string) bool {
	resource, action, _ := strings.Cut(permission, ":")
	return platformauth.PermissionsAllow(a, resource, platformauth.Action(action))
}

// heldBy are the pairs that warn and that allowed holds both halves of.
func heldBy(pairs []Pair, allowed Allowed) []Pair {
	out := []Pair{}
	for _, p := range pairs {
		if p.Mode == ModeWarn && allowed.may(p.First) && allowed.may(p.Second) {
			out = append(out, p)
		}
	}
	return out
}

// everything reports whether the roles hold every permission there is: an
// administrator holds every pair, by what an administrator is.
func everything(grants []tenant.RoleGrant) bool {
	return slices.ContainsFunc(grants, func(g tenant.RoleGrant) bool {
		return g.RoleID == "" && (tenant.IsTenantAdminRole(g.Role) || strings.EqualFold(g.Role, "company_admin") || tenant.IsPlatformAdminRole(g.Role))
	})
}

// allowedBy is what grants allow together, in the caller's workspace.
func allowedBy(ctx context.Context, grants []tenant.RoleGrant) Allowed {
	if len(grants) == 0 {
		return Allowed{}
	}
	maps := make([]map[string]map[string]bool, len(grants))
	for i, g := range grants {
		maps[i] = platformauth.ListEffectivePermissions(ctx, g.Role, g.RoleID, g.BaseRoleType)
	}
	return platformauth.AddPermissions(ctx, grants, maps)
}
