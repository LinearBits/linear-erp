package erpsecurity

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// MaxSessionHoursLimit is how long the host keeps a session: a longer limit
// would never apply.
const MaxSessionHoursLimit = 30 * 24

const soleOwnerCacheTTL = 10 * time.Second

// signInMethodNames are the ways the host signs people in, as a sentence reads
// them ("opens only with Google").
var signInMethodNames = []struct{ id, name string }{
	{"password", "an email and password"},
	{"google", "Google"},
	{"github", "GitHub"},
	{"phone", "a code sent to a phone"},
	{"wallet", "a crypto wallet"},
}

// SignInMethodIDs are the ids of every way of signing in, in display order.
func SignInMethodIDs() []string {
	ids := make([]string, len(signInMethodNames))
	for i, m := range signInMethodNames {
		ids[i] = m.id
	}
	return ids
}

// SignInMethodName is how a sentence names the method, or "" for an unknown one.
func SignInMethodName(id string) string {
	for _, m := range signInMethodNames {
		if m.id == id {
			return m.name
		}
	}
	return ""
}

// SignInRules say how the members of a workspace must have signed in to the
// host to open it. The zero value asks nothing.
type SignInRules struct {
	// Methods are the accepted ways of signing in; empty accepts all.
	Methods []string
	// MaxSessionHours is how long a sign-in counts; 0 is as long as the host's.
	MaxSessionHours int
}

func (r SignInRules) empty() bool { return len(r.Methods) == 0 && r.MaxSessionHours == 0 }

func (r SignInRules) auditFields() map[string]any {
	methods := make([]any, 0, len(r.Methods))
	for _, m := range r.Methods {
		methods = append(methods, m)
	}
	return map[string]any{"sign_in_methods": methods, "max_session_hours": r.MaxSessionHours}
}

// SignIn is how and when the person behind a request signed in to the host.
// Empty fields are unknown.
type SignIn struct {
	UserID string
	Method string
	At     time.Time
}

// UseHostSignIn makes the sign-in rules count: people sign in to a host that
// says how and when they did. methods lists the ways the host offers now; nil
// is all of them.
func (s *Store) UseHostSignIn(methods func() []string) {
	if methods == nil {
		methods = SignInMethodIDs
	}
	s.hostMethods.Store(&methods)
}

// OfferedSignInMethods are the ways the host lets people sign in now, in
// display order. The second result is false on a server where people sign in to
// the ERP itself: no sign-in rule applies there.
func (s *Store) OfferedSignInMethods() ([]string, bool) {
	if s == nil {
		return nil, false
	}
	offered := s.hostMethods.Load()
	if offered == nil {
		return nil, false
	}
	now := (*offered)()
	return slices.DeleteFunc(SignInMethodIDs(), func(id string) bool { return !slices.Contains(now, id) }), true
}

// CheckSignIn refuses a person whose sign-in the workspace does not accept, and
// otherwise says when their sign-in stops counting (zero: never here). It
// counts for people only: the caller leaves out API keys, tills and platform
// operators.
//
// The only owner a workspace has left always passes the method rule, and a rule
// none of whose methods the host still offers is not applied: either would
// leave a workspace nobody can open or repair. The time limit has no exception,
// because signing in again always satisfies it.
func (s *Store) CheckSignIn(ctx context.Context, tenantID string, in SignIn, now time.Time) (until time.Time, err error) {
	offered, applies := s.OfferedSignInMethods()
	if !applies || tenantID == "" {
		return time.Time{}, nil
	}
	expired, err := platformauth.HostSignInExpired(ctx, s.pool, in.UserID, tenantID, in.At)
	if err != nil {
		return time.Time{}, apperr.ServiceUnavailable("account status is unavailable")
	}
	if expired {
		return time.Time{}, apperr.ForbiddenWithCode(apperr.ErrCodeSignInTooOld,
			"Your account was reactivated. Sign in again to open this workspace.").
			WithDetails(map[string]any{"sign_in_again": "age"})
	}
	settings, err := s.Get(ctx, tenantID)
	if err != nil {
		return time.Time{}, apperr.ServiceUnavailable("tenant security settings are unavailable")
	}
	rules := settings.SignIn
	if rules.empty() {
		return time.Time{}, nil
	}
	if accepted := both(rules.Methods, offered); len(accepted) > 0 && !slices.Contains(accepted, in.Method) {
		sole, err := s.soleOwner(ctx, tenantID, in.UserID, now)
		if err != nil {
			return time.Time{}, apperr.ServiceUnavailable("tenant security settings are unavailable")
		}
		if !sole {
			return time.Time{}, methodRefused(accepted, in.Method)
		}
	}
	if rules.MaxSessionHours == 0 {
		return time.Time{}, nil
	}
	until = in.At.Add(time.Duration(rules.MaxSessionHours) * time.Hour)
	if in.At.IsZero() || !now.Before(until) {
		return time.Time{}, apperr.ForbiddenWithCode(apperr.ErrCodeSignInTooOld,
			"this workspace asks everyone to sign in again every "+hoursText(rules.MaxSessionHours)+". Sign in again to open it.").
			WithDetails(map[string]any{"sign_in_again": "age", "max_session_hours": rules.MaxSessionHours})
	}
	return until, nil
}

func both(chosen, offered []string) []string {
	return slices.DeleteFunc(slices.Clone(chosen), func(id string) bool { return !slices.Contains(offered, id) })
}

