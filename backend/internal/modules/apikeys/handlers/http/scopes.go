package apikeyshttp

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/apikeys/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// maxKeyRequestsPerMinute bounds a key's own budget where the server has none.
const maxKeyRequestsPerMinute = 100_000

type scopeSet struct {
	Scope string `json:"scope"`
	// Refused says why the caller may not give it, "" when they may.
	Refused string `json:"refused,omitempty"`
}

type scopeArea struct {
	Resource string    `json:"resource"`
	Group    string    `json:"group"`
	Read     scopeSet  `json:"read"`
	Write    *scopeSet `json:"write,omitempty"`
	// Creates and Edits say what writing covers.
	Creates bool `json:"creates"`
	Edits   bool `json:"edits"`
}

// HandleListScopes handles GET /api/v1/companies/{companyId}/api-keys/scopes:
// what a key can be given, what of it the caller may give, and how many
// requests a minute the server allows one key.
func (h *Routes) HandleListScopes(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "apikey", Action: plugincaps.ActionCreate,
		LogModule: "api_keys", LogAction: "scopes", Auth: h.auth,
	}, func(ctx context.Context, _ *http.Request) (any, error) {
		quiet := plugincaps.WithSilentPermissionCheck(ctx)
		describe := func(scope string) scopeSet {
			return scopeSet{Scope: scope, Refused: h.scopeRefusal(quiet, scope)}
		}
		var sets []scopeSet
		for _, scope := range types.SetScopes() {
			sets = append(sets, describe(scope))
		}
		apiKeyAreas := authcore.APIKeyAreas()
		areas := make([]scopeArea, 0, len(apiKeyAreas))
		for _, a := range apiKeyAreas {
			area := scopeArea{Resource: a.Resource, Group: a.Group, Read: describe("read:" + a.Resource), Creates: a.Creates || a.Receives, Edits: a.Edits}
			if a.Writes() {
				write := describe("write:" + a.Resource)
				area.Write = &write
			}
			areas = append(areas, area)
		}
		return map[string]any{"sets": sets, "areas": areas, "requests_a_minute": h.requestsPerMinute}, nil
	})(w, r)
}

// scopeRefusal says why the caller may not put scope on a key, "" when they
// may. An unknown scope is left to types.ValidateScopes.
func (h *Routes) scopeRefusal(ctx context.Context, scope string) string {
	what, ok := types.ReadScope(scope)
	if !ok {
		return ""
	}
	for _, p := range what.Permissions {
		if _, err := h.auth.CheckPermissionWithLimits(ctx, p[0], p[1]); err != nil {
			return fmt.Sprintf("you do not hold %s:%s", p[0], p[1])
		}
	}
	if what.Whole {
		return authcore.AreaBeyondCreator(ctx, what.Permissions)
	}
	return ""
}

// requireScopesHeldByCaller: a key may not carry more authority than the person
// who gets its secret.
func (h *Routes) requireScopesHeldByCaller(ctx context.Context, scopes []string) error {
	for _, raw := range scopes {
		scope := strings.ToLower(strings.TrimSpace(raw))
		if why := h.scopeRefusal(ctx, scope); why != "" {
			return apperr.Forbidden(fmt.Sprintf("cannot grant scope %s: %s", scope, why))
		}
	}
	return nil
}

func (h *Routes) checkKeyBudget(perMinute *int) error {
	if perMinute == nil {
		return nil
	}
	most := h.requestsPerMinute
	if most == 0 {
		most = maxKeyRequestsPerMinute
	}
	if *perMinute < 1 || *perMinute > most {
		return apperr.Validation(fmt.Sprintf("the limit must be between 1 and %d requests a minute", most))
	}
	return nil
}
