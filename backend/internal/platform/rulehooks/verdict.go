package rulehooks

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// What a rule on a hook can answer. A column of any other name is an answer
// nobody reads, so a rule that has one is not published.
const (
	// OutputAllowed lets the change through or refuses it. Without it, or when
	// no row of the rule matches, the rule has no objection.
	OutputAllowed = "allowed"
	// OutputMessage is what the person reads when the change is refused.
	OutputMessage = "message"
	// OutputRole names the roles the change needs, separated by commas.
	OutputRole = "require_role"
	// OutputSet starts the name of an answer that fills in a field:
	// set.priority.
	OutputSet = "set."
)

// Verdict is what a rule answered about a change that may go ahead.
type Verdict struct {
	// Set holds the fields the rule fills in.
	Set map[string]any
}

// answer is a rule's output as read, before anyone is held to it.
type answer struct {
	allowed bool
	message string
	roles   []string
	set     map[string]any
}

// Answer is the part of a rule's output that is an answer. A step that passes
// its input on ends in an output that holds the whole record as well.
func Answer(output map[string]any) map[string]any {
	out := map[string]any{}
	for _, name := range []string{OutputAllowed, OutputMessage, OutputRole, strings.TrimSuffix(OutputSet, ".")} {
		if value, ok := output[name]; ok && value != nil {
			out[name] = value
		}
	}
	return out
}

// Filled are the fields an answer fills in.
func Filled(answer map[string]any) map[string]any {
	set, _ := answer[strings.TrimSuffix(OutputSet, ".")].(map[string]any)
	return set
}

// RolesOf are the roles an answer asks for, as people write them.
func RolesOf(output map[string]any) []string {
	roles, _ := names(output[OutputRole])
	for i, role := range roles {
		roles[i] = strings.ReplaceAll(role, "_", " ")
	}
	return roles
}

// Weigh is what a rule's output means for the caller of ctx: the fields it
// fills in, or the refusal the caller reads.
func Weigh(ctx context.Context, rule Rule, output map[string]any) (Verdict, error) {
	given, err := readAnswer(output)
	if err != nil {
		return Verdict{}, failed(rule, err)
	}
	return given.hold(ctx, rule)
}

func readAnswer(output map[string]any) (answer, error) {
	out := answer{allowed: true, message: text(output[OutputMessage])}
	if raw, ok := output[OutputAllowed]; ok && raw != nil {
		allowed, ok := yesNo(raw)
		if !ok {
			return out, fmt.Errorf("its answer for %q is %v, which is neither yes nor no", OutputAllowed, raw)
		}
		out.allowed = allowed
	}
	roles, ok := names(output[OutputRole])
	if !ok {
		return out, fmt.Errorf("its answer for %q is %v, which names no role", OutputRole, output[OutputRole])
	}
	out.roles = roles
	out.set = known(Filled(output))
	return out, nil
}

// known is set without the values the rule could not work out: a calculation
// on a field that is empty gives nothing, and must not empty another one.
func known(set map[string]any) map[string]any {
	var out map[string]any
	for name, value := range set {
		if inside, ok := value.(map[string]any); ok {
			if inside = known(inside); inside == nil {
				continue
			}
			value = inside
		}
		if value == nil {
			continue
		}
		if out == nil {
			out = make(map[string]any, len(set))
		}
		out[name] = value
	}
	return out
}

func yesNo(raw any) (value, ok bool) {
	switch v := raw.(type) {
	case bool:
		return v, true
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "yes", "true", "allow", "allowed":
			return true, true
		case "no", "false", "refuse", "refused":
			return false, true
		}
	}
	return false, false
}

func text(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// names reads a list of roles, none for an empty answer. It is false for an
// answer that is no list of names: a change that needs a role must not pass
// because the rule says it in a way nobody understands.
func names(v any) (roles []string, ok bool) {
	var raw []string
	switch v := v.(type) {
	case nil:
	case string:
		raw = strings.Split(v, ",")
	case []any:
		for _, item := range v {
			name, is := item.(string)
			if !is && item != nil {
				return nil, false
			}
			raw = append(raw, name)
		}
	default:
		return nil, false
	}
	for _, name := range raw {
		if name = roleKey(name); name != "" && !slices.Contains(roles, name) {
			roles = append(roles, name)
		}
	}
	return roles, true
}

// roleKey is a role's name in the one spelling roles are compared in: a rule
// may say "Store manager" for store_manager.
func roleKey(name string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), " ", "_")
}

