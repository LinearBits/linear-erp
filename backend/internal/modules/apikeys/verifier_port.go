package apikeys

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/modules/apikeys/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// errCreatorLacksScopes refuses a key whose creator no longer holds any of the
// permissions behind its scopes (demoted, or removed from the company).
var errCreatorLacksScopes = errors.New("api key creator no longer holds the key's scopes")

// creatorAuthorization evaluates key creators' current permissions for
// adapters built without one; the module installs it.
var creatorAuthorization atomic.Pointer[plugincaps.AuthorizationPort]

func setCreatorAuthorization(port plugincaps.AuthorizationPort) {
	if port != nil {
		creatorAuthorization.Store(&port)
	}
}

// VerifierAdapter wraps Repository to implement the platform's APIKeyVerifier interface.
type VerifierAdapter struct {
	repo types.Repository
	auth plugincaps.AuthorizationPort
}

// NewVerifierAdapter creates a new adapter.
func NewVerifierAdapter(repo types.Repository) *VerifierAdapter {
	return &VerifierAdapter{repo: repo}
}

// WithAuthorization sets the port used to evaluate key creators.
func (v *VerifierAdapter) WithAuthorization(port plugincaps.AuthorizationPort) *VerifierAdapter {
	v.auth = port
	return v
}

// Verify looks up the API key and returns company/tenant scope and the scopes
// it may use now: a key never carries more than its creator currently holds
// in the key's company, so demoting or removing the creator narrows or
// disables their keys at once.
func (v *VerifierAdapter) Verify(ctx context.Context, rawKey string) (platformhttp.VerifiedAPIKey, error) {
	key, err := v.repo.Verify(ctx, rawKey)
	if err != nil {
		return platformhttp.VerifiedAPIKey{}, err
	}
	if key == nil {
		return platformhttp.VerifiedAPIKey{}, fmt.Errorf("api key not found")
	}
	scopes, err := v.scopesHeldByCreator(ctx, key)
	if err != nil {
		return platformhttp.VerifiedAPIKey{}, err
	}
	verified := platformhttp.VerifiedAPIKey{CompanyID: key.CompanyID, TenantID: key.TenantID, KeyID: key.ID, Scopes: scopes}
	if key.RateLimitPerMin != nil {
		verified.RequestsPerMinute = *key.RateLimitPerMin
	}
	return verified, nil
}

func (v *VerifierAdapter) authorization() plugincaps.AuthorizationPort {
	if v.auth != nil {
		return v.auth
	}
	if p := creatorAuthorization.Load(); p != nil {
		return *p
	}
	return nil
}

func (v *VerifierAdapter) scopesHeldByCreator(ctx context.Context, key *types.APIKey) ([]string, error) {
	auth := v.authorization()
	if auth == nil {
		return nil, errors.New("api key creator permissions cannot be evaluated")
	}
	creatorCtx, err := plugincaps.ContextForUser(ctx, auth, plugincaps.AuthorizeRequest{
		UserID:    strings.TrimSpace(key.CreatedBy),
		TenantID:  key.TenantID,
		CompanyID: key.CompanyID,
	})
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "auth.apikey.creator_unresolved",
			slog.String("key_id", key.ID),
			slog.String(logging.FieldFailureLocation, "apikeys.VerifierAdapter.scopesHeldByCreator"),
			logging.ErrorAttr(err),
		)
		return nil, errCreatorLacksScopes
	}
	// Probing each scope is not a refused request: no permission-denied audit.
	creatorCtx = plugincaps.WithSilentPermissionCheck(creatorCtx)
	held := make([]string, 0, len(key.Scopes))
	for _, scope := range key.Scopes {
		what, ok := types.ReadScope(scope)
		if ok && !slices.ContainsFunc(what.Permissions, func(p [2]string) bool { return auth.CheckPermission(creatorCtx, p[0], p[1]) != nil }) &&
			(!what.Whole || authcore.AreaBeyondCreator(creatorCtx, what.Permissions) == "") {
			held = append(held, scope)
		}
	}
	if len(held) == 0 {
		return nil, errCreatorLacksScopes
	}
	return held, nil
}
