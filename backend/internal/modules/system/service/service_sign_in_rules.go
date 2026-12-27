package service

import (
	"context"
	"fmt"
	"slices"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
)

// SignInRules is how the people of the workspace must have signed in to
// LinearBits to open it, and what the server can check.
type SignInRules struct {
	// Applies is false on a server where people sign in to the ERP itself.
	Applies bool `json:"applies"`
	// AllowedMethods are the accepted ways of signing in; empty accepts all.
	AllowedMethods []string `json:"allowed_methods"`
	// MaxSessionHours is how long a sign-in counts; 0 is as long as LinearBits
	// keeps it, SessionLimitHours.
	MaxSessionHours   int `json:"max_session_hours"`
	SessionLimitHours int `json:"session_limit_hours"`
	// OfferedMethods are the ways LinearBits lets people sign in now. When none
	// of AllowedMethods is among them, the method rule waits (MethodsPaused).
	OfferedMethods []string `json:"offered_methods"`
	MethodsPaused  bool     `json:"methods_paused"`
	// YourMethod and YourSignedInAt are the caller's own sign-in.
	YourMethod     string     `json:"your_method"`
	YourSignedInAt *time.Time `json:"your_signed_in_at,omitempty"`
}

type updateSignInRulesRequest struct {
	AllowedMethods  *[]string `json:"allowed_methods,omitempty"`
	MaxSessionHours *int      `json:"max_session_hours,omitempty"`
}

type signInRules struct{ store *erpsecurity.Store }

// RegisterSignInRuleFunctions registers how a workspace reads and changes its
// sign-in rules.
func RegisterSignInRuleFunctions(registry *functions.Registry, store *erpsecurity.Store) {
	s := signInRules{store: store}
	functions.RegisterTyped(registry, "getWorkspaceSignInRules", s.get, functions.WithPermission("settings", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "updateWorkspaceSignInRules", s.update, functions.WithPermission("settings", plugincaps.ActionConfigure))
}

func (s signInRules) get(ctx context.Context, _ struct{}) (*SignInRules, error) {
	scope, err := requireWorkspaceTenant(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := s.store.Get(ctx, scope.TenantID)
	if err != nil {
		return nil, apperr.Wrap("load sign-in rules", err)
	}
	return s.answer(ctx, settings.SignIn), nil
}

func (s signInRules) answer(ctx context.Context, rules erpsecurity.SignInRules) *SignInRules {
	offered, applies := s.store.OfferedSignInMethods()
	out := &SignInRules{
		Applies:           applies,
		AllowedMethods:    append([]string{}, rules.Methods...),
		MaxSessionHours:   rules.MaxSessionHours,
		SessionLimitHours: erpsecurity.MaxSessionHoursLimit,
		OfferedMethods:    append([]string{}, offered...),
		MethodsPaused: applies && len(rules.Methods) > 0 &&
			!slices.ContainsFunc(rules.Methods, func(m string) bool { return slices.Contains(offered, m) }),
	}
	if you := platformhttp.UserFromContext(ctx); you != nil {
		out.YourMethod = you.SignInMethod
		if !you.SignedInAt.IsZero() {
			at := you.SignedInAt.UTC()
			out.YourSignedInAt = &at
		}
	}
	return out
}

func (s signInRules) update(ctx context.Context, req updateSignInRulesRequest) (*SignInRules, error) {
	scope, err := requireWorkspaceAdmin(ctx)
	if err != nil {
		return nil, err
	}
	offered, applies := s.store.OfferedSignInMethods()
	if !applies {
		return nil, apperr.Conflict("sign-in rules apply only where people sign in with LinearBits")
	}
	if req.MaxSessionHours != nil && (*req.MaxSessionHours < 0 || *req.MaxSessionHours > erpsecurity.MaxSessionHoursLimit) {
		return nil, apperr.Validation(fmt.Sprintf("a sign-in can count for 1 to %d hours", erpsecurity.MaxSessionHoursLimit))
	}
	var methods []string
	if req.AllowedMethods != nil {
		if methods, err = chosenMethods(ctx, *req.AllowedMethods, offered); err != nil {
			return nil, err
		}
	}
	rules, err := s.store.SaveSignInRules(ctx, scope.TenantID, func(rules *erpsecurity.SignInRules) {
		if req.MaxSessionHours != nil {
			rules.MaxSessionHours = *req.MaxSessionHours
		}
		if req.AllowedMethods != nil {
			rules.Methods = methods
		}
	})
	if err != nil {
		return nil, apperr.Wrap("save sign-in rules", err)
	}
	// Live connections close and open again under the new rules.
	platformhttp.InvalidateTenantCache(scope.TenantID)
	return s.answer(ctx, rules), nil
}

// chosenMethods is the list to save, in display order. All of them is no rule,
// so a way of signing in added later is not refused. The owner who saves must
// have signed in by one of the methods: that proves one owner can still get in.
func chosenMethods(ctx context.Context, chosen, offered []string) ([]string, error) {
	for _, method := range chosen {
		if !slices.Contains(offered, method) {
			name := erpsecurity.SignInMethodName(method)
			if name == "" {
				return nil, apperr.Validation("unknown sign-in method: " + method)
			}
			return nil, apperr.Validation("LinearBits does not offer signing in with " + name + " here")
		}
	}
	methods := slices.DeleteFunc(slices.Clone(offered), func(m string) bool { return !slices.Contains(chosen, m) })
	if len(methods) == 0 || len(methods) == len(offered) {
		return nil, nil
	}
	you := platformhttp.UserFromContext(ctx)
	switch {
	case you != nil && tenant.IsPlatformAdminRole(you.Role):
		return nil, apperr.Forbidden("only an owner of the workspace can choose how its people sign in; you can remove the rule")
	case you == nil || you.SignInMethod == "":
		return nil, apperr.Validation("sign in again before you choose, so that the workspace knows how you sign in")
	case !slices.Contains(methods, you.SignInMethod):
		return nil, apperr.Validation("you signed in with " + erpsecurity.SignInMethodName(you.SignInMethod) +
			". Keep that on the list, or sign in one of the ways you chose and save again, so that you are not locked out")
	}
	return methods, nil
}