// hold turns an answer into the verdict of a change that may go ahead, or into
// the refusal the caller reads.
func (a answer) hold(ctx context.Context, rule Rule) (Verdict, error) {
	if !a.allowed {
		message := a.message
		if message == "" {
			message = fmt.Sprintf("Your company's rule %q does not allow this.", rule.Title)
		}
		return Verdict{}, refusal(rule, message)
	}
	if len(a.roles) > 0 && !holdsRole(ctx, a.roles) {
		message := a.message
		if message == "" {
			message = fmt.Sprintf("Your company's rule %q asks for the role %s here.", rule.Title, roleList(a.roles))
		}
		return Verdict{}, refusal(rule, message)
	}
	return Verdict{Set: a.set}, nil
}

func roleList(roles []string) string {
	named := make([]string, len(roles))
	for i, role := range roles {
		named[i] = strings.ReplaceAll(role, "_", " ")
	}
	if len(named) < 2 {
		return strings.Join(named, "")
	}
	return strings.Join(named[:len(named)-1], ", ") + " or " + named[len(named)-1]
}

// holdsRole reports whether the caller holds one of roles. Work of the server
// itself has nobody to ask; a workspace administrator may do what any role may.
// A customer on a public page is not signed in either, but holds no role.
func holdsRole(ctx context.Context, roles []string) bool {
	scope := tenant.FromContext(ctx)
	if unattended(scope) {
		return via(ctx, scope) != ViaOnline
	}
	held := callerRoles(scope)
	return slices.ContainsFunc(held, tenant.IsTenantAdminRole) ||
		slices.ContainsFunc(roles, func(role string) bool { return slices.Contains(held, role) })
}

// unattended reports work nobody signed in for: a job, a scheduled run.
func unattended(scope tenant.Scope) bool {
	user := strings.TrimSpace(scope.UserID)
	return user == "" || user == "system" || strings.EqualFold(scope.Role, "system")
}

// callerRoles are the roles of the caller and the built-in roles they are
// based on, in the spelling of roleKey. A till session counts by its own level
// and by the roles of the person who signed in.
func callerRoles(scope tenant.Scope) []string {
	named := scope.RoleNames()
	if scope.Held != nil {
		for _, person := range scope.Held.Person {
			named = append(named, person.Role, person.BaseRoleType)
		}
	}
	var out []string
	for _, name := range named {
		if key := roleKey(tenant.PolicyRole(name)); key != "" && !slices.Contains(out, key) {
			out = append(out, key)
		}
	}
	return out
}

// The details of an error that name the rule behind it: its key, and what the
// company calls it.
const (
	RefusedBy      = "rule"
	RefusedByTitle = "rule_title"
)

func details(rule Rule) map[string]any {
	return map[string]any{RefusedBy: rule.Key, RefusedByTitle: rule.Title}
}

func refusal(rule Rule, message string) error {
	return apperr.Domain(apperr.CodeValidation, message, http.StatusUnprocessableEntity).WithDetails(details(rule))
}

// failed is the answer to a change whose rule could not run. It is refused: a
// rule that is there to stop something must not let it through by breaking.
func failed(rule Rule, cause error) error {
	unavailable := apperr.ServiceUnavailable(fmt.Sprintf(
		"Your company's rule %q could not check this, so nothing was saved. Correct the rule or turn it off, then try again.", rule.Title))
	unavailable.Err = fmt.Errorf("rule %s: %w", rule.Key, cause)
	return unavailable.WithDetails(details(rule))
}

// unread is the answer to a change while nobody can tell which rules the
// company has.
func unread(cause error) error {
	unavailable := apperr.ServiceUnavailable("Your company's rules could not be read, so nothing was saved. Try again in a moment.")
	unavailable.Err = fmt.Errorf("read the live rules: %w", cause)
	return unavailable
}