func methodRefused(accepted []string, used string) error {
	names := make([]string, len(accepted))
	for i, id := range accepted {
		names[i] = SignInMethodName(id)
	}
	message := "this workspace opens only for people who signed in with " + orList(names) + ". "
	if name := SignInMethodName(used); name != "" {
		message += "You signed in with " + name + "."
	} else {
		message += "Sign in again to open it."
	}
	return apperr.ForbiddenWithCode(apperr.ErrCodeSignInMethodNotAllowed, message).
		WithDetails(map[string]any{"sign_in_again": "method", "accepted_methods": accepted})
}

func orList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

func hoursText(hours int) string {
	switch {
	case hours == 1:
		return "hour"
	case hours == 24:
		return "day"
	case hours%24 == 0:
		return fmt.Sprintf("%d days", hours/24)
	default:
		return fmt.Sprintf("%d hours", hours)
	}
}

// Workspace-wide administration, held through a role that counts today.
const holdsWorkspace = `
	  ur.deleted_at IS NULL AND COALESCE(ur.is_active, true)
	  AND LOWER(BTRIM(COALESCE(ur.status, ''))) IN ('', 'active')
	  AND (ur.valid_from IS NULL OR ur.valid_from <= NOW())
	  AND (ur.expires_at IS NULL OR ur.expires_at > NOW())
	  AND NULLIF(BTRIM(COALESCE(ur.company_id, '')), '') IS NULL
	  AND (LOWER(ur.role_type) IN ('tenant_admin', 'owner', 'admin')
	    OR LOWER(COALESCE(ur.base_role_type, '')) IN ('tenant_admin', 'owner', 'admin'))`

// IsSoleOwner reports whether userID is the only person left who can manage the
// whole workspace.
func (s *Store) IsSoleOwner(ctx context.Context, tenantID, userID string) (bool, error) {
	if userID == "" {
		return false, nil
	}
	var holds, others bool
	ctx = tenant.WithScope(context.WithoutCancel(ctx), tenant.Scope{TenantID: tenantID})
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(bool_or(ur.member_id::text = $2), false), COALESCE(bool_or(ur.member_id::text <> $2), false)
		  FROM user_roles ur
		  JOIN workspace_members u ON u.id = ur.member_id
		 WHERE ur.tenant_id = $1::uuid AND u.deleted_at IS NULL
		   AND `+identity.UsableAccountSQL("u")+` AND `+holdsWorkspace, tenantID, userID).Scan(&holds, &others)
	if err != nil {
		logging.LogInfraFailure(ctx, "tenant.erpsecurity.sole_owner_failed", "erpsecurity.Store.IsSoleOwner", "query_row", err)
		return false, fmt.Errorf("look up workspace owners: %w", err)
	}
	return holds && !others, nil
}

type soleOwnerKey struct{ tenantID, userID string }

type soleOwnerAnswer struct {
	sole   bool
	expiry time.Time
}

// soleOwner is IsSoleOwner for the request path, where the only owner of a
// workspace may be let in on every request.
func (s *Store) soleOwner(ctx context.Context, tenantID, userID string, now time.Time) (bool, error) {
	key := soleOwnerKey{tenantID: tenantID, userID: userID}
	s.mu.RLock()
	answer, ok := s.soleOwners[key]
	s.mu.RUnlock()
	if ok && now.Before(answer.expiry) {
		return answer.sole, nil
	}
	sole, err := s.IsSoleOwner(ctx, tenantID, userID)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for old, known := range s.soleOwners {
		if !now.Before(known.expiry) {
			delete(s.soleOwners, old)
		}
	}
	if s.soleOwners == nil {
		s.soleOwners = map[soleOwnerKey]soleOwnerAnswer{}
	}
	s.soleOwners[key] = soleOwnerAnswer{sole: sole, expiry: now.Add(soleOwnerCacheTTL)}
	return sole, nil
}

// SaveSignInRules applies edit to the workspace's stored sign-in rules and
// returns them as saved. Who changed them from what to what is written in the
// same transaction.
func (s *Store) SaveSignInRules(ctx context.Context, tenantID string, edit func(*SignInRules)) (SignInRules, error) {
	var rules SignInRules
	err := s.change(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) (*audit.Entry, error) {
		var old SignInRules
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sign_in_methods, '{}'), COALESCE(max_session_hours, 0)
			FROM tenant_erp_security WHERE tenant_id = $1 FOR UPDATE`, tenantID).Scan(&old.Methods, &old.MaxSessionHours); err != nil {
			return nil, err
		}
		rules = old
		edit(&rules)
		var methods []string
		if len(rules.Methods) > 0 {
			methods = rules.Methods
		}
		var hours *int
		if rules.MaxSessionHours > 0 {
			hours = &rules.MaxSessionHours
		}
		if _, err := tx.Exec(ctx, `UPDATE tenant_erp_security
			SET sign_in_methods = $2, max_session_hours = $3, updated_at = NOW()
			WHERE tenant_id = $1`, tenantID, methods, hours); err != nil {
			return nil, err
		}
		return securityEntry(ctx, "SignInRules", tenantID, old.auditFields(), rules.auditFields()), nil
	})
	if err != nil {
		err = fmt.Errorf("save sign-in rules: %w", err)
		logging.LogInfraFailure(ctx, "tenant.erpsecurity.sign_in_rules_failed", "erpsecurity.Store.SaveSignInRules", "exec", err)
		return SignInRules{}, err
	}
	s.changed(tenantID)
	return rules, nil
}
